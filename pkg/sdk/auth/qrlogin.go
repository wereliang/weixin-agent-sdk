package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/wereliang/weixin-agent-sdk/pkg/sdk/api"
)

const (
	// DefaultBotType is the default bot type for QR login.
	DefaultBotType = "3"
	// QRLongPollTimeout is the timeout for QR status long-poll.
	QRLongPollTimeout = 35 * time.Second
	// LoginTimeout is the total timeout for the login process.
	LoginTimeout = 480 * time.Second
	// MaxQRRefreshCount is the maximum number of QR code refreshes.
	MaxQRRefreshCount = 3
)

// QRCodeResponse is the response from get_bot_qrcode API.
type QRCodeResponse struct {
	QRCode           string `json:"qrcode"`
	QRCodeImgContent string `json:"qrcode_img_content"`
}

// StatusResponse is the response from get_qrcode_status API.
type StatusResponse struct {
	Status      string `json:"status"` // wait, scaned, confirmed, expired
	BotToken    string `json:"bot_token,omitempty"`
	ILinkBotID  string `json:"ilink_bot_id,omitempty"`
	BaseURL     string `json:"baseurl,omitempty"`
	ILinkUserID string `json:"ilink_user_id,omitempty"`
}

// LoginResult holds the result of a successful login.
type LoginResult struct {
	BotToken  string
	AccountID string
	BaseURL   string
	UserID    string
}

// fetchQRCode fetches a new QR code from the API.
func fetchQRCode(ctx context.Context, apiBaseURL, botType, routeTag string) (*QRCodeResponse, error) {
	base := strings.TrimSuffix(apiBaseURL, "/")
	endpoint := fmt.Sprintf("%s/ilink/bot/get_bot_qrcode?bot_type=%s", base, url.QueryEscape(botType))

	req, err := http.NewRequestWithContext(ctx, "GET", endpoint, nil)
	if err != nil {
		return nil, err
	}
	if routeTag != "" {
		req.Header.Set("SKRouteTag", routeTag)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch QR code: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("fetch QR code: HTTP %d: %s", resp.StatusCode, string(body))
	}

	var qr QRCodeResponse
	if err := json.NewDecoder(resp.Body).Decode(&qr); err != nil {
		return nil, fmt.Errorf("decode QR response: %w", err)
	}

	return &qr, nil
}

// pollQRStatus polls the QR code status.
func pollQRStatus(ctx context.Context, apiBaseURL, qrcode, routeTag string) (*StatusResponse, error) {
	base := strings.TrimSuffix(apiBaseURL, "/")
	endpoint := fmt.Sprintf("%s/ilink/bot/get_qrcode_status?qrcode=%s", base, url.QueryEscape(qrcode))

	ctx, cancel := context.WithTimeout(ctx, QRLongPollTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, "GET", endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("iLink-App-ClientVersion", "1")
	if routeTag != "" {
		req.Header.Set("SKRouteTag", routeTag)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return &StatusResponse{Status: "wait"}, nil
		}
		return nil, fmt.Errorf("poll QR status: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("poll QR status: HTTP %d: %s", resp.StatusCode, string(body))
	}

	var status StatusResponse
	if err := json.NewDecoder(resp.Body).Decode(&status); err != nil {
		return nil, fmt.Errorf("decode status response: %w", err)
	}

	return &status, nil
}

// LoginOptions holds options for QR login.
type LoginOptions struct {
	BaseURL  string
	BotType  string
	RouteTag string
	// OnQRCode is called when a new QR code is available.
	OnQRCode func(qrcodeURL string)
	// OnScanned is called when the QR code is scanned.
	OnScanned func()
	// OnExpired is called when the QR code expires.
	OnExpired func(refreshCount, maxRefresh int)
}

// Login performs QR code login.
// Returns the LoginResult on success.
func Login(ctx context.Context, opts LoginOptions) (*LoginResult, error) {
	baseURL := opts.BaseURL
	if baseURL == "" {
		baseURL = api.DefaultBaseURL
	}
	botType := opts.BotType
	if botType == "" {
		botType = DefaultBotType
	}

	ctx, cancel := context.WithTimeout(ctx, LoginTimeout)
	defer cancel()

	// Fetch initial QR code
	qr, err := fetchQRCode(ctx, baseURL, botType, opts.RouteTag)
	if err != nil {
		return nil, err
	}

	if opts.OnQRCode != nil {
		opts.OnQRCode(qr.QRCodeImgContent)
	}

	qrRefreshCount := 1
	scannedNotified := false

	for {
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("login timeout")
		default:
		}

		status, err := pollQRStatus(ctx, baseURL, qr.QRCode, opts.RouteTag)
		if err != nil {
			return nil, err
		}

		switch status.Status {
		case "wait":
			// Continue polling
			continue

		case "scaned":
			if !scannedNotified && opts.OnScanned != nil {
				opts.OnScanned()
				scannedNotified = true
			}
			continue

		case "expired":
			qrRefreshCount++
			if qrRefreshCount > MaxQRRefreshCount {
				return nil, fmt.Errorf("QR code expired %d times", MaxQRRefreshCount)
			}
			if opts.OnExpired != nil {
				opts.OnExpired(qrRefreshCount, MaxQRRefreshCount)
			}

			// Refresh QR code
			qr, err = fetchQRCode(ctx, baseURL, botType, opts.RouteTag)
			if err != nil {
				return nil, fmt.Errorf("refresh QR code: %w", err)
			}
			if opts.OnQRCode != nil {
				opts.OnQRCode(qr.QRCodeImgContent)
			}
			scannedNotified = false
			continue

		case "confirmed":
			if status.ILinkBotID == "" {
				return nil, fmt.Errorf("login confirmed but ilink_bot_id missing")
			}
			return &LoginResult{
				BotToken:  status.BotToken,
				AccountID: status.ILinkBotID,
				BaseURL:   status.BaseURL,
				UserID:    status.ILinkUserID,
			}, nil
		}

		// Small delay between polls
		time.Sleep(time.Second)
	}
}
