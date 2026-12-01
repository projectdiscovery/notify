package slack

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestSlackWebhookDoesNotHangOnStalledServer(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-release
	}))
	t.Cleanup(func() { close(release); srv.Close() })

	require.NotZero(t, slackHTTPClient.Timeout, "a stalled webhook would hang notify forever")

	orig := slackHTTPClient
	slackHTTPClient = &http.Client{Timeout: 200 * time.Millisecond}
	t.Cleanup(func() { slackHTTPClient = orig })

	p, err := New([]*Options{{ID: "t", SlackWebHookURL: srv.URL}}, nil)
	require.NoError(t, err)
	done := make(chan error, 1)
	go func() { done <- p.Send("hello", "") }()
	select {
	case err := <-done:
		require.Error(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("Send did not return for a stalled webhook")
	}
}
