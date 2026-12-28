package telegram

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

// captureServer records the request a send makes and answers with the body the
// Bot API returns on success.
type captureServer struct {
	*httptest.Server
	requests []messageRequest
	paths    []string
}

func newCaptureServer(t *testing.T) *captureServer {
	t.Helper()
	cs := &captureServer{}
	cs.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request messageRequest
		require.NoError(t, json.NewDecoder(r.Body).Decode(&request))
		cs.requests = append(cs.requests, request)
		cs.paths = append(cs.paths, r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"result":{"message_id":1}}`))
	}))
	t.Cleanup(cs.Close)
	previous := apiBaseURL
	apiBaseURL = cs.URL
	t.Cleanup(func() { apiBaseURL = previous })
	return cs
}

func send(t *testing.T, options *Options) error {
	t.Helper()
	provider, err := New([]*Options{options}, nil)
	require.NoError(t, err)
	require.Len(t, provider.Telegram, 1)
	return provider.Send("test message", "")
}

func TestSendPostsToTheBotAPI(t *testing.T) {
	cs := newCaptureServer(t)
	require.NoError(t, send(t, &Options{ID: "1", TelegramAPIKey: "123456:AAbbCCdd", TelegramChatID: "-1001234567890"}))

	require.Len(t, cs.requests, 1)
	require.Equal(t, "/bot123456:AAbbCCdd/sendMessage", cs.paths[0])
	request := cs.requests[0]
	require.Equal(t, "-1001234567890", request.ChatID)
	require.Equal(t, "test message", request.Text)
	require.Empty(t, request.ParseMode, "parse mode None is the API's own default and is not sent")
	require.True(t, request.DisableWebPagePreview, "previews stay off unless telegram_preview is set")
	require.Zero(t, request.MessageThreadID)
}

func TestSendCarriesParseModeAndPreview(t *testing.T) {
	cs := newCaptureServer(t)
	require.NoError(t, send(t, &Options{
		ID:                "1",
		TelegramAPIKey:    "token",
		TelegramChatID:    "42",
		TelegramParseMode: "MarkdownV2",
		TelegramPreview:   true,
	}))
	require.Equal(t, "MarkdownV2", cs.requests[0].ParseMode)
	require.False(t, cs.requests[0].DisableWebPagePreview)
}

func TestSendPutsTheThreadIDInTheTopic(t *testing.T) {
	cs := newCaptureServer(t)
	require.NoError(t, send(t, &Options{
		ID:               "1",
		TelegramAPIKey:   "token",
		TelegramChatID:   "-1001234567890",
		TelegramThreadID: "42",
	}))
	require.Equal(t, "-1001234567890", cs.requests[0].ChatID)
	require.Equal(t, 42, cs.requests[0].MessageThreadID)
}

// A chat id may carry its topic as `chat:thread`, the form notify has always
// accepted, and the thread still has to reach the API as message_thread_id.
func TestSendSplitsAChatIDThatCarriesItsThread(t *testing.T) {
	cs := newCaptureServer(t)
	require.NoError(t, send(t, &Options{
		ID:             "1",
		TelegramAPIKey: "token",
		TelegramChatID: "-1001234567890:42",
	}))
	require.Equal(t, "-1001234567890", cs.requests[0].ChatID)
	require.Equal(t, 42, cs.requests[0].MessageThreadID)
}

// The API's refusal has to come back as an error, with its own description.
func TestSendReturnsTheAPIRefusal(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"ok":false,"error_code":400,"description":"Bad Request: chat not found"}`))
	}))
	t.Cleanup(server.Close)
	previous := apiBaseURL
	apiBaseURL = server.URL
	t.Cleanup(func() { apiBaseURL = previous })

	err := send(t, &Options{ID: "1", TelegramAPIKey: "token", TelegramChatID: "42"})
	require.Error(t, err)
	require.Contains(t, err.Error(), "chat not found")
}

// A 200 that still says ok:false is a failure.
func TestSendRejectsAnUnsuccessfulBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"ok":false,"description":"Bad Request: message is too long"}`))
	}))
	t.Cleanup(server.Close)
	previous := apiBaseURL
	apiBaseURL = server.URL
	t.Cleanup(func() { apiBaseURL = previous })

	err := send(t, &Options{ID: "1", TelegramAPIKey: "token", TelegramChatID: "42"})
	require.Error(t, err)
	require.Contains(t, err.Error(), "message is too long")
}
