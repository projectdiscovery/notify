package httpreq

import (
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPostClosesResponseBody(t *testing.T) {
	var closed atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	t.Cleanup(srv.Close)
	c := NewClient()
	c.httpClient.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		resp, err := http.DefaultTransport.RoundTrip(r)
		if err == nil {
			resp.Body = &closeSpy{ReadCloser: resp.Body, closed: &closed}
		}
		return resp, err
	})
	var out map[string]any
	require.NoError(t, c.Post(srv.URL, map[string]string{"a": "b"}, http.Header{}, &out))
	require.True(t, closed.Load(), "the response body was left open")
}

func TestPostEmptyAndMultiValueHeaders(t *testing.T) {
	var got http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Clone()
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	t.Cleanup(srv.Close)

	headers := http.Header{
		"X-Empty": {},
		"X-Nil":   nil,
		"X-Multi": {"first", "second"},
	}
	var out map[string]any
	require.NoError(t, NewClient().Post(srv.URL, map[string]string{"a": "b"}, headers, &out))
	require.Equal(t, []string{"first", "second"}, got.Values("X-Multi"))
	require.Empty(t, got.Values("X-Empty"))
	require.Empty(t, got.Values("X-Nil"))
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type closeSpy struct {
	io.ReadCloser
	closed *atomic.Bool
}

func (c *closeSpy) Close() error {
	c.closed.Store(true)
	return c.ReadCloser.Close()
}
