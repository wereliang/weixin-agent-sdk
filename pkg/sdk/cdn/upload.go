package cdn

import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/wereliang/weixin-agent-sdk/pkg/sdk/api"
)

const (
	uploadMaxRetries = 3
)

// UploadedFileInfo holds information about an uploaded file.
type UploadedFileInfo struct {
	FileKey                     string
	DownloadEncryptedQueryParam string
	AesKey                      string // hex-encoded
	FileSize                    int    // plaintext size
	FileSizeCiphertext          int    // ciphertext size
}

// BuildUploadURL builds a CDN upload URL.
func BuildUploadURL(cdnBaseURL, uploadParam, fileKey string) string {
	return fmt.Sprintf("%s/upload?encrypted_query_param=%s&filekey=%s",
		cdnBaseURL, url.QueryEscape(uploadParam), url.QueryEscape(fileKey))
}

// UploadBufferToCDN uploads an encrypted buffer to the CDN.
func UploadBufferToCDN(ctx context.Context, plaintext []byte, uploadParam, fileKey, cdnBaseURL string, aesKey []byte) (downloadParam string, err error) {
	ciphertext, err := EncryptAesEcb(plaintext, aesKey)
	if err != nil {
		return "", fmt.Errorf("encrypt: %w", err)
	}

	cdnURL := BuildUploadURL(cdnBaseURL, uploadParam, fileKey)

	var lastErr error
	for attempt := 1; attempt <= uploadMaxRetries; attempt++ {
		req, err := http.NewRequestWithContext(ctx, "POST", cdnURL, bytes.NewReader(ciphertext))
		if err != nil {
			return "", err
		}
		req.Header.Set("Content-Type", "application/octet-stream")

		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			lastErr = err
			continue
		}

		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()

		if resp.StatusCode >= 400 && resp.StatusCode < 500 {
			errMsg := resp.Header.Get("x-error-message")
			if errMsg == "" {
				errMsg = string(body)
			}
			return "", fmt.Errorf("CDN client error %d: %s", resp.StatusCode, errMsg)
		}

		if resp.StatusCode != http.StatusOK {
			errMsg := resp.Header.Get("x-error-message")
			if errMsg == "" {
				errMsg = fmt.Sprintf("status %d", resp.StatusCode)
			}
			lastErr = fmt.Errorf("CDN server error: %s", errMsg)
			continue
		}

		downloadParam = resp.Header.Get("x-encrypted-param")
		if downloadParam == "" {
			lastErr = fmt.Errorf("CDN response missing x-encrypted-param header")
			continue
		}

		return downloadParam, nil
	}

	if lastErr != nil {
		return "", lastErr
	}
	return "", fmt.Errorf("CDN upload failed after %d attempts", uploadMaxRetries)
}

// UploadMediaToCDN uploads a local file to the WeChat CDN.
func UploadMediaToCDN(ctx context.Context, filePath, toUserID string, mediaType int, client *api.Client) (*UploadedFileInfo, error) {
	// Read file
	plaintext, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("read file: %w", err)
	}

	rawSize := len(plaintext)
	rawFileMD5 := md5.Sum(plaintext)
	fileSize := AesEcbPaddedSize(rawSize)

	// Generate random filekey and aeskey
	fileKeyBytes := make([]byte, 16)
	rand.Read(fileKeyBytes)
	fileKey := hex.EncodeToString(fileKeyBytes)

	aesKey := make([]byte, 16)
	rand.Read(aesKey)

	// Get upload URL
	uploadResp, err := client.GetUploadURL(ctx, &api.GetUploadURLReq{
		FileKey:     fileKey,
		MediaType:   mediaType,
		ToUserID:    toUserID,
		RawSize:     rawSize,
		RawFileMD5:  hex.EncodeToString(rawFileMD5[:]),
		FileSize:    fileSize,
		NoNeedThumb: true,
		AesKey:      hex.EncodeToString(aesKey),
	})
	if err != nil {
		return nil, fmt.Errorf("get upload URL: %w", err)
	}

	if uploadResp.UploadParam == "" {
		return nil, fmt.Errorf("get upload URL returned no upload_param")
	}

	// Upload to CDN
	downloadParam, err := UploadBufferToCDN(ctx, plaintext, uploadResp.UploadParam, fileKey, client.CDNBaseURL, aesKey)
	if err != nil {
		return nil, fmt.Errorf("upload to CDN: %w", err)
	}

	return &UploadedFileInfo{
		FileKey:                     fileKey,
		DownloadEncryptedQueryParam: downloadParam,
		AesKey:                      hex.EncodeToString(aesKey),
		FileSize:                    rawSize,
		FileSizeCiphertext:          fileSize,
	}, nil
}

// DownloadRemoteToTemp downloads a remote URL to a temp file.
func DownloadRemoteToTemp(ctx context.Context, remoteURL, destDir string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", remoteURL, nil)
	if err != nil {
		return "", err
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("download remote: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("download remote: HTTP %d: %s", resp.StatusCode, string(body))
	}

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("read response: %w", err)
	}

	// Create dest dir if needed
	if err := os.MkdirAll(destDir, 0755); err != nil {
		return "", fmt.Errorf("create dir: %w", err)
	}

	// Generate temp filename
	ext := getExtensionFromContentTypeOrURL(resp.Header.Get("Content-Type"), remoteURL)
	randBytes := make([]byte, 4)
	rand.Read(randBytes)
	fileName := fmt.Sprintf("weixin-remote-%d-%s%s", time.Now().UnixMilli(), hex.EncodeToString(randBytes), ext)
	filePath := filepath.Join(destDir, fileName)

	if err := os.WriteFile(filePath, data, 0644); err != nil {
		return "", fmt.Errorf("write file: %w", err)
	}

	return filePath, nil
}

// getExtensionFromContentTypeOrURL determines file extension from content type or URL.
func getExtensionFromContentTypeOrURL(contentType, urlStr string) string {
	// Try content type first
	switch contentType {
	case "image/jpeg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "image/gif":
		return ".gif"
	case "image/webp":
		return ".webp"
	case "video/mp4":
		return ".mp4"
	case "audio/wav":
		return ".wav"
	case "audio/mpeg":
		return ".mp3"
	}

	// Try URL extension
	ext := filepath.Ext(urlStr)
	if ext != "" && len(ext) <= 5 {
		return ext
	}

	return ".bin"
}
