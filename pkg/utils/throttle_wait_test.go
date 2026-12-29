package utils

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

// hits counts what the fixture actually received, so a request that was never
// sent is not counted as a throttled one.
func countingServer(t *testing.T) (*httptest.Server, *atomic.Int64) {
	t.Helper()
	var hits atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)
	return srv, &hits
}

func get(t *testing.T, client *http.Client, ctx context.Context, url string) error {
	t.Helper()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	_ = resp.Body.Close()
	return nil
}

// A caller that gives up while it waits its turn must not sit out the rest of
// the interval, and its request must not be sent later.
func TestThrottledTransportStopsWaitingWhenTheRequestIsCancelled(t *testing.T) {
	srv, hits := countingServer(t)
	client := &http.Client{Transport: NewThrottledTransport(time.Second, 1, http.DefaultTransport)}

	if err := get(t, client, context.Background(), srv.URL); err != nil {
		t.Fatalf("first request: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	err := get(t, client, ctx, srv.URL)
	elapsed := time.Since(start)

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("got %v, want the request to end with the context's deadline", err)
	}
	if elapsed > 400*time.Millisecond {
		t.Errorf("waited %v for a 100ms deadline: the wait ignored the context", elapsed)
	}
	if got := hits.Load(); got != 1 {
		t.Errorf("the server received %d requests, want 1: a cancelled request was sent", got)
	}
}

// A rate of zero is "no limit". It used to divide by zero.
func TestThrottledTransportAcceptsAZeroRate(t *testing.T) {
	srv, hits := countingServer(t)
	client := &http.Client{Transport: NewThrottledTransport(time.Second, 0, http.DefaultTransport)}

	start := time.Now()
	if err := get(t, client, context.Background(), srv.URL); err != nil {
		t.Fatalf("request: %v", err)
	}
	if elapsed := time.Since(start); elapsed > 200*time.Millisecond {
		t.Errorf("a zero rate waited %v, want no throttle", elapsed)
	}
	if got := hits.Load(); got != 1 {
		t.Errorf("the server received %d requests, want 1", got)
	}
}

// The throttle still spaces requests that are not cancelled.
func TestThrottledTransportSpacesRequests(t *testing.T) {
	srv, hits := countingServer(t)
	client := &http.Client{Transport: NewThrottledTransport(100*time.Millisecond, 1, http.DefaultTransport)}

	start := time.Now()
	for i := 0; i < 3; i++ {
		if err := get(t, client, context.Background(), srv.URL); err != nil {
			t.Fatalf("request %d: %v", i, err)
		}
	}
	elapsed := time.Since(start)

	if got := hits.Load(); got != 3 {
		t.Errorf("the server received %d requests, want 3", got)
	}
	// Two intervals separate three requests.
	if elapsed < 180*time.Millisecond {
		t.Errorf("three requests at one per 100ms took %v, want at least two intervals", elapsed)
	}
}

// A transport built for a different base shares the same limiter, so replacing
// the base cannot be used to run past the limit or to ignore a cancellation.
func TestThrottledTransportWithBaseSharesTheLimiter(t *testing.T) {
	srv, hits := countingServer(t)
	base := NewThrottledTransport(time.Second, 1, http.DefaultTransport).(*ThrottledTransport)
	replaced := base.WithBase(http.DefaultTransport)
	// the first request goes through the original transport, so a WithBase that
	// built an independent limiter would give the second request a free slot
	baseClient := &http.Client{Transport: base}
	client := &http.Client{Transport: replaced}

	if err := get(t, baseClient, context.Background(), srv.URL); err != nil {
		t.Fatalf("first request: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	err := get(t, client, ctx, srv.URL)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("got %v, want the request to end with the context's deadline", err)
	}
	if elapsed := time.Since(start); elapsed > 400*time.Millisecond {
		t.Errorf("the replaced transport waited %v for a 100ms deadline", elapsed)
	}
	if got := hits.Load(); got != 1 {
		t.Errorf("the server received %d requests, want 1", got)
	}
}

// bodySpy records whether the transport closed the request body it was handed.
type bodySpy struct {
	closed atomic.Bool
}

func (b *bodySpy) Read([]byte) (int, error) { return 0, nil }
func (b *bodySpy) Close() error             { b.closed.Store(true); return nil }

// A request that is already cancelled is not sent at all: the wrapper promises
// it does not delegate a request the caller abandoned, and the slot is not
// spent on it.
func TestThrottledTransportDoesNotSendAnAlreadyCancelledRequest(t *testing.T) {
	srv, hits := countingServer(t)
	// the base records what reaches it: a wrapper that delegates the cancelled
	// request looks identical on hits, error and body, and differs only here
	base := &baseSpy{RoundTripper: http.DefaultTransport}
	transport := NewThrottledTransport(time.Second, 1, base)

	// one request through the limiter first, so the next caller has a slot to
	// wait for rather than the free first slot
	if err := get(t, &http.Client{Transport: transport}, context.Background(), srv.URL); err != nil {
		t.Fatalf("first request: %v", err)
	}

	limiter := transport.(*ThrottledTransport).limiter
	limiter.mu.Lock()
	before := limiter.next
	limiter.mu.Unlock()

	body := &bodySpy{}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, srv.URL, body)
	if err != nil {
		t.Fatal(err)
	}

	resp, err := transport.RoundTrip(req)
	if resp != nil {
		_ = resp.Body.Close()
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want the request to end with the context's cancellation", err)
	}
	if got := hits.Load(); got != 1 {
		t.Errorf("the server received %d requests, want only the first one", got)
	}
	if !body.closed.Load() {
		t.Error("the request body was left open on the cancellation path")
	}

	limiter.mu.Lock()
	after := limiter.next
	limiter.mu.Unlock()
	if !after.Equal(before) {
		t.Error("the abandoned request reserved a slot, so the next request waits for it")
	}
	if got := base.calls.Load(); got != 1 {
		t.Errorf("the base transport was called %d times, want only the first request: the cancelled one was delegated", got)
	}
}

// baseSpy counts what reached the wrapped transport.
type baseSpy struct {
	http.RoundTripper
	calls atomic.Int64
}

func (b *baseSpy) RoundTrip(r *http.Request) (*http.Response, error) {
	b.calls.Add(1)
	return b.RoundTripper.RoundTrip(r)
}
