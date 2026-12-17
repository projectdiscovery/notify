package custom

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

// -msg-format must override the configured custom_format for every placeholder,
// the way #161 asked for: {{data}} already worked, {{dataJsonString}} did not.
func TestCustomCLIFormatOverridesDataJSONString(t *testing.T) {
	line := `{"a":1}`
	tests := []struct {
		name         string
		configFormat string
		cliFormat    string
		want         string
	}{
		{"data", `{"cfg":"{{data}}"}`, `{"cli":"{{data}}"}`, `{"cli":"{\"a\":1}"}`},
		{"dataJsonString", `{"cfg":{{dataJsonString}}}`, `{"cli":{{dataJsonString}}}`, `{"cli":"{\"a\":1}"}`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			srv, bodies := newRecorder(t)
			p, err := New([]*Options{{
				ID:               "cli",
				CustomWebhookURL: srv.URL,
				CustomMethod:     http.MethodPost,
				CustomFormat:     test.configFormat,
				CustomHeaders:    jsonHeaders,
			}}, nil)
			require.NoError(t, err)
			require.NoError(t, p.Send(line, test.cliFormat))
			require.Equal(t, []string{test.want}, bodies())
		})
	}
}

// A {{dataJsonString}} format fills the other placeholders in, as the {{data}}
// formats do; the count used to be sent as a literal.
func TestCustomDataJSONStringFillsCount(t *testing.T) {
	srv, bodies := newRecorder(t)
	p, err := New([]*Options{{
		ID:               "count",
		CustomWebhookURL: srv.URL,
		CustomMethod:     http.MethodPost,
		CustomFormat:     `{"n":"{{count}}","text":{{dataJsonString}}}`,
		CustomHeaders:    jsonHeaders,
	}}, nil)
	require.NoError(t, err)
	require.NoError(t, p.Send(`{"a":1}`, ""))
	require.NoError(t, p.Send(`{"a":2}`, ""))
	require.Equal(t, []string{`{"n":"1","text":"{\"a\":1}"}`, `{"n":"2","text":"{\"a\":2}"}`}, bodies())
}

// A format that uses both {{data}} and {{dataJsonString}} fills both.
func TestCustomDataJSONStringFillsData(t *testing.T) {
	srv, bodies := newRecorder(t)
	p, err := New([]*Options{{
		ID:               "both",
		CustomWebhookURL: srv.URL,
		CustomMethod:     http.MethodPost,
		CustomFormat:     `{"event":{{data}},"text":{{dataJsonString}}}`,
		CustomHeaders:    jsonHeaders,
	}}, nil)
	require.NoError(t, err)
	require.NoError(t, p.Send(`{"a":1}`, ""))
	require.Equal(t, []string{`{"event":{"a":1},"text":"{\"a\":1}"}`}, bodies())
}

// A scanned line that holds the {{dataJsonString}} placeholder is inserted as
// written and not replaced again.
func TestCustomDataJSONStringKeepsPlaceholderInLine(t *testing.T) {
	srv, bodies := newRecorder(t)
	p, err := New([]*Options{{
		ID:               "both",
		CustomWebhookURL: srv.URL,
		CustomMethod:     http.MethodPost,
		CustomFormat:     `{"event":{{data}},"text":{{dataJsonString}}}`,
		CustomHeaders:    jsonHeaders,
	}}, nil)
	require.NoError(t, err)
	require.NoError(t, p.Send(`{"a":"{{dataJsonString}}"}`, ""))
	require.Equal(t, []string{`{"event":{"a":"{{dataJsonString}}"},"text":"{\"a\":\"{{dataJsonString}}\"}"}`}, bodies())
}
