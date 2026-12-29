package telegram

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/pkg/errors"
	"github.com/projectdiscovery/gologger"
	"github.com/projectdiscovery/notify/pkg/utils"
	sliceutil "github.com/projectdiscovery/utils/slice"
	"go.uber.org/multierr"
)

// apiBaseURL is the Bot API root. It is a variable so a test can point the
// provider at its own server; every request path is derived from it.
var apiBaseURL = "https://api.telegram.org"

// httpClient returns the client a send uses. The transport is the runner's, so
// -proxy and -rate-limit apply to telegram the way they apply to the providers
// that build their own request (#632): the runner installs the proxy and
// throttling transport on http.DefaultClient before the first message is sent.
func httpClient() *http.Client {
	return &http.Client{
		Timeout:   10 * time.Second,
		Transport: http.DefaultClient.Transport,
	}
}

type Provider struct {
	Telegram []*Options `yaml:"telegram,omitempty"`
	counter  int
}

type Options struct {
	ID                string `yaml:"id,omitempty"`
	TelegramAPIKey    string `yaml:"telegram_api_key,omitempty"`
	TelegramChatID    string `yaml:"telegram_chat_id,omitempty"`
	TelegramThreadID  string `yaml:"telegram_thread_id,omitempty"`
	TelegramFormat    string `yaml:"telegram_format,omitempty"`
	TelegramParseMode string `yaml:"telegram_parsemode,omitempty"`
	// TelegramPreview enables link previews. Previews stay off unless this is set.
	TelegramPreview bool `yaml:"telegram_preview,omitempty"`
}

func New(options []*Options, ids []string) (*Provider, error) {
	provider := &Provider{}

	for _, o := range options {
		if len(ids) == 0 || sliceutil.Contains(ids, o.ID) {
			provider.Telegram = append(provider.Telegram, o)
		}
	}

	provider.counter = 0

	return provider, nil
}

func (p *Provider) Send(message, CliFormat string) error {
	var TelegramErr error
	p.counter++
	for _, pr := range p.Telegram {
		msg := utils.FormatMessage(message, utils.SelectFormat(CliFormat, pr.TelegramFormat), p.counter)
		if pr.TelegramParseMode == "" {
			pr.TelegramParseMode = "None"
		}
		if err := pr.send(msg); err != nil {
			err = errors.Wrap(err, fmt.Sprintf("failed to send telegram notification for id: %s ", pr.ID))
			TelegramErr = multierr.Append(TelegramErr, err)
			continue
		}
		gologger.Verbose().Msgf("telegram notification sent for id: %s", pr.ID)
	}
	return TelegramErr
}

type messageRequest struct {
	ChatID                string `json:"chat_id"`
	Text                  string `json:"text"`
	ParseMode             string `json:"parse_mode,omitempty"`
	DisableWebPagePreview bool   `json:"disable_web_page_preview,omitempty"`
	MessageThreadID       int    `json:"message_thread_id,omitempty"`
}

type apiResponse struct {
	OK          bool   `json:"ok"`
	ErrorCode   int    `json:"error_code,omitempty"`
	Description string `json:"description,omitempty"`
}

// target is one chat a message is delivered to, and the topic inside it.
type target struct {
	chatID   string
	threadID int
}

// targets splits telegram_chat_id into the chats to deliver to.
//
// A chat id may carry its topic as `chat:thread` (the form notify has always
// accepted), and it may list several chats separated by commas, which shoutrrr's
// channel decoder used to split and send once per chat. A topic that is not a
// number, or nothing at all after the colon, is an error rather than a fallback
// to the group's main thread, because the message would land where the user did
// not ask for it and still report success.
//
// telegram_thread_id is the topic for one chat. The provider used to append it to
// the end of the whole entry, so `-1001,-1002` with a thread became the topic of
// -1002 alone, and a colon anywhere in the entry dropped it altogether. Both
// shapes are kept: a configuration that sets the field has been sending -1001 to
// its main thread, and moving that delivery into a topic would redirect it or
// make the API refuse it.
func (o *Options) targets() ([]target, error) {
	parts := strings.Split(o.TelegramChatID, ",")
	targets := make([]target, 0, len(parts))
	embedded := false
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			return nil, fmt.Errorf("empty chat id in %q", o.TelegramChatID)
		}
		chatID, thread, carries := strings.Cut(part, ":")
		if chatID == "" {
			return nil, fmt.Errorf("invalid chat id %q", part)
		}
		one := target{chatID: chatID}
		if carries {
			if thread == "" {
				return nil, fmt.Errorf("empty telegram thread id in chat %q", part)
			}
			threadID, err := parseThreadID(thread, chatID)
			if err != nil {
				return nil, err
			}
			one.threadID = threadID
			embedded = true
		}
		targets = append(targets, one)
	}
	if embedded || o.TelegramThreadID == "" {
		return targets, nil
	}
	last := &targets[len(targets)-1]
	threadID, err := parseThreadID(o.TelegramThreadID, last.chatID)
	if err != nil {
		return nil, err
	}
	last.threadID = threadID
	return targets, nil
}

