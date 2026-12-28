package custom

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSendReportsNon2xxAndContinues(t *testing.T) {
	var mu sync.Mutex
	calls := 0
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		calls++
		call := calls
		mu.Unlock()
		if call == 1 {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(ts.Close)

	provider, err := New([]*Options{
		{CustomWebhookURL: ts.URL, CustomMethod: http.MethodPost, CustomFormat: "{{data}}"},
		{CustomWebhookURL: ts.URL, CustomMethod: http.MethodPost, CustomFormat: "{{data}}"},
	}, nil)
	require.NoError(t, err)

	err = provider.Send("alert", "")
	require.Error(t, err)
	require.Contains(t, err.Error(), "unexpected status code 401")
	mu.Lock()
	require.Equal(t, 2, calls, "later webhooks must still be attempted")
	mu.Unlock()
}

func TestSendAccepts2xx(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(ts.Close)

	provider, err := New([]*Options{
		{CustomWebhookURL: ts.URL, CustomMethod: http.MethodPost, CustomFormat: "{{data}}"},
	}, nil)
	require.NoError(t, err)
	require.NoError(t, provider.Send("alert", ""))
}
