package httpc

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/transform"
)

const UserAgent = "Mozilla/5.0"

// Client 是强制直连的网络客户端，不使用环境代理。
type Client struct {
	HTTP *http.Client
}

func New(timeout time.Duration) *Client {
	if timeout <= 0 {
		timeout = 20 * time.Second
	}
	transport := &http.Transport{
		Proxy:               nil,
		ForceAttemptHTTP2:   true,
		MaxIdleConns:        100,
		MaxIdleConnsPerHost: 20,
		IdleConnTimeout:     60 * time.Second,
	}
	return &Client{HTTP: &http.Client{Timeout: timeout, Transport: transport}}
}

var Default = New(25 * time.Second)

func (c *Client) Get(ctx context.Context, url, referer string, timeout time.Duration) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", UserAgent)
	if referer != "" {
		req.Header.Set("Referer", referer)
	}
	client := c.HTTP
	if timeout > 0 && timeout != client.Timeout {
		copied := *client
		copied.Timeout = timeout
		client = &copied
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return body, nil
}

func (c *Client) GetString(ctx context.Context, url, referer string, timeout time.Duration) (string, error) {
	body, err := c.Get(ctx, url, referer, timeout)
	if err != nil {
		return "", err
	}
	return DecodeText(body), nil
}

func (c *Client) GetJSON(ctx context.Context, url, referer string, timeout time.Duration, dst any) error {
	body, err := c.Get(ctx, url, referer, timeout)
	if err != nil {
		return err
	}
	return DecodeJSON(body, dst)
}

func DecodeText(body []byte) string {
	if utf8.Valid(body) {
		return string(body)
	}
	decoded, err := simplifiedchinese.GB18030.NewDecoder().Bytes(body)
	if err == nil {
		return string(decoded)
	}
	reader := transform.NewReader(strings.NewReader(string(body)), simplifiedchinese.GB18030.NewDecoder())
	data, err := io.ReadAll(reader)
	if err == nil {
		return string(data)
	}
	return string(body)
}

func DecodeJSON(body []byte, dst any) error {
	return json.Unmarshal([]byte(DecodeText(body)), dst)
}

func DecodeGBK(body []byte) string {
	decoded, err := simplifiedchinese.GBK.NewDecoder().Bytes(body)
	if err != nil {
		return DecodeText(body)
	}
	return string(decoded)
}
