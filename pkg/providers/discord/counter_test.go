package discord

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

// {{count}} must number the messages, as it does for every other provider.
func TestDiscordCountIncrements(t *testing.T) {
	var mu sync.Mutex
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		bodies = append(bodies, string(b))
		mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(srv.Close)
	p, err := New([]*Options{{ID: "d", DiscordWebHookURL: srv.URL, DiscordThreads: true, DiscordThreadID: "1", DiscordFormat: "n={{count}}"}}, nil)
	require.NoError(t, err)
	require.NoError(t, p.Send("x", ""))
	require.NoError(t, p.Send("y", ""))
	mu.Lock()
	defer mu.Unlock()
	require.Len(t, bodies, 2)
	require.True(t, strings.Contains(bodies[0], "n=1"), bodies[0])
	require.True(t, strings.Contains(bodies[1], "n=2"), bodies[1])
}
