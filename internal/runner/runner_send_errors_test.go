package runner

import (
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/projectdiscovery/notify/pkg/providers"
	"github.com/projectdiscovery/notify/pkg/providers/custom"
	"github.com/projectdiscovery/notify/pkg/types"
)

func TestRunReportsProviderSendFailure(t *testing.T) {
	// A webhook on a dead port: the listener is closed before the run starts,
	// so the provider's send fails with a connection error.
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	deadURL := "http://" + listener.Addr().String()
	require.NoError(t, listener.Close())

	dataFile := filepath.Join(t.TempDir(), "msg.txt")
	require.NoError(t, os.WriteFile(dataFile, []byte("alert\n"), 0o644))

	options := &types.Options{Data: dataFile, CharLimit: 4000}
	prClient, err := providers.New(&providers.ProviderOptions{
		Custom: []*custom.Options{{CustomWebhookURL: deadURL, CustomMethod: "POST"}},
	}, options)
	require.NoError(t, err)

	r := &Runner{options: options, providers: prClient}
	require.Error(t, r.Run())
}
