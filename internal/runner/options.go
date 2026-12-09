package runner

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"

	"github.com/projectdiscovery/gologger"
	"github.com/projectdiscovery/gologger/formatter"
	"github.com/projectdiscovery/gologger/levels"
	"github.com/projectdiscovery/notify/pkg/types"
	fileutil "github.com/projectdiscovery/utils/file"
	updateutils "github.com/projectdiscovery/utils/update"
)

// ParseOptions parses the command line flags provided by a user
func ParseOptions(options *types.Options) {
	// Check if stdin pipe was given
	options.Stdin = fileutil.HasStdin()

	// Read the inputs and configure the logging
	configureOutput(options)

	// Show the user the banner
	showBanner()

	if options.Version {
		gologger.Info().Msgf("Current Version: %s\n", version)
		os.Exit(0)
	}

	if !options.DisableUpdateCheck {
		latestVersion, err := updateutils.GetToolVersionCallback("notify", version)()
		if err != nil {
			if options.Verbose {
				gologger.Error().Msgf("notify version check failed: %v", err.Error())
			}
		} else {
			gologger.Info().Msgf("Current notify version %v %v", version, updateutils.GetVersionDescription(version, latestVersion))
		}
	}

	// Validate the options passed by the user and if any
	// invalid options have been used, exit.
	if err := validateOptions(options); err != nil {
		gologger.Fatal().Msgf("Program exiting: %s\n", err)
	}
}

// configureOutput configures the output on the screen
func configureOutput(options *types.Options) {
	if options.Verbose {
		gologger.DefaultLogger.SetMaxLevel(levels.LevelVerbose)
	}
	if options.NoColor {
		gologger.DefaultLogger.SetFormatter(formatter.NewCLI(true))
	}
	if options.Silent {
		gologger.DefaultLogger.SetMaxLevel(levels.LevelSilent)
	}
}

// validateOptions validates the configuration options passed
func validateOptions(options *types.Options) error {
	// Both verbose and silent flags were used
	if options.Verbose && options.Silent {
		return errors.New("both verbose and silent mode specified")
	}

	// negative values silently disable the throttle and the delay, because
	// the runner only applies them when they are > 0
	if options.RateLimit < 0 {
		return errors.New("rate-limit cannot be negative")
	}
	if options.Delay < 0 {
		return errors.New("delay cannot be negative")
	}

	// an invalid proxy is otherwise only noticed inside the runner as a
	// warning that silent mode hides, and a nil proxy URL sends traffic
	// direct when the user asked for a proxy
	if options.Proxy != "" {
		// do not echo options.Proxy in the error: it can carry credentials
		proxyURL, err := url.Parse(options.Proxy)
		if err != nil || proxyURL.Hostname() == "" {
			return fmt.Errorf("invalid proxy, use scheme://host:port (http, https, socks5 or socks5h)")
		}
		switch proxyURL.Scheme {
		case "http", "https", "socks5", "socks5h":
		default:
			return fmt.Errorf("unsupported proxy scheme %q, use http, https, socks5 or socks5h", proxyURL.Scheme)
		}
		// url.Parse accepts out-of-range ports; the dialer rejects them, so
		// an invalid proxy would still only fail mid-run
		if port := proxyURL.Port(); port != "" {
			if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
				return fmt.Errorf("invalid proxy port %q", port)
			}
		}
	}

	return nil
}
