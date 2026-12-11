package runner

import (
	"testing"

	"github.com/projectdiscovery/notify/pkg/types"
	"github.com/stretchr/testify/require"
)

// A proxy notify cannot use must fail up front. Otherwise a nil proxy URL
// makes traffic go out direct, and a missing scheme fails every send with an
// obscure error.
func TestValidateProxyFlag(t *testing.T) {
	for _, ok := range []string{"http://127.0.0.1:8080", "https://proxy.corp:3128", "socks5://127.0.0.1:1080", "socks5h://127.0.0.1:1080", "http://proxy.corp:65535"} {
		require.NoError(t, validateOptions(&types.Options{Proxy: ok}), ok)
	}

	for name, proxy := range map[string]string{
		"broken url":        "://bad",
		"no scheme":         "127.0.0.1:8080",
		"missing host":      "http://",
		"unknown scheme":    "ftp://127.0.0.1:21",
		"port out of range": "http://127.0.0.1:99999",
		"port zero":         "http://127.0.0.1:0",
	} {
		require.Error(t, validateOptions(&types.Options{Proxy: proxy}), name)
	}

	err := validateOptions(&types.Options{Proxy: "http://alice:s3cret@:bad"})
	require.Error(t, err)
	require.NotContains(t, err.Error(), "s3cret", "validation error must not echo proxy credentials")
}

// Negative values silently disable the throttle and the delay: the runner
// only applies them when > 0, so a typo goes unnoticed.
func TestValidateNegativeRateLimitAndDelay(t *testing.T) {
	require.NoError(t, validateOptions(&types.Options{RateLimit: 1, Delay: 1}))
	require.NoError(t, validateOptions(&types.Options{RateLimit: 0, Delay: 0}), "0 stays disabled")

	require.Error(t, validateOptions(&types.Options{RateLimit: -1}), "negative rate-limit")
	require.Error(t, validateOptions(&types.Options{Delay: -5}), "negative delay")
}
