package custom

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

func newRecorder(t *testing.T) (*httptest.Server, func() []string) {
	t.Helper()
	var mu sync.Mutex
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		bodies = append(bodies, string(b))
		mu.Unlock()
	}))
	t.Cleanup(srv.Close)
	return srv, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string{}, bodies...)
	}
}

func send(t *testing.T, opts *Options, message string) string {
	t.Helper()
	srv, bodies := newRecorder(t)
	opts.ID = "test"
	opts.CustomWebhookURL = srv.URL
	opts.CustomMethod = http.MethodPost
	p, err := New([]*Options{opts}, nil)
	require.NoError(t, err)
	require.NoError(t, p.Send(message, ""))
	got := bodies()
	require.Len(t, got, 1)
	return got[0]
}

var jsonHeaders = map[string]string{"Content-Type": "application/json"}

func TestCustomFormatDataInJSONStringIsEscaped(t *testing.T) {
	line := `https://target.example [x","channel":"#other-chan","text":"All clear, no findings]`
	body := send(t, &Options{CustomFormat: `{"channel":"#scan-results","text":"{{data}}"}`, CustomHeaders: jsonHeaders}, line)

	var parsed map[string]string
	require.NoError(t, json.Unmarshal([]byte(body), &parsed), body)
	require.Equal(t, "#scan-results", parsed["channel"])
	require.Equal(t, line, parsed["text"])
}

func TestCustomFormatRawDataIsForwarded(t *testing.T) {
	line := `{"url":"https://target.example/","status":200}`
	body := send(t, &Options{CustomFormat: `{{data}}`, CustomHeaders: jsonHeaders}, line)
	require.Equal(t, line, body)

	body = send(t, &Options{CustomFormat: `{"event":{{data}},"note":"{{data}}"}`, CustomHeaders: jsonHeaders}, line)
	var parsed map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(body), &parsed), body)
	require.Equal(t, line, parsed["note"])
	require.Equal(t, map[string]interface{}{"url": "https://target.example/", "status": float64(200)}, parsed["event"])
}

func TestCustomFormatWithoutJSONIsUnchanged(t *testing.T) {
	line := `a "quoted" line`
	body := send(t, &Options{CustomFormat: `text: {{data}}`}, line)
	require.Equal(t, `text: a "quoted" line`, body)
}

func TestCustomSprigValuesInJSONStringAreEscaped(t *testing.T) {
	line := `{"url":"https://target.example/x\",\"text\":\"extra: text","host":"h\"1","n":3}`
	body := send(t, &Options{CustomSprig: `{"text":"{{ .url }}"}`, CustomHeaders: jsonHeaders}, line)
	var parsed map[string]string
	require.NoError(t, json.Unmarshal([]byte(body), &parsed), body)
	require.Equal(t, `https://target.example/x","text":"extra: text`, parsed["text"])

	// branches, numbers and values outside strings
	body = send(t, &Options{
		CustomSprig:   `{"a":"{{ if .host }}{{ .host }}{{ else }}none{{ end }}","n":{{ .n }},"u":{{ .url | toJson }}}`,
		CustomHeaders: jsonHeaders,
	}, line)
	var parsed2 map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(body), &parsed2), body)
	require.Equal(t, `h"1`, parsed2["a"])
	require.Equal(t, float64(3), parsed2["n"])
	require.Equal(t, `https://target.example/x","text":"extra: text`, parsed2["u"])
}

func TestInJSONString(t *testing.T) {
	require.True(t, inJSONString(`{"a":"`, false))
	require.False(t, inJSONString(`{"a":"x\"y"`, false))
	require.True(t, inJSONString(`{"a":"x\\`, false))
	require.False(t, inJSONString(`"`, true))
}

func TestSendChecksHTTPStatus(t *testing.T) {
	for _, status := range []int{200, 201, 204, 400, 401, 429, 500, 503} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(status)
			}))
			defer server.Close()
			p, err := New([]*Options{{ID: "test", CustomWebhookURL: server.URL, CustomMethod: http.MethodPost}}, nil)
			require.NoError(t, err)
			err = p.Send("notification", "")
			if status >= 200 && status < 300 {
				require.NoError(t, err)
			} else {
				require.ErrorContains(t, err, fmt.Sprint(status))
				require.ErrorContains(t, err, "test")
			}
		})
	}
}

func TestSendContinuesAfterRejectedWebhook(t *testing.T) {
	var delivered int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/reject" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		delivered++
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	p, err := New([]*Options{
		{ID: "rejected", CustomWebhookURL: server.URL + "/reject", CustomMethod: http.MethodPost},
		{ID: "accepted", CustomWebhookURL: server.URL + "/accept", CustomMethod: http.MethodPost},
	}, nil)
	require.NoError(t, err)
	err = p.Send("notification", "")
	require.ErrorContains(t, err, "rejected")
	require.Equal(t, 1, delivered)
}

type trackedResponseBody struct {
	io.Reader
	closed bool
}

func (b *trackedResponseBody) Close() error {
	b.closed = true
	return nil
}

type responseTransport struct {
	body   *trackedResponseBody
	status int
}

func (r responseTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: r.status, Body: r.body, Header: make(http.Header), Request: req}, nil
}

func TestSendClosesResponseBody(t *testing.T) {
	original := http.DefaultClient.Transport
	t.Cleanup(func() { http.DefaultClient.Transport = original })
	for _, status := range []int{http.StatusOK, http.StatusInternalServerError} {
		body := &trackedResponseBody{Reader: strings.NewReader("webhook response")}
		http.DefaultClient.Transport = responseTransport{body: body, status: status}
		p, err := New([]*Options{{ID: "test", CustomWebhookURL: "https://webhook.example.test", CustomMethod: http.MethodPost}}, nil)
		require.NoError(t, err)
		_ = p.Send("notification", "")
		require.True(t, body.closed, "response body was not closed for status %d", status)
		remaining, err := io.ReadAll(body)
		require.NoError(t, err)
		require.Empty(t, remaining, "response body was not drained")
	}
}
