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
	client := &http.Client{Transport: replaced}

	if err := get(t, client, context.Background(), srv.URL); err != nil {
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