// parseThreadID turns a topic into the number the API takes, naming the chat it
// was configured for.
func parseThreadID(thread, chatID string) (int, error) {
	parsed, err := strconv.Atoi(thread)
	if err != nil {
		return 0, fmt.Errorf("invalid telegram thread id %q in chat %q: %w", thread, chatID, err)
	}
	// A topic is a positive number. Zero parses but names no topic, and the
	// request drops it through omitempty, so the message would land on the
	// group's main thread while the send reported success.
	if parsed <= 0 {
		return 0, fmt.Errorf("invalid telegram thread id %q in chat %q: a topic must be a positive number", thread, chatID)
	}
	return parsed, nil
}

// redactedError reports a failure without the bot token it was made with.
//
// http.Client.Do puts the request URL in its error, and the Bot API carries the
// token in that URL. The error is logged by the caller, so the token has to be
// kept out of the message while the cause stays reachable through Unwrap.
type redactedError struct {
	err    error
	secret string
}

func (e *redactedError) Error() string {
	message := e.err.Error()
	if e.secret == "" {
		return message
	}
	// The URL error quotes the endpoint, so a token carrying a control
	// character appears escaped: a trailing newline becomes the two characters
	// \n. Replace those spellings too, or the prefix of the token survives the
	// redaction in the log.
	for _, form := range []string{e.secret, url.PathEscape(e.secret), url.QueryEscape(e.secret), escapedBody(e.secret)} {
		if form != "" {
			message = strings.ReplaceAll(message, form, "[redacted]")
		}
	}
	return message
}

// escapedBody returns secret as strconv.Quote would render it inside a quoted
// string, which is how net/url reports a control character in a URL.
func escapedBody(secret string) string {
	quoted := strconv.Quote(secret)
	return quoted[1 : len(quoted)-1]
}

func (e *redactedError) Unwrap() error { return e.err }

func redact(err error, secret string) error {
	if err == nil {
		return nil
	}
	return &redactedError{err: err, secret: secret}
}

func (o *Options) send(msg string) error {
	targets, err := o.targets()
	if err != nil {
		return err
	}
	var errs error
	for _, t := range targets {
		if err := o.post(msg, t); err != nil {
			errs = multierr.Append(errs, err)
		}
	}
	return errs
}

// post sends one message to one chat.
//
// The request is made here rather than through shoutrrr because shoutrrr's
// telegram service reports a message as sent when the request never reached
// Telegram: a transport error (a proxy that is down, a DNS failure, a reset
// connection) is turned into a nil error by the client it uses, so notify logged
// a delivery that did not happen and the caller had nothing to retry. Every
// failure below is returned.
func (o *Options) post(msg string, t target) error {
	request := messageRequest{
		ChatID:                t.chatID,
		Text:                  msg,
		DisableWebPagePreview: !o.TelegramPreview,
		MessageThreadID:       t.threadID,
	}
	if mode := o.TelegramParseMode; mode != "" && !strings.EqualFold(mode, "None") {
		request.ParseMode = mode
	}
	body, err := json.Marshal(request)
	if err != nil {
		return err
	}
	endpoint := fmt.Sprintf("%s/bot%s/sendMessage", strings.TrimSuffix(apiBaseURL, "/"), o.TelegramAPIKey)
	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return redact(err, o.TelegramAPIKey)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := httpClient().Do(req)
	if err != nil {
		return redact(err, o.TelegramAPIKey)
	}
	defer func() { _ = resp.Body.Close() }()

	var api apiResponse
	_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(&api)
	if resp.StatusCode != http.StatusOK || !api.OK {
		description := api.Description
		if description == "" {
			description = resp.Status
		}
		return fmt.Errorf("telegram responded with %s: %s", resp.Status, description)
	}
	return nil
}
