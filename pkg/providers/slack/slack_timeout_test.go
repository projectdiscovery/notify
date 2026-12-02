package slack

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const testWebhookURL = "https://hooks.slack.com/services/T000/B000/XXXX"

// routeDefaultClientTo sends every request made through http.DefaultClient to srv.
func routeDefaultClientTo(t *testing.T, srv *httptest.Server) {
	orig := http.DefaultClient.Transport
	http.DefaultClient.Transport = &http.Transport{
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, srv.Listener.Addr().String())
		},
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	}
	t.Cleanup(func() { http.DefaultClient.Transport = orig })
}

func TestSlackWebhookDoesNotHangOnStalledServer(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-release
	}))
	t.Cleanup(func() { close(release); srv.Close() })
	routeDefaultClientTo(t, srv)

	require.NotZero(t, slackWebhookTimeout, "a stalled webhook would hang notify forever")

	orig := slackWebhookTimeout
	slackWebhookTimeout = 200 * time.Millisecond
	t.Cleanup(func() { slackWebhookTimeout = orig })

	p, err := New([]*Options{{ID: "t", SlackWebHookURL: testWebhookURL}}, nil)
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

func TestSlackWebhookUsesDefaultClient(t *testing.T) {
	contentType := make(chan string, 1)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		contentType <- r.Header.Get("Content-Type")
	}))
	t.Cleanup(srv.Close)
	routeDefaultClientTo(t, srv)

	p, err := New([]*Options{{ID: "t", SlackWebHookURL: testWebhookURL}}, nil)
	require.NoError(t, err)
	require.NoError(t, p.Send("hello", ""))
	require.Equal(t, "application/json", <-contentType)
}
