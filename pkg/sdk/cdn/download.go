package cdn

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

// BuildDownloadURL builds a CDN download URL.
func BuildDownloadURL(cdnBaseURL, encryptedQueryParam string) string {
	return fmt.Sprintf("%s/download?encrypted_query_param=%s",
		cdnBaseURL, url.QueryEscape(encryptedQueryParam))
}

// DownloadRaw downloads raw bytes from the CDN (no decryption).
func DownloadRaw(ctx context.Context, cdnURL string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", cdnURL, nil)
	if err != nil {
		return nil, err
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("CDN download: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("CDN download: HTTP %d: %s", resp.StatusCode, string(body))
	}

	return io.ReadAll(resp.Body)
}

// DownloadAndDecrypt downloads and decrypts a CDN media file.
func DownloadAndDecrypt(ctx context.Context, encryptedQueryParam, aesKeyBase64, cdnBaseURL string) ([]byte, error) {
	key, err := ParseAesKey(aesKeyBase64)
	if err != nil {
		return nil, fmt.Errorf("parse AES key: %w", err)
	}

	url := BuildDownloadURL(cdnBaseURL, encryptedQueryParam)
	encrypted, err := DownloadRaw(ctx, url)
	if err != nil {
		return nil, err
	}

	decrypted, err := DecryptAesEcb(encrypted, key)
	if err != nil {
		return nil, fmt.Errorf("decrypt: %w", err)
	}

	return decrypted, nil
}

// DownloadPlain downloads plain (unencrypted) bytes from the CDN.
func DownloadPlain(ctx context.Context, encryptedQueryParam, cdnBaseURL string) ([]byte, error) {
	url := BuildDownloadURL(cdnBaseURL, encryptedQueryParam)
	return DownloadRaw(ctx, url)
}
