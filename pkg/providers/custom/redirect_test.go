package custom

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestSendKeepsCustomHeadersOnTheWebhookOrigin checks that a redirect to
// another server does not receive the webhook's custom headers.
func TestSendKeepsCustomHeadersOnTheWebhookOrigin(t *testing.T) {
	var leaked atomic.Bool
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Api-Key") != "" {
			leaked.Store(true)
		}
	}))
	defer other.Close()
	webhook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/hook", http.StatusTemporaryRedirect)
	}))
	defer webhook.Close()

	p, err := New([]*Options{{
		ID:               "test",
		CustomWebhookURL: webhook.URL,
		CustomMethod:     http.MethodPost,
		CustomHeaders:    map[string]string{"X-Api-Key": "secret"},
	}}, nil)
	require.NoError(t, err)
	err = p.Send("notification", "")
	require.ErrorContains(t, err, "307")
	require.False(t, leaked.Load(), "the custom headers were sent to the redirect target")
}

// TestSendFollowsSameOriginRedirect checks that a redirect on the webhook's
// own origin is still followed with the custom headers.
func TestSendFollowsSameOriginRedirect(t *testing.T) {
	var got string
	mux := http.NewServeMux()
	mux.HandleFunc("/old", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/new", http.StatusPermanentRedirect)
	})
	mux.HandleFunc("/new", func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("X-Api-Key")
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	p, err := New([]*Options{{
		ID:               "test",
		CustomWebhookURL: server.URL + "/old",
		CustomMethod:     http.MethodPost,
		CustomHeaders:    map[string]string{"X-Api-Key": "secret"},
	}}, nil)
	require.NoError(t, err)
	require.NoError(t, p.Send("notification", ""))
	require.Equal(t, "secret", got)
}

func TestSameOrigin(t *testing.T) {
	cases := []struct {
		from, to string
		want     bool
	}{
		{"https://hooks.example.com/a", "https://hooks.example.com/b", true},
		{"https://hooks.example.com/a", "https://HOOKS.example.com:443/b", true},
		{"http://hooks.example.com/a", "https://hooks.example.com/a", true},
		{"http://hooks.example.com:8080/a", "https://hooks.example.com/a", false},
		{"https://hooks.example.com/a", "http://hooks.example.com/a", false},
		{"https://hooks.example.com/a", "https://hooks.example.com:8443/a", false},
		{"https://hooks.example.com/a", "https://other.example.com/a", false},
		{"https://hooks.example.com/a", "https://evil.com/a", false},
	}
	for _, c := range cases {
		from, err := url.Parse(c.from)
		require.NoError(t, err)
		to, err := url.Parse(c.to)
		require.NoError(t, err)
		require.Equal(t, c.want, sameOrigin(from, to), "%s -> %s", c.from, c.to)
	}
}

// At the redirect cap, a hop to another origin still returns the 3xx response,
// so the caller sees that status rather than the cap error.
func TestSameOriginRedirectChecksOriginBeforeCap(t *testing.T) {
	origin, _ := http.NewRequest(http.MethodPost, "https://hook.example/notify", nil)
	via := make([]*http.Request, 10)
	for i := range via {
		via[i] = origin
	}
	other, _ := http.NewRequest(http.MethodPost, "https://other.example/notify", nil)
	if err := sameOriginRedirect(other, via); !errors.Is(err, http.ErrUseLastResponse) {
		t.Fatalf("cross-origin hop at the cap: got %v, want http.ErrUseLastResponse", err)
	}
	same, _ := http.NewRequest(http.MethodPost, "https://hook.example/next", nil)
	if err := sameOriginRedirect(same, via); err == nil || errors.Is(err, http.ErrUseLastResponse) {
		t.Fatalf("same-origin hop at the cap: got %v, want the cap error", err)
	}
}
