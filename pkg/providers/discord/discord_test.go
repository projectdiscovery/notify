package discord

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// A username or an avatar URL with reserved characters has to reach Discord unchanged.
func TestSendKeepsUsernameAndAvatarURL(t *testing.T) {
	original := http.DefaultClient.Transport
	t.Cleanup(func() { http.DefaultClient.Transport = original })

	for _, options := range []*Options{
		{DiscordWebHookUsername: "notify", DiscordWebHookAvatarURL: "https://example.com/a.png"},
		{DiscordWebHookUsername: "notify", DiscordWebHookAvatarURL: "https://avatars.githubusercontent.com/u/50994705?s=200&v=4"},
		{DiscordWebHookUsername: "Recon & alerts #1 +50%", DiscordWebHookAvatarURL: "https://example.com/a%20b.png"},
	} {
		options.DiscordWebHookURL = "https://discord.com/api/webhooks/" + strings.Repeat("1", 18) + "/" + strings.Repeat("t", 68)
		var payload struct {
			Username  string `json:"username"`
			AvatarURL string `json:"avatar_url"`
		}
		http.DefaultClient.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
			require.Equal(t, options.DiscordWebHookURL, r.URL.String())
			require.NoError(t, json.NewDecoder(r.Body).Decode(&payload))
			return &http.Response{StatusCode: http.StatusNoContent, Status: "204 No Content", Body: io.NopCloser(strings.NewReader("")), Request: r}, nil
		})

		provider, err := New([]*Options{options}, nil)
		require.NoError(t, err)
		require.NoError(t, provider.Send("message", ""))
		require.Equal(t, options.DiscordWebHookUsername, payload.Username)
		require.Equal(t, options.DiscordWebHookAvatarURL, payload.AvatarURL)
	}
}
