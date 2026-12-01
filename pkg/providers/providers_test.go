package providers

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/projectdiscovery/notify/pkg/types"
)

type failingProvider struct{ err error }

func (p *failingProvider) Send(_, _ string) error { return p.err }

func TestClientSendReturnsProviderErrors(t *testing.T) {
	client := &Client{
		providers: []Provider{&failingProvider{err: errors.New("delivery failed")}},
		options:   &types.Options{},
	}

	err := client.Send("hello")
	require.Error(t, err)
	require.Contains(t, err.Error(), "delivery failed")
}
