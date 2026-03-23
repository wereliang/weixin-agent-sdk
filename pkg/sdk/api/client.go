package api

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	// DefaultBaseURL is the default API base URL.
	DefaultBaseURL = "https://ilinkai.weixin.qq.com"
	// CDNBaseURL is the CDN base URL.
	CDNBaseURL = "https://novac2c.cdn.weixin.qq.com/c2c"

	// DefaultLongPollTimeout is the default timeout for long-poll requests.
	DefaultLongPollTimeout = 35 * time.Second
	// DefaultAPITimeout is the default timeout for regular API requests.
	DefaultAPITimeout = 15 * time.Second
	// DefaultConfigTimeout is the default timeout for config requests.
	DefaultConfigTimeout = 10 * time.Second
)

// Version is the SDK version.
const Version = "0.1.0"

// Client is the WeChat API client.
type Client struct {
	BaseURL    string
	CDNBaseURL string
	Token      string
	RouteTag   string
	HTTPClient *http.Client
}

// NewClient creates a new API client.
func NewClient(baseURL, token string) *Client {
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	return &Client{
		BaseURL:    strings.TrimSuffix(baseURL, "/"),
		CDNBaseURL: CDNBaseURL,
		Token:      token,
		HTTPClient: &http.Client{},
	}
}

// buildBaseInfo creates the base_info payload for API requests.
func buildBaseInfo() *BaseInfo {
	return &BaseInfo{
		ChannelVersion: Version,
	}
}

// randomWechatUin generates a random X-WECHAT-UIN header value.
func randomWechatUin() string {
	buf := make([]byte, 4)
	rand.Read(buf)
	uint32Val := binary.BigEndian.Uint32(buf)
	return base64.StdEncoding.EncodeToString([]byte(fmt.Sprintf("%d", uint32Val)))
}

// buildHeaders creates the headers for API requests.
func (c *Client) buildHeaders(bodyLen int) http.Header {
	headers := http.Header{}
	headers.Set("Content-Type", "application/json")
	headers.Set("AuthorizationType", "ilink_bot_token")
	headers.Set("Content-Length", fmt.Sprintf("%d", bodyLen))
	headers.Set("X-WECHAT-UIN", randomWechatUin())

	if c.Token != "" {
		headers.Set("Authorization", "Bearer "+strings.TrimSpace(c.Token))
	}
	if c.RouteTag != "" {
		headers.Set("SKRouteTag", c.RouteTag)
	}

	return headers
}

// doRequest performs an HTTP POST request to the API.
func (c *Client) doRequest(ctx context.Context, endpoint string, body []byte, timeout time.Duration) ([]byte, error) {
	url := c.BaseURL + "/" + endpoint

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	for key, values := range c.buildHeaders(len(body)) {
		for _, v := range values {
			req.Header.Add(key, v)
		}
	}

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(respBody))
	}

	return respBody, nil
}

// doGet performs an HTTP GET request.
func (c *Client) doGet(ctx context.Context, url string, timeout time.Duration) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	if c.RouteTag != "" {
		req.Header.Set("SKRouteTag", c.RouteTag)
	}

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(respBody))
	}

	return respBody, nil
}

// GetUpdates performs a long-poll getUpdates request.
func (c *Client) GetUpdates(ctx context.Context, getUpdatesBuf string, timeout time.Duration) (*GetUpdatesResp, error) {
	if timeout == 0 {
		timeout = DefaultLongPollTimeout
	}

	reqBody := &GetUpdatesReq{
		GetUpdatesBuf: getUpdatesBuf,
		BaseInfo:      buildBaseInfo(),
	}

	body, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	respBody, err := c.doRequest(ctx, "ilink/bot/getupdates", body, timeout)
	if err != nil {
		// Long-poll timeout is normal; return empty response
		if ctx.Err() == context.DeadlineExceeded {
			return &GetUpdatesResp{
				Ret:           0,
				Msgs:          nil,
				GetUpdatesBuf: getUpdatesBuf,
			}, nil
		}
		return nil, err
	}

	var resp GetUpdatesResp
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return nil, fmt.Errorf("unmarshal response: %w", err)
	}

	return &resp, nil
}

// SendMessage sends a message.
func (c *Client) SendMessage(ctx context.Context, req *SendMessageReq) error {
	req.BaseInfo = buildBaseInfo()

	body, err := json.Marshal(req)
	if err != nil {
		return fmt.Errorf("marshal request: %w", err)
	}

	_, err = c.doRequest(ctx, "ilink/bot/sendmessage", body, DefaultAPITimeout)
	return err
}

// GetConfig fetches bot config including typing_ticket.
func (c *Client) GetConfig(ctx context.Context, ilinkUserID, contextToken string) (*GetConfigResp, error) {
	reqBody := &GetConfigReq{
		ILinkUserID:  ilinkUserID,
		ContextToken: contextToken,
		BaseInfo:     buildBaseInfo(),
	}

	body, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	respBody, err := c.doRequest(ctx, "ilink/bot/getconfig", body, DefaultConfigTimeout)
	if err != nil {
		return nil, err
	}

	var resp GetConfigResp
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return nil, fmt.Errorf("unmarshal response: %w", err)
	}

	return &resp, nil
}

// SendTyping sends a typing indicator.
func (c *Client) SendTyping(ctx context.Context, ilinkUserID, typingTicket string, status int) error {
	reqBody := &SendTypingReq{
		ILinkUserID:  ilinkUserID,
		TypingTicket: typingTicket,
		Status:       status,
		BaseInfo:     buildBaseInfo(),
	}

	body, err := json.Marshal(reqBody)
	if err != nil {
		return fmt.Errorf("marshal request: %w", err)
	}

	_, err = c.doRequest(ctx, "ilink/bot/sendtyping", body, DefaultConfigTimeout)
	return err
}

// GetUploadURL gets a pre-signed CDN upload URL.
func (c *Client) GetUploadURL(ctx context.Context, req *GetUploadURLReq) (*GetUploadURLResp, error) {
	req.BaseInfo = buildBaseInfo()

	body, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	respBody, err := c.doRequest(ctx, "ilink/bot/getuploadurl", body, DefaultAPITimeout)
	if err != nil {
		return nil, err
	}

	var resp GetUploadURLResp
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return nil, fmt.Errorf("unmarshal response: %w", err)
	}

	return &resp, nil
}
