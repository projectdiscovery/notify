package notion

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

// stubAPI answers every Notion API request with status and body, and records
// the request that was sent.
func stubAPI(t *testing.T, status int, body string) *http.Request {
	t.Helper()
	orig := http.DefaultClient.Transport
	t.Cleanup(func() { http.DefaultClient.Transport = orig })

	sent := &http.Request{}
	http.DefaultClient.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		*sent = *r.Clone(r.Context())
		return &http.Response{
			StatusCode: status,
			Status:     http.StatusText(status),
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(body)),
			Request:    r,
		}, nil
	})
	return sent
}

// A failed CreatePage used to be reported as a second copy of our own message,
// so the reason Notion gave never reached the user.
func TestSendKeepsProviderError(t *testing.T) {
	stubAPI(t, http.StatusUnauthorized, `{"object":"error","status":401,"code":"unauthorized","message":"API token is invalid."}`)

	p, err := New([]*Options{{ID: "notion", NotionAPIKey: "key", NotionDatabaseId: "db"}}, nil)
	if err != nil {
		t.Fatal(err)
	}

	err = p.Send("hello", "")
	if err == nil {
		t.Fatal("expected an error for a rejected page")
	}
	if !strings.Contains(err.Error(), "API token is invalid.") {
		t.Fatalf("error %q does not carry the provider message", err)
	}
	if !strings.Contains(err.Error(), "id: notion") {
		t.Fatalf("error %q does not carry the id", err)
	}
}

func TestSendSucceedsOnCreatedPage(t *testing.T) {
	sent := stubAPI(t, http.StatusOK, `{"object":"page","id":"f1","request_id":"r1"}`)

	p, err := New([]*Options{{ID: "notion", NotionAPIKey: "key", NotionDatabaseId: "db"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Send("hello", ""); err != nil {
		t.Fatalf("send: %s", err)
	}
	if sent == nil {
		t.Fatal("no request was sent")
	}
	if sent.Method != http.MethodPost || sent.URL.Path != "/v1/pages/" {
		t.Errorf("got %s %s, want POST /v1/pages/", sent.Method, sent.URL.Path)
	}
}

func TestCreatePageNullResponse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("null"))
	}))
	t.Cleanup(srv.Close)

	orig := notionBaseURL
	notionBaseURL = srv.URL + "/"
	t.Cleanup(func() { notionBaseURL = orig })

	opts := &Options{ID: "notion", NotionAPIKey: "key", NotionDatabaseId: "db"}
	err := opts.CreatePage(opts.CreateNormalText("hello"))
	if err == nil {
		t.Fatal("expected error on null response")
	}
	if !strings.Contains(err.Error(), "empty response") {
		t.Fatalf("unexpected error: %v", err)
	}
}
