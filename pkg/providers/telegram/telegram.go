package telegram

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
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

// chatAndThread splits the configured chat id into the id the Bot API takes and
// the topic it belongs to. A chat id may carry its thread as `chat:thread`
// (the form notify has always accepted), and telegram_thread_id is the same
// thing written separately; the thread is sent as message_thread_id so the
// message lands in the topic instead of the group's main thread.
func (o *Options) chatAndThread() (string, int) {
	chatID := o.TelegramChatID
	threadID := 0
	if base, rest, found := strings.Cut(chatID, ":"); found {
		chatID = base
		if n, err := strconv.Atoi(rest); err == nil {
			threadID = n
		}
	}
	if o.TelegramThreadID != "" {
		if n, err := strconv.Atoi(o.TelegramThreadID); err == nil {
			threadID = n
		}
	}
	return chatID, threadID
}

// send posts one message to the Bot API.
//
// The request is made here rather than through shoutrrr because shoutrrr's
// telegram service reports a message as sent when the request never reached
// Telegram: a transport error (a proxy that is down, a DNS failure, a reset
// connection) is turned into a nil error by the client it uses, so notify logged
// a delivery that did not happen and the caller had nothing to retry. Every
// failure below is returned.
func (o *Options) send(msg string) error {
	chatID, threadID := o.chatAndThread()
	request := messageRequest{
		ChatID:                chatID,
		Text:                  msg,
		DisableWebPagePreview: !o.TelegramPreview,
		MessageThreadID:       threadID,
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
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := httpClient().Do(req)
	if err != nil {
		return err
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
