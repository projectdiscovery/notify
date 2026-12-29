package utils

import (
	"context"
	"net/http"
	"sync"
	"time"
)

// ThrottledTransport is Rate Limited HTTP Client
type ThrottledTransport struct {
	roundTripperWrap http.RoundTripper
	limiter          *intervalLimiter
}

// intervalLimiter spaces requests at least interval apart and lets a caller
// give up while it waits its turn.
type intervalLimiter struct {
	mu       sync.Mutex
	interval time.Duration
	next     time.Time
}

func newIntervalLimiter(limitPeriod time.Duration, requestCount int) *intervalLimiter {
	// A count or period of zero is "no limit", not a division by zero.
	if requestCount <= 0 || limitPeriod <= 0 {
		return nil
	}
	interval := limitPeriod / time.Duration(requestCount)
	if interval <= 0 {
		interval = time.Nanosecond
	}
	return &intervalLimiter{interval: interval}
}

// wait reserves the next slot and waits for it, or returns the context's error
// when the caller gives up first. A slot a cancelled caller reserved is spent,
// so giving up never lets the next request run early.
func (l *intervalLimiter) wait(ctx context.Context) error {
	// A caller that already gave up is not sent, and reserves no slot: the
	// wrapper promises not to delegate a request it was told to abandon.
	if err := ctx.Err(); err != nil {
		return err
	}

	l.mu.Lock()
	now := time.Now()
	if l.next.Before(now) {
		l.next = now
	}
	at := l.next
	l.next = at.Add(l.interval)
	l.mu.Unlock()

	delay := time.Until(at)
	if delay <= 0 {
		// the slot is here, but a cancellation that landed at the same moment
		// still wins, so a cancelled request is never sent
		return ctx.Err()
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-timer.C:
		// both cases can be ready at once, so check the context again rather
		// than letting the timer decide
		return ctx.Err()
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Base returns the transport wrapped by the rate limiter.
func (c *ThrottledTransport) Base() http.RoundTripper {
	return c.roundTripperWrap
}

// WithBase returns a throttled transport with the same rate limiter and a different base transport.
func (c *ThrottledTransport) WithBase(transport http.RoundTripper) *ThrottledTransport {
	return &ThrottledTransport{roundTripperWrap: transport, limiter: c.limiter}
}

// RoundTrip implements the http.RoundTripper interface
func (c *ThrottledTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	// The wait honours the request's own deadline and cancellation: a caller
	// that gave up is not made to sit out the rest of the interval, and the
	// request is not sent.
	if c.limiter != nil {
		if err := c.limiter.wait(r.Context()); err != nil {
			// this return bypasses the base transport, which would have owned
			// the body: a RoundTripper closes the body even when it fails
			if r.Body != nil {
				_ = r.Body.Close()
			}
			return nil, err
		}
	}
	return c.roundTripperWrap.RoundTrip(r)
}

// NewThrottledTransport wraps transport with a rate limitter
func NewThrottledTransport(limitPeriod time.Duration, requestCount int, transport http.RoundTripper) http.RoundTripper {
	return &ThrottledTransport{
		roundTripperWrap: transport,
		limiter:          newIntervalLimiter(limitPeriod, requestCount),
	}
}
