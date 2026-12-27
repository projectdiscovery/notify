package gotify

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func newTestServer(t *testing.T, status int, got *http.Request, body *messageRequest) *Options {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*got = *r.Clone(r.Context())
		if err := json.NewDecoder(r.Body).Decode(body); err != nil {
			t.Errorf("decode body: %s", err)
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"error":"Unauthorized","errorCode":401,"errorDescription":"you need to provide a valid access token"}`))
	}))
	t.Cleanup(srv.Close)

	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	host, port, err := net.SplitHostPort(u.Host)
	if err != nil {
		t.Fatal(err)
	}
	return &Options{ID: "gotify", GotifyHost: host, GotifyPort: port, GotifyDisableTLS: true, GotifyFormat: "{{data}}"}
}

func TestSend(t *testing.T) {
	for name, token := range map[string]string{
		"gotify 3 token": "gtfya." + strings.Repeat("x", 43),
		"legacy token":   "AbCdEfGhIjKlMnO",
	} {
		t.Run(name, func(t *testing.T) {
			var req http.Request
			var body messageRequest
			opts := newTestServer(t, http.StatusOK, &req, &body)
			opts.GotifyToken = token
			opts.GotifyTitle = "scan"

			p, err := New([]*Options{opts}, nil)
			if err != nil {
				t.Fatal(err)
			}
			if err := p.Send("hello", ""); err != nil {
				t.Fatalf("send: %s", err)
			}

			if req.Method != http.MethodPost || req.URL.Path != "/message" {
				t.Errorf("got %s %s, want POST /message", req.Method, req.URL.Path)
			}
			if got := req.Header.Get("X-Gotify-Key"); got != token {
				t.Errorf("X-Gotify-Key = %q, want %q", got, token)
			}
			if req.URL.Query().Get("token") != "" {
				t.Error("token must not be sent in the URL")
			}
			if body.Message != "hello" || body.Title != "scan" {
				t.Errorf("body = %+v, want message hello and title scan", body)
			}
		})
	}
}

func TestSendDefaultTitle(t *testing.T) {
	var req http.Request
	var body messageRequest
	opts := newTestServer(t, http.StatusOK, &req, &body)
	opts.GotifyToken = "AbCdEfGhIjKlMnO"

	p, err := New([]*Options{opts}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Send("hello", ""); err != nil {
		t.Fatalf("send: %s", err)
	}
	if body.Title != defaultTitle {
		t.Errorf("title = %q, want %q", body.Title, defaultTitle)
	}
}

func TestSendErrorStatus(t *testing.T) {
	var req http.Request
	var body messageRequest
	opts := newTestServer(t, http.StatusUnauthorized, &req, &body)
	opts.GotifyToken = "AbCdEfGhIjKlMnO"

	p, err := New([]*Options{opts}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Send("hello", ""); err == nil {
		t.Fatal("expected an error for a 401 response")
	}
}

func TestGotifyCheckRedirect(t *testing.T) {
	for _, tc := range []struct {
		from, to string
		follow   bool
	}{
		{"https://gotify.example/message", "https://Gotify.Example/message", true},
		{"http://gotify.example:8080/message", "http://gotify.example:8080/other", true},
		{"http://gotify.example/message", "https://gotify.example/message", true},
		{"http://gotify.example:80/message", "https://gotify.example:443/message", true},
		{"http://gotify.example:8080/message", "https://gotify.example:8080/message", true},
		{"https://gotify.example/message", "https://attacker.example/message", false},
		{"https://gotify.example/message", "https://gotify.example:8443/message", false},
		{"http://gotify.example:8080/message", "http://gotify.example:9090/message", false},
		{"http://gotify.example:8080/message", "https://gotify.example/message", false},
		{"https://gotify.example/message", "http://gotify.example/message", false},
		{"https://gotify.example:8443/message", "http://gotify.example:8443/message", false},
	} {
		viaReq, err := http.NewRequest(http.MethodPost, tc.from, nil)
		if err != nil {
			t.Fatal(err)
		}
		req, err := http.NewRequest(http.MethodGet, tc.to, nil)
		if err != nil {
			t.Fatal(err)
		}
		err = gotifyCheckRedirect(req, []*http.Request{viaReq})
		if tc.follow && err != nil {
			t.Errorf("%s -> %s was rejected: %v", tc.from, tc.to, err)
		}
		if !tc.follow && err != http.ErrUseLastResponse {
			t.Errorf("%s -> %s returned %v, want http.ErrUseLastResponse", tc.from, tc.to, err)
		}
	}
}

func TestSendDoesNotLeakTokenToAnotherPort(t *testing.T) {
	var leaked string
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		leaked = r.Header.Get("X-Gotify-Key")
		w.WriteHeader(http.StatusOK)
	}))
	defer other.Close()

	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/message", http.StatusTemporaryRedirect)
	}))
	defer origin.Close()

	// both servers listen on 127.0.0.1, so the redirect keeps the host and
	// changes only the port
	u, err := url.Parse(origin.URL)
	if err != nil {
		t.Fatal(err)
	}
	host, port, err := net.SplitHostPort(u.Host)
	if err != nil {
		t.Fatal(err)
	}
	opts := &Options{GotifyHost: host, GotifyPort: port, GotifyToken: "secret-token", GotifyDisableTLS: true}
	if err := opts.send("hello"); err == nil {
		t.Fatal("redirect to another port was followed")
	}
	if leaked != "" {
		t.Fatalf("gotify token sent to another port: %q", leaked)
	}
}

func TestSendDoesNotLeakTokenOnCrossHostRedirect(t *testing.T) {
	var leaked string
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		leaked = r.Header.Get("X-Gotify-Key")
		w.WriteHeader(http.StatusOK)
	}))
	defer other.Close()

	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/message", http.StatusTemporaryRedirect)
	}))
	defer origin.Close()

	originURL, err := url.Parse(origin.URL)
	if err != nil {
		t.Fatal(err)
	}
	_, port, err := net.SplitHostPort(originURL.Host)
	if err != nil {
		t.Fatal(err)
	}
	// localhost and 127.0.0.1 reach the same server but are different hosts,
	// so the redirect to 127.0.0.1 must not carry the token
	opts := &Options{GotifyHost: "localhost", GotifyPort: port, GotifyToken: "secret-token", GotifyDisableTLS: true}
	if err := opts.send("hello"); err == nil {
		t.Fatal("cross-host redirect was followed")
	}
	if leaked != "" {
		t.Fatalf("gotify token sent to another host: %q", leaked)
	}
}

func TestSendStopsAfterTenRedirects(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		http.Redirect(w, r, "/message", http.StatusTemporaryRedirect)
	}))
	defer srv.Close()

	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	host, port, err := net.SplitHostPort(u.Host)
	if err != nil {
		t.Fatal(err)
	}
	opts := &Options{GotifyHost: host, GotifyPort: port, GotifyToken: "secret-token", GotifyDisableTLS: true}
	if err := opts.send("hello"); err == nil {
		t.Fatal("expected redirect limit error")
	}
	if got := hits.Load(); got != 10 {
		t.Fatalf("expected 10 requests before stopping, got %d", got)
	}
}

func TestSendUsesDefaultClientTransport(t *testing.T) {
	orig := http.DefaultClient.Transport
	t.Cleanup(func() { http.DefaultClient.Transport = orig })

	var used bool
	http.DefaultClient.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		used = true
		return &http.Response{
			StatusCode: http.StatusOK,
			Status:     "200 OK",
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader("{}")),
			Request:    req,
		}, nil
	})

	opts := &Options{GotifyHost: "gotify.example", GotifyPort: "8080", GotifyToken: "secret-token", GotifyDisableTLS: true}
	if err := opts.send("hello"); err != nil {
		t.Fatalf("send: %s", err)
	}
	if !used {
		t.Fatal("gotify request did not use http.DefaultClient.Transport")
	}
}
