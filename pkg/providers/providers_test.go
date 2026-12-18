package providers

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/projectdiscovery/notify/pkg/providers/custom"
	"github.com/projectdiscovery/notify/pkg/types"
)

// TestNewRejectsUnknownProvider covers a -provider/-p value that matches no
// provider group.  It used to be ignored, so the run exited successfully
// without sending anything.
func TestNewRejectsUnknownProvider(t *testing.T) {
	providerOptions := &ProviderOptions{
		Custom: []*custom.Options{{ID: "local", CustomWebhookURL: "http://127.0.0.1:1/hook"}},
	}

	_, err := New(providerOptions, &types.Options{Providers: []string{"slackk"}})
	require.Error(t, err)
	require.Contains(t, err.Error(), `unknown provider "slackk"`)
	require.Contains(t, err.Error(), "available: slack, discord")

	_, err = New(providerOptions, &types.Options{Providers: []string{"custom", "nosuch"}})
	require.Error(t, err)
	require.Contains(t, err.Error(), `unknown provider "nosuch"`)
}

// TestNewRejectsUnconfiguredProvider covers valid provider names that the
// provider config file does not contain.
func TestNewRejectsUnconfiguredProvider(t *testing.T) {
	providerOptions := &ProviderOptions{
		Custom: []*custom.Options{{ID: "local", CustomWebhookURL: "http://127.0.0.1:1/hook"}},
	}

	_, err := New(providerOptions, &types.Options{Providers: []string{"slack"}})
	require.Error(t, err)
	require.Contains(t, err.Error(), "none of the requested providers (slack) are configured")
}

// TestNewAcceptsConfiguredProviders keeps the working paths intact.
func TestNewAcceptsConfiguredProviders(t *testing.T) {
	providerOptions := &ProviderOptions{
		Custom: []*custom.Options{{ID: "local", CustomWebhookURL: "http://127.0.0.1:1/hook"}},
	}

	client, err := New(providerOptions, &types.Options{})
	require.NoError(t, err)
	require.Len(t, client.providers, 1)

	client, err = New(providerOptions, &types.Options{Providers: []string{"custom"}})
	require.NoError(t, err)
	require.Len(t, client.providers, 1)
}

func TestClientSendReturnsProviderErrors(t *testing.T) {
	client := &Client{
		providers: []Provider{&failingProvider{err: errors.New("delivery failed")}},
		options:   &types.Options{},
	}

	err := client.Send("hello")
	require.Error(t, err)
	require.Contains(t, err.Error(), "delivery failed")
}

// TestNewRejectsUnknownID covers a -id value that no configured entry of
// the selected providers uses.  It used to be ignored, so the run exited
// successfully without sending anything.
func TestNewRejectsUnknownID(t *testing.T) {
	providerOptions := &ProviderOptions{
		Custom: []*custom.Options{{ID: "local", CustomWebhookURL: "http://127.0.0.1:1/hook"}},
	}

	_, err := New(providerOptions, &types.Options{IDs: []string{"typo"}})
	require.Error(t, err)
	require.Contains(t, err.Error(), `unknown id "typo"`)

	_, err = New(providerOptions, &types.Options{IDs: []string{"local"}})
	require.NoError(t, err)

	// an unknown provider flag hides its ids from the selection, but with
	// no provider filter the configured id is found
	_, err = New(providerOptions, &types.Options{Providers: []string{"custom"}, IDs: []string{"local"}})
	require.NoError(t, err)
}
