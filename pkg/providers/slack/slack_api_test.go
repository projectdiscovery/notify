package slack

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSendThreadedNullResponse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("null"))
	}))
	t.Cleanup(srv.Close)

	orig := slackPostMessageAPI
	slackPostMessageAPI = srv.URL
	t.Cleanup(func() { slackPostMessageAPI = orig })

	opts := &Options{ID: "slack", SlackChannel: "C123", SlackToken: "xoxb-test"}
	err := opts.SendThreaded("hello")
	if err == nil {
		t.Fatal("expected error on null response")
	}
	if !strings.Contains(err.Error(), "empty response") {
		t.Fatalf("unexpected error: %v", err)
	}
}
