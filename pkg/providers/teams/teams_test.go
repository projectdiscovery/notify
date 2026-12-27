package teams

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestTeamsWebhookKind(t *testing.T) {
	kind, err := teamsWebhookKind("https://outlook.office.com/webhookb2/aaa/IncomingWebhook/bbb")
	if err != nil || kind != teamsWebhookConnector {
		t.Fatalf("connector: kind %q err %v", kind, err)
	}
	kind, err = teamsWebhookKind("https://prod.westus.logic.azure.com/workflows/abc/triggers/manual/paths/invoke")
	if err != nil || kind != teamsWebhookWorkflow {
		t.Fatalf("workflow: kind %q err %v", kind, err)
	}
	if _, err = teamsWebhookKind("https://example.com"); err == nil {
		t.Fatal("short url should fail")
	}
	if _, err = teamsWebhookKind("not a url"); err == nil {
		t.Fatal("garbage url should fail")
	}
}

func TestWorkflowPayloadEscapesQuotesAndNewlines(t *testing.T) {
	payload, err := workflowPayload("say \"hi\"\nnext <tag>")
	if err != nil {
		t.Fatal(err)
	}
	var body struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal(payload, &body); err != nil {
		t.Fatal(err)
	}
	if body.Text != "say &#34;hi&#34;<br>next &lt;tag&gt;" {
		t.Fatalf("payload text %q", body.Text)
	}
}

func TestSendWorkflowPostsJSONAndRequiresAccepted(t *testing.T) {
	var got string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		buf, _ := io.ReadAll(r.Body)
		got = string(buf)
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()

	provider := &Provider{Teams: []*Options{{
		ID:              "one",
		TeamsWebHookURL: server.URL + "/workflows/abc/triggers/manual/paths/invoke",
	}}}
	if err := provider.Send("hello \"world\"", ""); err != nil {
		t.Fatal(err)
	}
	var body struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal([]byte(got), &body); err != nil {
		t.Fatal(err)
	}
	if body.Text != "hello &#34;world&#34;" {
		t.Fatalf("body %s", got)
	}

	rejected := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer rejected.Close()
	provider.Teams[0].TeamsWebHookURL = rejected.URL + "/workflows/abc/triggers/manual/paths/invoke"
	if err := provider.Send("hello", ""); err == nil {
		t.Fatal("expected status error")
	}
}

func TestSendRejectsUnsupportedURLWithoutPanic(t *testing.T) {
	provider := &Provider{Teams: []*Options{{
		ID:              "one",
		TeamsWebHookURL: "https://example.com/not-teams",
	}}}
	err := provider.Send("hello", "")
	if err == nil || !strings.Contains(err.Error(), "unsupported webhook url") {
		t.Fatalf("err %v", err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestSendWorkflowAccepts200UsesDefaultTransportAndRedactsURL(t *testing.T) {
	okServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer okServer.Close()

	provider := &Provider{Teams: []*Options{{
		ID:              "one",
		TeamsWebHookURL: okServer.URL + "/workflows/abc/triggers/manual/paths/invoke?sig=secret-sig",
	}}}
	if err := provider.Send("hello", ""); err != nil {
		t.Fatalf("expected 200 OK to succeed, got: %v", err)
	}

	orig := http.DefaultClient.Transport
	defer func() { http.DefaultClient.Transport = orig }()

	var usedCustom bool
	http.DefaultClient.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		usedCustom = true
		return nil, errors.New("dial failed")
	})

	err := provider.Send("hello", "")
	if !usedCustom {
		t.Fatal("workflow request did not use http.DefaultClient.Transport")
	}
	if err == nil {
		t.Fatal("expected transport error")
	}
	if strings.Contains(err.Error(), "secret-sig") {
		t.Fatalf("error leaked signed webhook URL: %v", err)
	}
}

func TestWorkflowRedirectDoesNotSendSignedURLElsewhere(t *testing.T) {
	var hits atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer other.Close()

	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/workflows/elsewhere", http.StatusTemporaryRedirect)
	}))
	defer origin.Close()

	provider := &Provider{Teams: []*Options{{
		ID:              "one",
		TeamsWebHookURL: origin.URL + "/workflows/abc/triggers/manual/paths/invoke?sig=secret-sig",
	}}}
	err := provider.Send("hello", "")
	if err == nil {
		t.Fatal("expected a redirect to another origin to be rejected")
	}
	if hits.Load() != 0 {
		t.Fatal("the signed workflow URL was sent to another origin")
	}
	if strings.Contains(err.Error(), "secret-sig") {
		t.Fatalf("error leaked signed webhook URL: %v", err)
	}
}

func TestWorkflowRedirectWithinOriginIsFollowed(t *testing.T) {
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/workflows/start" {
			http.Redirect(w, r, "/workflows/end", http.StatusTemporaryRedirect)
			return
		}
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	provider := &Provider{Teams: []*Options{{
		ID:              "one",
		TeamsWebHookURL: server.URL + "/workflows/start",
	}}}
	if err := provider.Send("hello", ""); err != nil {
		t.Fatalf("same-origin redirect failed: %v", err)
	}
	if hits.Load() != 1 {
		t.Fatalf("redirect target got %d requests, want 1", hits.Load())
	}
}
