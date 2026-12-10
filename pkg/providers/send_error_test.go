package providers

import (
	"errors"
	"testing"

	"github.com/projectdiscovery/notify/pkg/types"
	"github.com/stretchr/testify/require"
)

type failingProvider struct{}

func (failingProvider) Send(string, string) error {
	return errors.New("the provider did not accept the message")
}

// A caller needs to know that nothing was delivered, so a send that failed
// cannot come back as success.
func TestSendReportsAFailedProvider(t *testing.T) {
	client := &Client{providers: []Provider{failingProvider{}}, options: &types.Options{}}

	require.Error(t, client.Send("alert"))
}
