package telegram

import (
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

// A send that never reached Telegram must not be reported as sent.
//
// shoutrrr's telegram service, which this provider used, turned a transport
// error into a nil error: with a proxy that is down, a DNS failure or a reset
// connection, notify logged "telegram notification sent" for a message that was
// never delivered, and nothing upstream had an error to retry.
func TestSendReportsATransportFailure(t *testing.T) {
	transport := errors.New("dial tcp: connect: connection refused")
	previous := http.DefaultClient.Transport
	http.DefaultClient.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, transport
	})
	t.Cleanup(func() { http.DefaultClient.Transport = previous })

	provider, err := New([]*Options{{ID: "1", TelegramAPIKey: "123456:AAbbCCdd", TelegramChatID: "-1001234567890"}}, nil)
	require.NoError(t, err)
	err = provider.Send("test message", "")
	require.Error(t, err, "a message that never left the machine is not a delivery")
	require.ErrorContains(t, err, "connection refused")
	// The transport error carries the request URL, and the Bot API puts the token
	// in that URL. The caller logs this error.
	require.NotContains(t, err.Error(), "123456:AAbbCCdd", "the bot token must not reach the log")
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) { return f(request) }
