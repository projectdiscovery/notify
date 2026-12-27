package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/projectdiscovery/goflags"
	"github.com/stretchr/testify/require"

	"github.com/projectdiscovery/notify/internal/runner"
	"github.com/projectdiscovery/notify/pkg/types"
)

// parseArgs runs readConfig with args and with a config directory of its own,
// because goflags reads config.yaml there and creates it when it is missing.
func parseArgs(t *testing.T, args ...string) *types.Options {
	t.Helper()

	dir := t.TempDir()
	for _, name := range []string{"HOME", "USERPROFILE", "XDG_CONFIG_HOME", "AppData"} {
		t.Setenv(name, dir)
	}

	oldArgs, oldOptions, oldCfgFile := os.Args, options, cfgFile
	t.Cleanup(func() { os.Args, options, cfgFile = oldArgs, oldOptions, oldCfgFile })

	os.Args = append([]string{"notify"}, args...)
	options = &types.Options{}
	readConfig()
	return options
}

// TestIDFlagKeepsCase covers ids with capital letters. The provider config is
// matched exactly, so a lowercased -id could never select such an entry.
func TestIDFlagKeepsCase(t *testing.T) {
	providerConfig := filepath.Join(t.TempDir(), "provider-config.yaml")
	require.NoError(t, os.WriteFile(providerConfig, []byte(`custom:
  - id: "Recon"
    custom_webhook_url: "http://127.0.0.1:1/hook"
  - id: "scans"
    custom_webhook_url: "http://127.0.0.1:1/hook"
`), 0600))

	want := goflags.StringSlice{"Recon", "scans"}

	t.Run("flag", func(t *testing.T) {
		opts := parseArgs(t, "-provider-config", providerConfig, "-id", "Recon, scans")
		require.Equal(t, want, opts.IDs)
		_, err := runner.NewRunner(opts)
		require.NoError(t, err)
	})

	t.Run("config file", func(t *testing.T) {
		config := filepath.Join(t.TempDir(), "config.yaml")
		require.NoError(t, os.WriteFile(config, []byte("id: [\"Recon\", \"scans\"]\n"), 0600))

		opts := parseArgs(t, "-provider-config", providerConfig, "-config", config)
		require.Equal(t, want, opts.IDs)
		_, err := runner.NewRunner(opts)
		require.NoError(t, err)
	})
}

// TestIDFlagFallsBackToLowercase keeps "-id RECON" selecting an entry named
// "recon", as it did when -id was lowercased.
func TestIDFlagFallsBackToLowercase(t *testing.T) {
	providerConfig := filepath.Join(t.TempDir(), "provider-config.yaml")
	require.NoError(t, os.WriteFile(providerConfig, []byte(`custom:
  - id: "recon"
    custom_webhook_url: "http://127.0.0.1:1/hook"
  - id: "Scans"
    custom_webhook_url: "http://127.0.0.1:1/hook"
`), 0600))

	opts := parseArgs(t, "-provider-config", providerConfig, "-id", "RECON,Scans")
	_, err := runner.NewRunner(opts)
	require.NoError(t, err)
	require.Equal(t, goflags.StringSlice{"recon", "Scans"}, opts.IDs)

	opts = parseArgs(t, "-provider-config", providerConfig, "-id", "SCANS")
	_, err = runner.NewRunner(opts)
	require.ErrorContains(t, err, `unknown id "SCANS"`)
}

// TestProviderFlagIgnoresCase keeps "-provider Slack" working: the provider
// names are a fixed lowercase list.
func TestProviderFlagIgnoresCase(t *testing.T) {
	require.Equal(t, goflags.StringSlice{"slack", "telegram"}, parseArgs(t, "-provider", "Slack,Telegram").Providers)
}
