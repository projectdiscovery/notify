package httpreq

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

type notionError struct {
	Object  string `json:"object"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// A service that rejects a request answers with JSON too, so decoding the body
// says nothing about whether it accepted it. Reporting no error here is how a
// rejected notification reads as a delivered one.
func TestPostReportsARejectedRequest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"object":"error","status":400,"code":"validation_error","message":"Name is not a property that exists."}`))
	}))
	t.Cleanup(srv.Close)

	var out notionError
	err := NewClient().Post(srv.URL, map[string]string{"a": "b"}, http.Header{}, &out)

	require.Error(t, err, "a 400 response was reported as a successful post")
	require.Contains(t, err.Error(), "400", "the error names the status")
	require.Contains(t, err.Error(), "Name is not a property that exists.", "the error carries what the service said")
}

func TestPostDecodesAnAcceptedResponse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"object":"page","id":"abc"}`))
	}))
	t.Cleanup(srv.Close)

	var out notionError
	require.NoError(t, NewClient().Post(srv.URL, map[string]string{"a": "b"}, http.Header{}, &out))
	require.Equal(t, "page", out.Object)
}

func TestGetReportsARejectedRequest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte("no such object"))
	}))
	t.Cleanup(srv.Close)

	var out map[string]any
	err := NewClient().Get(srv.URL, &out)

	require.Error(t, err, "a 404 response was reported as a successful get")
	require.Contains(t, err.Error(), "404")
	require.Contains(t, err.Error(), "no such object")
}

// Get used to decode into a copy of the caller's interface, so a successful
// response left the caller's value empty.
func TestGetDecodesIntoTheCallersValue(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	t.Cleanup(srv.Close)

	var out map[string]any
	require.NoError(t, NewClient().Get(srv.URL, &out))
	require.Equal(t, map[string]any{"ok": true}, out)
}

// A rejection with a body larger than the error budget still names the status,
// and the message stays short.
func TestPostTruncatesALargeErrorBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(strings.Repeat("x", 64<<10)))
	}))
	t.Cleanup(srv.Close)

	var out map[string]any
	err := NewClient().Post(srv.URL, map[string]string{"a": "b"}, http.Header{}, &out)

	require.Error(t, err)
	require.Contains(t, err.Error(), "500")
	require.LessOrEqual(t, len(err.Error()), maxErrorBody+64, "the error carries a bounded prefix of the body")
}
