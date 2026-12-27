package utils

import (
	"net/http"
	"time"

	"go.uber.org/ratelimit"
)

// ThrottledTransport is Rate Limited HTTP Client
type ThrottledTransport struct {
	roundTripperWrap http.RoundTripper
	ratelimiter      ratelimit.Limiter
}

// Base returns the transport wrapped by the rate limiter.
func (c *ThrottledTransport) Base() http.RoundTripper {
	return c.roundTripperWrap
}

// WithBase returns a throttled transport with the same rate limiter and a different base transport.
func (c *ThrottledTransport) WithBase(transport http.RoundTripper) *ThrottledTransport {
	return &ThrottledTransport{roundTripperWrap: transport, ratelimiter: c.ratelimiter}
}

// RoundTrip implements the http.RoundTripper interface
func (c *ThrottledTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	// This is a blocking call. Honors the rate limit
	c.ratelimiter.Take()
	return c.roundTripperWrap.RoundTrip(r)
}

// NewThrottledTransport wraps transport with a rate limitter
func NewThrottledTransport(limitPeriod time.Duration, requestCount int, transport http.RoundTripper) http.RoundTripper {
	return &ThrottledTransport{
		roundTripperWrap: transport,
		ratelimiter:      ratelimit.New(requestCount, ratelimit.Per(limitPeriod)),
	}
}
