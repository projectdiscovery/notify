package pushover

import (
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestSendEscapesTokenUserAndDevices(t *testing.T) {
	original := http.DefaultClient.Transport
	t.Cleanup(func() { http.DefaultClient.Transport = original })

	for _, tc := range []struct {
		name    string
		opts    *Options
		token   string
		user    string
		devices string
	}{
		{
			name:    "plain",
			opts:    &Options{ID: "p1", PushoverApiToken: "tok123", UserKey: "usr456", PushoverDevices: []string{"phone", "laptop"}},
			token:   "tok123",
			user:    "usr456",
			devices: "phone,laptop",
		},
		{
			name:    "reserved characters",
			opts:    &Options{ID: "p2", PushoverApiToken: "tok+1/2?x#y", UserKey: "usr%20key", PushoverDevices: []string{"dev&priority=2", "tab#1+2"}},
			token:   "tok+1/2?x#y",
			user:    "usr%20key",
			devices: "dev&priority=2,tab#1+2",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var form url.Values
			http.DefaultClient.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
				body, err := io.ReadAll(r.Body)
				require.NoError(t, err)
				form, err = url.ParseQuery(string(body))
				require.NoError(t, err)
				return &http.Response{
					StatusCode: http.StatusOK,
					Status:     "200 OK",
					Body:       io.NopCloser(strings.NewReader(`{"status":1}`)),
					Request:    r,
				}, nil
			})

			p, err := New([]*Options{tc.opts}, nil)
			require.NoError(t, err)
			require.NoError(t, p.Send("hello", ""))
			require.Equal(t, tc.token, form.Get("token"))
			require.Equal(t, tc.user, form.Get("user"))
			require.Equal(t, tc.devices, form.Get("device"))
			require.Equal(t, "0", form.Get("priority"))
		})
	}
}
