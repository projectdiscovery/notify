package custom

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

// {{count}} must number the messages, as it does for every other provider.
func TestCustomCountIncrements(t *testing.T) {
	srv, bodies := newRecorder(t)
	p, err := New([]*Options{{ID: "a", CustomWebhookURL: srv.URL, CustomMethod: http.MethodPost, CustomFormat: "n={{count}}"}}, nil)
	require.NoError(t, err)
	require.NoError(t, p.Send("x", ""))
	require.NoError(t, p.Send("y", ""))
	require.Equal(t, []string{"n=1", "n=2"}, bodies())
}

// A message that is not JSON breaks the sprig entries only; the other custom
// webhooks must still get it and the error is reported.
func TestCustomSprigNonJSONDoesNotSkipOtherWebhooks(t *testing.T) {
	srv, bodies := newRecorder(t)
	p, err := New([]*Options{
		{ID: "sprig", CustomWebhookURL: srv.URL, CustomMethod: http.MethodPost, CustomSprig: `{"v":"{{.a}}"}`},
		{ID: "plain", CustomWebhookURL: srv.URL, CustomMethod: http.MethodPost, CustomFormat: "{{data}}"},
	}, nil)
	require.NoError(t, err)
	require.Error(t, p.Send("not json", ""))
	require.Equal(t, []string{"not json"}, bodies())
}
