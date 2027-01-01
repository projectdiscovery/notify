package googlechat

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestSendEscapesSpaceKeyAndToken(t *testing.T) {
	original := http.DefaultClient.Transport
	t.Cleanup(func() { http.DefaultClient.Transport = original })

	for _, tc := range []struct {
		name  string
		opts  *Options
		space string
		key   string
		token string
	}{
		{
			name:  "plain",
			opts:  &Options{ID: "g1", Space: "AAAA1234", Key: "key123", Token: "tok456"},
			space: "AAAA1234",
			key:   "key123",
			token: "tok456",
		},
		{
			name:  "reserved query and fragment characters",
			opts:  &Options{ID: "g2", Space: "space+1%2", Key: "a+b/c=d&extra=1", Token: "tok#frag?x=1%20"},
			space: "space+1%2",
			key:   "a+b/c=d&extra=1",
			token: "tok#frag?x=1%20",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var gotPath, gotKey, gotToken string
			var extraKeys []string
			http.DefaultClient.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
				gotPath = r.URL.Path
				q := r.URL.Query()
				gotKey = q.Get("key")
				gotToken = q.Get("token")
				for k := range q {
					if k != "key" && k != "token" {
						extraKeys = append(extraKeys, k)
					}
				}
				return &http.Response{
					StatusCode: http.StatusOK,
					Status:     "200 OK",
					Body:       io.NopCloser(strings.NewReader(`{}`)),
					Request:    r,
				}, nil
			})

			p, err := New([]*Options{tc.opts}, nil)
			require.NoError(t, err)
			require.NoError(t, p.Send("hello", ""))
			require.Equal(t, "/v1/spaces/"+tc.space+"/messages", gotPath)
			require.Equal(t, tc.key, gotKey)
			require.Equal(t, tc.token, gotToken)
			require.Empty(t, extraKeys)
		})
	}
}
