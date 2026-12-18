package runner

import (
	"bufio"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/containrrr/shoutrrr"
	"github.com/pkg/errors"
	"gopkg.in/yaml.v3"

	"go.uber.org/multierr"

	"github.com/projectdiscovery/gologger"
	"github.com/projectdiscovery/notify/pkg/providers"
	"github.com/projectdiscovery/notify/pkg/types"
	"github.com/projectdiscovery/notify/pkg/utils"
	fileutil "github.com/projectdiscovery/utils/file"
)

// Runner contains the internal logic of the program
type Runner struct {
	options   *types.Options
	providers *providers.Client
}

// NewRunner instance
func NewRunner(options *types.Options) (*Runner, error) {
	var providerOptions providers.ProviderOptions

	usingDefaultPath := options.ProviderConfig == ""
	if usingDefaultPath {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		options.ProviderConfig = filepath.Join(home, types.DefaultProviderConfigLocation)
		gologger.Print().Msgf("Using default provider config: %s\n", options.ProviderConfig)
	}

	if _, statErr := os.Stat(options.ProviderConfig); os.IsNotExist(statErr) {
		if !usingDefaultPath {
			// User explicitly specified a config path that does not exist — surface an error.
			return nil, errors.Errorf("provider config file not found: %s", options.ProviderConfig)
		}
		// Default path does not exist yet: create directory and write a commented template
		// so the user knows what to fill in. Avoids a fatal error on first run.
		if mkdirErr := os.MkdirAll(filepath.Dir(options.ProviderConfig), 0700); mkdirErr != nil {
			return nil, errors.Wrap(mkdirErr, "could not create provider config directory")
		}
		defaultConfig := `# notify provider configuration
# Fill in your provider details below. Full documentation:
# https://docs.projectdiscovery.io/tools/notify/provider-config
#
# Example:
# slack:
#   - id: "my-slack"
#     slack_webhook_url: "https://hooks.slack.com/services/..."
#     slack_username: "notify"
#     slack_format: "{{data}}"
`
		if writeErr := os.WriteFile(options.ProviderConfig, []byte(defaultConfig), 0600); writeErr != nil {
			gologger.Warning().Msgf("Could not create default provider config at %s: %s\n", options.ProviderConfig, writeErr)
		} else {
			gologger.Info().Msgf("Created default provider config at %s — please add your provider credentials.\n", options.ProviderConfig)
		}
	}

	reader, err := fileutil.SubstituteConfigFromEnvVars(options.ProviderConfig)
	if err != nil {
		return nil, err
	}

	// Decode may return io.EOF when the config file is empty or contains only comments.
	// In that case providerOptions remains zero-valued, which is safe — the providers
	// client will simply have no channels configured.
	if parseErr := yaml.NewDecoder(reader).Decode(&providerOptions); parseErr != nil {
		if !errors.Is(parseErr, io.EOF) {
			return nil, errors.Wrap(parseErr, "could not parse provider config file")
		}
	}

	shoutrrr.SetLogger(log.New(io.Discard, "", 0))

	prClient, err := providers.New(&providerOptions, options)
	if err != nil {
		return nil, err
	}

	return &Runner{options: options, providers: prClient}, nil
}

// Run polling and notification
func (r *Runner) Run() error {
	defaultTransport := http.DefaultTransport.(*http.Transport)
	if r.options.Proxy != "" {
		proxyurl, err := url.Parse(r.options.Proxy)
		if err != nil || proxyurl == nil {
			gologger.Warning().Msgf("supplied proxy '%s' is not valid", r.options.Proxy)
		} else {
			// keep certificate verification: provider requests carry tokens
			defaultTransport = defaultTransport.Clone()
			defaultTransport.Proxy = http.ProxyURL(proxyurl)
		}
	}

	http.DefaultClient.Transport = defaultTransport
	if r.options.RateLimit > 0 {
		http.DefaultClient.Transport = utils.NewThrottledTransport(time.Second, r.options.RateLimit, defaultTransport)
	}

	var inFile *os.File
	var err error
	var splitter bufio.SplitFunc

	switch {
	case r.options.Data != "":
		inFile, err = os.Open(r.options.Data)
		if err != nil {
			gologger.Fatal().Msgf("%s\n", err)
		}
	case fileutil.HasStdin():
		inFile = os.Stdin
	default:
		return errors.New("notify works with stdin or file using -data flag")
	}

	br := bufio.NewScanner(inFile)

	if r.options.CharLimit > bufio.MaxScanTokenSize {
		// Satisfy the condition of our splitters, which is that charLimit is <= the size of the bufio.Scanner buffer
		buffer := make([]byte, 0, r.options.CharLimit)
		br.Buffer(buffer, r.options.CharLimit)
	}

	if r.options.Bulk {
		splitter, err = bulkSplitter(r.options.CharLimit)
	} else {
		splitter, err = lineLengthSplitter(r.options.CharLimit)
	}

	if err != nil {
		return err
	}

	br.Split(splitter)

	var sendErrs []error
	for br.Scan() {
		msg := br.Text()
		if err := r.sendMessage(msg); err != nil {
			sendErrs = append(sendErrs, err)
		}
	}
	// A provider failure reaches the caller even when another provider
	// delivered the message, so a run that failed for any provider exits
	// non-zero, not only a run that reached no one. The errors are combined
	// once here instead of appended to a growing list on every message, which
	// copies that list each time a message produces more than one failure.
	return multierr.Combine(append(sendErrs, br.Err())...)
}

func (r *Runner) sendMessage(msg string) error {
	if len(msg) > 0 {
		if r.options.Delay > 0 {
			time.Sleep(time.Duration(r.options.Delay) * time.Second)
		}
		gologger.Silent().Msgf("%s\n", msg)
		err := r.providers.Send(msg)
		if err != nil {
			return err
		}
	}
	return nil
}

// Close the runner instance
func (r *Runner) Close() {}
