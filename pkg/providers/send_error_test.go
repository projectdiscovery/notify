package providers

import (
	"errors"
	"testing"

	"github.com/projectdiscovery/notify/pkg/types"
	"github.com/stretchr/testify/require"
)

type failingProvider struct {
	err error
}

func (f failingProvider) Send(string, string) error {
	if f.err != nil {
		return f.err
	}
	return errors.New("the provider did not accept the message")
}

type recordingProvider struct {
	message string
}

func (r *recordingProvider) Send(message, _ string) error {
	r.message = message
	return nil
}

// A caller needs to know that nothing was delivered, so a send that failed
// cannot come back as success.
func TestSendReportsAFailedProvider(t *testing.T) {
	client := &Client{providers: []Provider{failingProvider{}}, options: &types.Options{}}

	require.Error(t, client.Send("alert"))
}

// A failing provider must not stop the providers after it, and every failure
// has to reach the caller, not only the first or the last one.
func TestSendKeepsDeliveringAndReportsEveryFailure(t *testing.T) {
	first := errors.New("the first provider rejected the message")
	second := errors.New("the second provider rejected the message")
	recorder := &recordingProvider{}

	client := &Client{
		providers: []Provider{failingProvider{err: first}, recorder, failingProvider{err: second}},
		options:   &types.Options{},
	}

	err := client.Send("alert")

	require.Error(t, err)
	require.Equal(t, "alert", recorder.message, "a provider after a failing one did not receive the message")
	require.Contains(t, err.Error(), first.Error())
	require.Contains(t, err.Error(), second.Error())
}

// Providers that accept the message report success.
func TestSendReportsSuccessWhenEveryProviderAcceptsTheMessage(t *testing.T) {
	client := &Client{
		providers: []Provider{&recordingProvider{}, &recordingProvider{}},
		options:   &types.Options{},
	}

	require.NoError(t, client.Send("alert"))
}
