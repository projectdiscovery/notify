package gotify

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/pkg/errors"
	"go.uber.org/multierr"

	"github.com/projectdiscovery/gologger"
	"github.com/projectdiscovery/notify/pkg/utils"
	sliceutil "github.com/projectdiscovery/utils/slice"
)

type Provider struct {
	Gotify  []*Options `yaml:"gotify,omitempty"`
	counter int
}

type Options struct {
	ID               string `yaml:"id,omitempty"`
	GotifyHost       string `yaml:"gotify_host,omitempty"`
	GotifyPort       string `yaml:"gotify_port,omitempty"`
	GotifyToken      string `yaml:"gotify_token,omitempty"`
	GotifyFormat     string `yaml:"gotify_format,omitempty"`
	GotifyDisableTLS bool   `yaml:"gotify_disabletls,omitempty"`
	GotifyTitle      string `yaml:"gotify_title,omitempty"`
}

func New(options []*Options, ids []string) (*Provider, error) {
	provider := &Provider{}

	for _, o := range options {
		if len(ids) == 0 || sliceutil.Contains(ids, o.ID) {
			provider.Gotify = append(provider.Gotify, o)
		}
	}

	provider.counter = 0

	return provider, nil
}

func (p *Provider) Send(message, CliFormat string) error {
	var GotifyErr error
	p.counter++

	for _, pr := range p.Gotify {
		msg := utils.FormatMessage(message, utils.SelectFormat(CliFormat, pr.GotifyFormat), p.counter)
		err := pr.send(msg)
		if err != nil {
			err = errors.Wrap(err, fmt.Sprintf("failed to send gotify notification for id: %s ", pr.ID))
			GotifyErr = multierr.Append(GotifyErr, err)
			continue
		}
		gologger.Verbose().Msgf("gotify notification sent for id: %s", pr.ID)
	}

	return GotifyErr
}

// defaultTitle is the title shoutrrr used, kept so existing setups see no change.
const defaultTitle = "Shoutrrr notification"

type messageRequest struct {
	Message  string `json:"message"`
	Title    string `json:"title"`
	Priority int    `json:"priority"`
}

type errorResponse struct {
	Error       string `json:"error"`
	Description string `json:"errorDescription"`
}

// gotifyCheckRedirect follows redirects on the configured host and port, and
// the default HTTP to HTTPS upgrade (port 80 to 443) of that host. It stops
// before the Gotify token is sent to another host, another port or over a
// downgrade from HTTPS to HTTP.
func gotifyCheckRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return errors.New("stopped after 10 redirects")
	}
	if len(via) == 0 || req.URL == nil || via[0].URL == nil {
		return nil
	}
	if !sameGotifyOrigin(via[0].URL, req.URL) {
		return http.ErrUseLastResponse
	}
	return nil
}

// sameGotifyOrigin reports whether a redirect from "from" to "to" may carry
// the Gotify token.
func sameGotifyOrigin(from, to *url.URL) bool {
	if !strings.EqualFold(from.Hostname(), to.Hostname()) {
		return false
	}
	fromScheme, toScheme := strings.ToLower(from.Scheme), strings.ToLower(to.Scheme)
	fromPort, toPort := effectivePort(from), effectivePort(to)
	switch {
	case fromScheme == toScheme:
		return fromPort == toPort
	case fromScheme == "http" && toScheme == "https":
		// A reverse proxy's HTTP to HTTPS redirect, or one to the same port.
		return fromPort == toPort || (fromPort == "80" && toPort == "443")
	default:
		// HTTPS to HTTP would send the token in clear text.
		return false
	}
}

// effectivePort returns the port of u, or the default port of its scheme.
func effectivePort(u *url.URL) string {
	if port := u.Port(); port != "" {
		return port
	}
	switch strings.ToLower(u.Scheme) {
	case "https":
		return "443"
	case "http":
		return "80"
	}
	return ""
}

// gotifyHTTPClient builds the client for a Gotify send. It reuses the
// runner's transport so -proxy and -rate-limit apply, while keeping the
// historical TLS skip-verify behavior when TLS is disabled.
func gotifyHTTPClient(o *Options) *http.Client {
	transport := http.DefaultClient.Transport
	if transport == nil {
		transport = http.DefaultTransport
	}
	if o.GotifyDisableTLS {
		throttled, isThrottled := transport.(*utils.ThrottledTransport)
		base := transport
		if isThrottled {
			base = throttled.Base()
		}
		if baseTransport, ok := base.(*http.Transport); ok {
			clone := baseTransport.Clone()
			if clone.TLSClientConfig == nil {
				clone.TLSClientConfig = &tls.Config{}
			} else {
				clone.TLSClientConfig = clone.TLSClientConfig.Clone()
			}
			clone.TLSClientConfig.InsecureSkipVerify = true
			if isThrottled {
				transport = throttled.WithBase(clone)
			} else {
				transport = clone
			}
		}
	}
	return &http.Client{
		Timeout:       10 * time.Second,
		CheckRedirect: gotifyCheckRedirect,
		Transport:     transport,
	}
}

// send talks to the Gotify API directly because shoutrrr only accepts the
// legacy 15-char tokens and rejects the "gtfya." tokens issued by Gotify 3.
func (o *Options) send(msg string) error {
	title := o.GotifyTitle
	if title == "" {
		title = defaultTitle
	}
	body, err := json.Marshal(messageRequest{Message: msg, Title: title})
	if err != nil {
		return err
	}

	scheme := "https"
	if o.GotifyDisableTLS {
		scheme = "http"
	}
	req, err := http.NewRequest(http.MethodPost, fmt.Sprintf("%s://%s:%s/message", scheme, o.GotifyHost, o.GotifyPort), bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	// A header keeps the token out of URLs, which end up in proxy and server logs.
	req.Header.Set("X-Gotify-Key", o.GotifyToken)

	resp, err := gotifyHTTPClient(o).Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		var e errorResponse
		_ = json.NewDecoder(resp.Body).Decode(&e)
		return fmt.Errorf("gotify responded with %s: %s %s", resp.Status, e.Error, e.Description)
	}
	return nil
}
