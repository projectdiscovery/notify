package httpreq

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	jsoniter "github.com/json-iterator/go"
)

type Client struct {
	httpClient *http.Client
}

const defaultTimeout = 10 * time.Second

func NewClient() *Client {
	return &Client{
		httpClient: &http.Client{
			Transport: http.DefaultClient.Transport,
			Timeout:   defaultTimeout,
		},
	}
}

func (c *Client) Get(url string, response interface{}) error {
	res, err := c.httpClient.Get(url)
	if err != nil {
		return fmt.Errorf("error creating request: %v", err)
	}
	defer func() {
		_ = res.Body.Close()
	}()
	if err := statusError(res); err != nil {
		return err
	}
	if err := jsoniter.NewDecoder(res.Body).Decode(response); err != nil {
		return fmt.Errorf("error trying to unmarshal the response: %v", err)
	}
	return nil
}

// maxErrorBody bounds how much of a rejected response's body goes into the
// error, so a large or hostile error page cannot fill the caller's log.
const maxErrorBody = 1 << 10

// statusError turns a non-2xx response into an error that carries the status
// and what the service said, since a body that decodes cleanly says nothing
// about whether the request was accepted.
func statusError(res *http.Response) error {
	if res.StatusCode >= http.StatusOK && res.StatusCode < http.StatusMultipleChoices {
		return nil
	}
	body, _ := io.ReadAll(io.LimitReader(res.Body, maxErrorBody))
	detail := strings.TrimSpace(string(body))
	if detail == "" {
		return fmt.Errorf("unexpected status %s", res.Status)
	}
	return fmt.Errorf("unexpected status %s: %s", res.Status, detail)
}

func (c *Client) Post(url string, requestBody interface{}, headers http.Header, response interface{}) error {
	body, err := json.Marshal(requestBody)
	if err != nil {
		return fmt.Errorf("error creating payload: %v", err)
	}

	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("error creating request: %v", err)
	}

	for key, val := range headers {
		req.Header.Set(key, val[0])
	}

	res, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to send payload: %v", err)
	}
	defer func() { _ = res.Body.Close() }()

	if err = statusError(res); err != nil {
		return err
	}
	if err = jsoniter.NewDecoder(res.Body).Decode(response); err != nil {
		return fmt.Errorf("error trying to unmarshal the response: %v", err)
	}
	return nil
}

func (c *Client) Do(req *http.Request) (*http.Response, error) {
	return c.httpClient.Do(req)
}
