package rocketchat

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestSendWebhookSchemeCaseInsensitive(t *testing.T) {
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	rest := strings.TrimPrefix(server.URL, "http")
	for _, scheme := range []string{"http", "HTTP", "Http", "hTtP"} {
		t.Run(scheme, func(t *testing.T) {
			before := hits.Load()
			p := &Provider{Rocketchat: []*Options{{ID: "case", RocketchatWebHookURL: scheme + rest}}}
			if err := p.Send("hello", ""); err != nil {
				t.Fatalf("scheme %q: unexpected error: %s", scheme, err)
			}
			if hits.Load() != before+1 {
				t.Fatalf("scheme %q: webhook was not called", scheme)
			}
		})
	}

	for _, bad := range []string{"ftp" + rest, "chat.example.com/hooks/x", ""} {
		p := &Provider{Rocketchat: []*Options{{ID: "bad", RocketchatWebHookURL: bad}}}
		if err := p.Send("hello", ""); err == nil {
			t.Errorf("url %q: expected invalid webhook URL error", bad)
		}
	}
}
