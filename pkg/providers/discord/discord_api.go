package discord

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/projectdiscovery/notify/pkg/utils/httpreq"
)

func (options *Options) SendThreaded(message string) error {

	payload := APIRequest{
		Content:   message,
		Username:  options.DiscordWebHookUsername,
		AvatarURL: options.DiscordWebHookAvatarURL,
	}

	encoded, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	body := bytes.NewReader(encoded)

	parsedURL, err := url.Parse(options.DiscordWebHookURL)
	if err != nil {
		return err
	}
	q := parsedURL.Query()
	q.Set("thread_id", options.DiscordThreadID)
	parsedURL.RawQuery = q.Encode()
	webHookURL := parsedURL.String()

	req, err := http.NewRequest(http.MethodPost, webHookURL, body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := httpreq.NewClient().Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	// Discord answers a successful webhook execution with 204 No Content;
	// anything else (bad token, deleted webhook, rate limit) means the
	// notification was not delivered.
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		responseBody, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return fmt.Errorf("discord webhook responded with %s: %s", resp.Status, string(bytes.TrimSpace(responseBody)))
	}

	return nil
}
