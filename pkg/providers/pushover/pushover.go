package pushover

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/containrrr/shoutrrr"
	"github.com/pkg/errors"
	"go.uber.org/multierr"

	"github.com/projectdiscovery/gologger"
	"github.com/projectdiscovery/notify/pkg/utils"
	sliceutil "github.com/projectdiscovery/utils/slice"
)

type Provider struct {
	Pushover []*Options `yaml:"pushover,omitempty"`
	counter  int
}

type Options struct {
	ID               string   `yaml:"id,omitempty"`
	PushoverApiToken string   `yaml:"pushover_api_token,omitempty"`
	UserKey          string   `yaml:"pushover_user_key,omitempty"`
	PushoverDevices  []string `yaml:"pushover_devices,omitempty"`
	PushoverFormat   string   `yaml:"pushover_format,omitempty"`
}

func New(options []*Options, ids []string) (*Provider, error) {
	provider := &Provider{}

	for _, o := range options {
		if len(ids) == 0 || sliceutil.Contains(ids, o.ID) {
			provider.Pushover = append(provider.Pushover, o)
		}
	}

	provider.counter = 0

	return provider, nil
}

func (p *Provider) Send(message, CliFormat string) error {
	var PushoverErr error
	p.counter++
	for _, pr := range p.Pushover {
		msg := utils.FormatMessage(message, utils.SelectFormat(CliFormat, pr.PushoverFormat), p.counter)

		devices := make([]string, len(pr.PushoverDevices))
		for i, d := range pr.PushoverDevices {
			devices[i] = url.QueryEscape(d)
		}
		webhookURL := fmt.Sprintf("pushover://%s@%s/?devices=%s",
			url.UserPassword("shoutrrr", pr.PushoverApiToken).String(),
			url.PathEscape(pr.UserKey),
			strings.Join(devices, ","))
		err := shoutrrr.Send(webhookURL, msg)
		if err != nil {
			err = errors.Wrap(err, fmt.Sprintf("failed to send pushover notification for id: %s ", pr.ID))
			PushoverErr = multierr.Append(PushoverErr, err)
			continue
		}
		gologger.Verbose().Msgf("pushover notification sent for id: %s", pr.ID)
	}
	return PushoverErr
}
