package notion

import (
	"encoding/json"
	"io"
	"net/http"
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

func stubAPICaptureBodies(t *testing.T) *[]APIRequest {
	t.Helper()
	orig := http.DefaultClient.Transport
	t.Cleanup(func() { http.DefaultClient.Transport = orig })

	var bodies []APIRequest
	http.DefaultClient.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read request body: %v", err)
		}
		var req APIRequest
		if err := json.Unmarshal(raw, &req); err != nil {
			t.Errorf("unmarshal request body: %v", err)
		}
		bodies = append(bodies, req)
		return &http.Response{
			StatusCode: http.StatusOK,
			Status:     http.StatusText(http.StatusOK),
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{"object":"page","id":"f1","request_id":"r1"}`)),
			Request:    r,
		}, nil
	})
	return &bodies
}

func extractNormalTitle(t *testing.T, req APIRequest) string {
	t.Helper()
	name := req.Properties["Name"].(map[string]interface{})
	titles := name["title"].([]interface{})
	text := titles[0].(map[string]interface{})["text"].(map[string]interface{})
	return text["content"].(string)
}

func extractInpageContent(t *testing.T, req APIRequest) string {
	t.Helper()
	code := req.Children[0]["code"].(map[string]interface{})
	richText := code["rich_text"].([]interface{})
	text := richText[0].(map[string]interface{})["text"].(map[string]interface{})
	return text["content"].(string)
}

func TestSendAppliesFormatAndCounter(t *testing.T) {
	bodies := stubAPICaptureBodies(t)

	p, err := New([]*Options{{ID: "notion", NotionAPIKey: "key", NotionDatabaseId: "db"}}, nil)
	if err != nil {
		t.Fatal(err)
	}

	if err := p.Send("first", "[#{{count}}] {{data}}"); err != nil {
		t.Fatalf("first send: %v", err)
	}
	if err := p.Send("second", "[#{{count}}] {{data}}"); err != nil {
		t.Fatalf("second send: %v", err)
	}
	if err := p.Send("raw", ""); err != nil {
		t.Fatalf("default format send: %v", err)
	}

	if len(*bodies) != 3 {
		t.Fatalf("got %d requests, want 3", len(*bodies))
	}
	if got := extractNormalTitle(t, (*bodies)[0]); got != "[#1] first" {
		t.Errorf("first send got %q, want %q", got, "[#1] first")
	}
	if got := extractNormalTitle(t, (*bodies)[1]); got != "[#2] second" {
		t.Errorf("second send got %q, want %q", got, "[#2] second")
	}
	if got := extractNormalTitle(t, (*bodies)[2]); got != "raw" {
		t.Errorf("empty format send got %q, want %q", got, "raw")
	}
}

func TestSendAppliesFormatInPage(t *testing.T) {
	bodies := stubAPICaptureBodies(t)

	p, err := New([]*Options{{
		ID:                "notion",
		NotionAPIKey:      "key",
		NotionDatabaseId:  "db",
		NotionInPageTitle: "Alert",
	}}, nil)
	if err != nil {
		t.Fatal(err)
	}

	if err := p.Send("finding", "item {{count}}: {{data}}"); err != nil {
		t.Fatalf("in-page send: %v", err)
	}

	if len(*bodies) != 1 {
		t.Fatalf("got %d requests, want 1", len(*bodies))
	}
	if got := extractInpageContent(t, (*bodies)[0]); got != "item 1: finding" {
		t.Errorf("in-page content got %q, want %q", got, "item 1: finding")
	}
}
