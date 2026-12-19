package custom

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"text/template"
	"time"

	"github.com/Masterminds/sprig"
	"github.com/pkg/errors"
	"go.uber.org/multierr"

	"github.com/projectdiscovery/gologger"
	"github.com/projectdiscovery/notify/pkg/utils"
	sliceutil "github.com/projectdiscovery/utils/slice"
)

type Provider struct {
	Custom  []*Options `yaml:"custom,omitempty"`
	counter int
}

type Options struct {
	ID               string            `yaml:"id,omitempty"`
	CustomWebhookURL string            `yaml:"custom_webhook_url,omitempty"`
	CustomMethod     string            `yaml:"custom_method,omitempty"`
	CustomHeaders    map[string]string `yaml:"custom_headers,omitempty"`
	CustomFormat     string            `yaml:"custom_format,omitempty"`
	CustomSprig      string            `yaml:"custom_sprig,omitempty"`
}

func New(options []*Options, ids []string) (*Provider, error) {
	provider := &Provider{}

	for _, o := range options {
		if len(ids) == 0 || sliceutil.Contains(ids, o.ID) {
			provider.Custom = append(provider.Custom, o)
		}
	}

	provider.counter = 0

	return provider, nil
}

func (p *Provider) Send(message, CliFormat string) error {
	var CustomErr error
	p.counter++

	for _, pr := range p.Custom {
		var msg string
		// the format from -msg-format wins over the configured one for every
		// branch below, as it always did for {{data}} (#161)
		format := utils.SelectFormat(CliFormat, pr.CustomFormat)
		if pr.CustomSprig != "" {
			// Convert a string to JSON
			data := make(map[string]interface{})
			if err := json.Unmarshal([]byte(message), &data); err != nil {
				err = errors.Wrap(err, fmt.Sprintf("failed to unmarshal message to JSON for id: %s ", pr.ID))
				CustomErr = multierr.Append(CustomErr, err)
				continue
			}

			funcMap := sprig.TxtFuncMap()
			// Add custom functions if needed using funcMap["funcName"] = func
			funcMap[jsonEscapeFunc] = escapeJSONString
			tmpl, err := template.New("sprig").Funcs(funcMap).Parse(pr.CustomSprig)
			if err != nil {
				err = errors.Wrap(err, fmt.Sprintf("failed to parse custom sprig template for id: %s ", pr.ID))
				CustomErr = multierr.Append(CustomErr, err)
				continue
			}
			// values come from the input line: escape the ones written
			// inside a JSON string so they cannot add fields
			if isJSONBody(pr.CustomHeaders, pr.CustomSprig) {
				escapeTemplateJSONStrings(tmpl)
			}
			var buf bytes.Buffer
			err = tmpl.Execute(&buf, data)
			if err != nil {
				err = errors.Wrap(err, fmt.Sprintf("failed to execute custom sprig template for id: %s: %s", pr.ID, data))
				CustomErr = multierr.Append(CustomErr, err)
				continue
			}
			msg = buf.String()
		} else if strings.Contains(format, "{{dataJsonString}}") {
			// Escape the message to a JSON string, then fill in the remaining
			// placeholders like the other formats do
			b, err := json.Marshal(message)
			if err != nil {
				return errors.Wrap(err, fmt.Sprintf("failed to escape message to JSON for id: %s: %s", pr.ID, message))
			}
			dataJsonString := string(b)

			// Replace the "{{dataJsonString}}" substring in the custom format with the escaped JSON string
			msg = utils.FormatMessageWith(message, format, p.counter, func(format, msg string) string {
				parts := strings.Split(format, "{{dataJsonString}}")
				for i := range parts {
					parts[i] = replaceDataJSON(parts[i], msg)
				}
				return strings.Join(parts, dataJsonString)
			})
		} else {
			// Otherwise, use the original message
			if isJSONBody(pr.CustomHeaders, format) {
				// {{data}} inside a JSON string is escaped
				msg = utils.FormatMessageWith(message, format, p.counter, replaceDataJSON)
			} else {
				msg = utils.FormatMessage(message, format, p.counter)
			}
		}

		body := bytes.NewBufferString(msg)

		r, err := http.NewRequest(pr.CustomMethod, pr.CustomWebhookURL, body)
		if err != nil {
			err = errors.Wrap(err, fmt.Sprintf("failed to send custom notification for id: %s: %s", pr.ID, msg))
			CustomErr = multierr.Append(CustomErr, err)
			continue
		}

		for k, v := range pr.CustomHeaders {
			r.Header.Set(k, v)
		}

		resp, err := newCustomClient(pr.CustomHeaders).Do(r)
		if err != nil {
			err = errors.Wrap(err, fmt.Sprintf("failed to send custom notification for id: %s: %s", pr.ID, msg))
			CustomErr = multierr.Append(CustomErr, err)
			continue
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
			CustomErr = multierr.Append(CustomErr, fmt.Errorf("failed to send custom notification for id: %s: unexpected HTTP status %d", pr.ID, resp.StatusCode))
			continue
		}
		gologger.Verbose().Msgf("custom notification sent for id: %s: %s", pr.ID, msg)
	}
	return CustomErr
}

// newCustomClient returns the client for one webhook. It uses
// http.DefaultClient.Transport so -proxy and -rate-limit apply.
func newCustomClient(headers map[string]string) *http.Client {
	client := &http.Client{
		Transport: http.DefaultClient.Transport,
		Timeout:   10 * time.Second,
	}
	if len(headers) > 0 {
		client.CheckRedirect = sameOriginRedirect
	}
	return client
}

// sameOriginRedirect follows redirects that stay on the webhook's origin,
// plus the usual HTTP to HTTPS upgrade on the same host. net/http copies
// custom headers to every redirect target and drops only Authorization and
// Cookie, so a redirect elsewhere would hand the custom headers, often an
// API key, to another server. Such a redirect is returned as the response
// and reported as a failed notification.
func sameOriginRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return errors.New("stopped after 10 redirects")
	}
	if len(via) == 0 || req.URL == nil || via[0].URL == nil {
		return nil
	}
	if !sameOrigin(via[0].URL, req.URL) {
		return http.ErrUseLastResponse
	}
	return nil
}

func sameOrigin(from, to *url.URL) bool {
	if !strings.EqualFold(from.Hostname(), to.Hostname()) {
		return false
	}
	fromScheme, toScheme := strings.ToLower(from.Scheme), strings.ToLower(to.Scheme)
	fromPort, toPort := effectivePort(from), effectivePort(to)
	if fromScheme == toScheme {
		return fromPort == toPort
	}
	// the standard upgrade from plain HTTP on port 80 to HTTPS on port 443
	return fromScheme == "http" && toScheme == "https" && fromPort == "80" && toPort == "443"
}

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
