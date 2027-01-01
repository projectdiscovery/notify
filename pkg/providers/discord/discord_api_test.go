package discord

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"
)

// A webhook URL containing a control character makes http.NewRequest
// fail; SendThreaded must return that error instead of panicking on the
// nil request.
func TestSendThreadedInvalidURLReturnsError(t *testing.T) {
	options := &Options{
		DiscordWebHookURL: "https://discord.com/api/webhooks/1\x7f23/token",
		DiscordThreadID:   "123456",
	}

	require.NotPanics(t, func() {
		err := options.SendThreaded("test message")
		require.Error(t, err)
	})
}

// A webhook that rejects the request (bad token, deleted webhook, rate
// limit) must surface as an error instead of being reported as sent.
func TestSendThreadedNonSuccessStatusReturnsError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	t.Cleanup(server.Close)

	options := &Options{
		DiscordWebHookURL: server.URL,
		DiscordThreadID:   "123456",
	}
	err := options.SendThreaded("test message")
	require.Error(t, err)
	require.Contains(t, err.Error(), "401")
}

// Discord answers a successful webhook execution with 204 No Content.
func TestSendThreadedSuccess(t *testing.T) {
	var gotBody atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "123456", r.URL.Query().Get("thread_id"))
		require.Equal(t, "application/json", r.Header.Get("Content-Type"))
		gotBody.Store(true)
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(server.Close)

	options := &Options{
		DiscordWebHookURL: server.URL,
		DiscordThreadID:   "123456",
	}
	require.NoError(t, options.SendThreaded("test message"))
	require.True(t, gotBody.Load())
}

// Existing query parameters on the webhook URL and reserved characters in
// thread_id must not corrupt the request query string.
func TestSendThreadedPreservesQueryAndEscapesThreadID(t *testing.T) {
	var gotWait, gotThreadID, gotInjected string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotWait = r.URL.Query().Get("wait")
		gotThreadID = r.URL.Query().Get("thread_id")
		gotInjected = r.URL.Query().Get("injected")
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(server.Close)

	options := &Options{
		DiscordWebHookURL: server.URL + "?wait=true",
		DiscordThreadID:   "123456&injected=1#frag",
	}
	require.NoError(t, options.SendThreaded("test message"))
	require.Equal(t, "true", gotWait)
	require.Equal(t, "123456&injected=1#frag", gotThreadID)
	require.Empty(t, gotInjected)
}
