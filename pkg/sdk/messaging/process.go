package messaging

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/wereliang/weixin-agent-sdk/pkg/sdk/api"
	"github.com/wereliang/weixin-agent-sdk/pkg/sdk/cdn"
	"github.com/wereliang/weixin-agent-sdk/pkg/sdk/types"
)

const mediaTempDir = "/tmp/weixin-agent/media"

// ProcessMessageDeps holds dependencies for message processing.
type ProcessMessageDeps struct {
	AccountID    string
	Agent        types.Agent
	Client       *api.Client
	TypingTicket string
	Log          func(string)
	ErrLog       func(string)
}

// ProcessOneMessage processes a single inbound message.
func ProcessOneMessage(ctx context.Context, msg *api.WeixinMessage, deps ProcessMessageDeps) error {
	receivedAt := time.Now()
	textBody := extractTextBody(msg.ItemList)

	fromUserID := msg.FromUserID
	contextToken := msg.ContextToken

	// Store context token
	if contextToken != "" {
		SetContextToken(deps.AccountID, fromUserID, contextToken)
	}

	// Handle slash commands
	if strings.HasPrefix(textBody, "/") {
		sctx := SlashCommandContext{
			To:           fromUserID,
			ContextToken: contextToken,
			Client:       deps.Client,
			AccountID:    deps.AccountID,
			OnClear: func() {
				deps.Agent.ClearSession(fromUserID)
			},
		}
		result, err := HandleSlashCommand(ctx, textBody, sctx, receivedAt, msg.CreateTimeMs)
		if err != nil {
			deps.ErrLog(fmt.Sprintf("slash command error: %v", err))
		}
		if result != nil && result.Handled {
			return nil
		}
	}

	// Download media
	var media *types.MediaInfo
	if mediaItem := FindMediaItem(msg.ItemList); mediaItem != nil {
		downloaded, err := downloadMediaFromItem(ctx, mediaItem, deps.Client.CDNBaseURL)
		if err != nil {
			deps.ErrLog(fmt.Sprintf("media download failed: %v", err))
		} else if downloaded != nil {
			media = downloaded
		}
	}

	// Build ChatRequest
	request := types.ChatRequest{
		ConversationID: fromUserID,
		Text:           BodyFromItemList(msg.ItemList),
		Media:          media,
	}

	// Send typing indicator (start)
	if deps.TypingTicket != "" {
		go func() {
			_ = deps.Client.SendTyping(ctx, fromUserID, deps.TypingTicket, api.TypingStatusTyping)
		}()
	}

	// Call agent
	response, err := deps.Agent.Chat(ctx, request)
	if err != nil {
		sendErrorNotice(ctx, deps.Client, fromUserID, contextToken, err)
		return err
	}

	// Send typing indicator (cancel)
	if deps.TypingTicket != "" {
		go func() {
			_ = deps.Client.SendTyping(ctx, fromUserID, deps.TypingTicket, api.TypingStatusCancel)
		}()
	}

	// Send response
	if response.Media != nil {
		if err := sendMediaResponse(ctx, deps.Client, fromUserID, contextToken, response); err != nil {
			deps.ErrLog(fmt.Sprintf("send media response failed: %v", err))
			return err
		}
	} else if response.Text != "" {
		text := MarkdownToPlainText(response.Text)
		if err := SendTextMessage(ctx, deps.Client, fromUserID, text, contextToken); err != nil {
			deps.ErrLog(fmt.Sprintf("send text response failed: %v", err))
			return err
		}
	}

	return nil
}

func extractTextBody(itemList []*api.MessageItem) string {
	if len(itemList) == 0 {
		return ""
	}
	for _, item := range itemList {
		if item.Type == api.MessageItemTypeText && item.TextItem != nil && item.TextItem.Text != "" {
			return item.TextItem.Text
		}
	}
	return ""
}

func downloadMediaFromItem(ctx context.Context, item *api.MessageItem, cdnBaseURL string) (*types.MediaInfo, error) {
	if item == nil {
		return nil, nil
	}

	var encrypted string
	var aesKeyBase64 string
	var mediaType types.MediaType
	var mimeType string
	var fileName string

	switch item.Type {
	case api.MessageItemTypeImage:
		if item.ImageItem == nil || item.ImageItem.Media == nil {
			return nil, nil
		}
		encrypted = item.ImageItem.Media.EncryptQueryParam
		if item.ImageItem.AesKey != "" {
			// Convert hex to base64
			keyBytes, _ := hex.DecodeString(item.ImageItem.AesKey)
			aesKeyBase64 = base64.StdEncoding.EncodeToString(keyBytes)
		} else {
			aesKeyBase64 = item.ImageItem.Media.AesKey
		}
		mediaType = types.MediaTypeImage
		mimeType = "image/*"

	case api.MessageItemTypeVideo:
		if item.VideoItem == nil || item.VideoItem.Media == nil {
			return nil, nil
		}
		encrypted = item.VideoItem.Media.EncryptQueryParam
		aesKeyBase64 = item.VideoItem.Media.AesKey
		mediaType = types.MediaTypeVideo
		mimeType = "video/mp4"

	case api.MessageItemTypeFile:
		if item.FileItem == nil || item.FileItem.Media == nil {
			return nil, nil
		}
		encrypted = item.FileItem.Media.EncryptQueryParam
		aesKeyBase64 = item.FileItem.Media.AesKey
		mediaType = types.MediaTypeFile
		fileName = item.FileItem.FileName
		mimeType = getMimeFromFilename(fileName)

	case api.MessageItemTypeVoice:
		if item.VoiceItem == nil || item.VoiceItem.Media == nil {
			return nil, nil
		}
		encrypted = item.VoiceItem.Media.EncryptQueryParam
		aesKeyBase64 = item.VoiceItem.Media.AesKey
		mediaType = types.MediaTypeAudio
		mimeType = "audio/silk" // SILK format (could transcode to WAV in the future)

	default:
		return nil, nil
	}

	if encrypted == "" {
		return nil, nil
	}

	// Download and decrypt
	var data []byte
	var err error
	if aesKeyBase64 != "" {
		data, err = cdn.DownloadAndDecrypt(ctx, encrypted, aesKeyBase64, cdnBaseURL)
	} else {
		data, err = cdn.DownloadPlain(ctx, encrypted, cdnBaseURL)
	}
	if err != nil {
		return nil, err
	}

	// Save to temp file
	filePath, err := saveMediaBuffer(data, mimeType, fileName)
	if err != nil {
		return nil, err
	}

	return &types.MediaInfo{
		Type:     mediaType,
		FilePath: filePath,
		MimeType: mimeType,
		FileName: fileName,
	}, nil
}

func saveMediaBuffer(data []byte, mimeType, originalFilename string) (string, error) {
	dir := filepath.Join(mediaTempDir, "inbound")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}

	ext := ".bin"
	if originalFilename != "" {
		ext = filepath.Ext(originalFilename)
		if ext == "" {
			ext = ".bin"
		}
	} else {
		ext = getExtFromMime(mimeType)
	}

	randBytes := make([]byte, 4)
	rand.Read(randBytes)
	name := fmt.Sprintf("%d-%s%s", time.Now().UnixMilli(), hex.EncodeToString(randBytes), ext)
	filePath := filepath.Join(dir, name)

	if err := os.WriteFile(filePath, data, 0644); err != nil {
		return "", err
	}

	return filePath, nil
}

func getExtFromMime(mimeType string) string {
	switch mimeType {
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
	case "audio/silk":
		return ".silk"
	default:
		return ".bin"
	}
}

func getMimeFromFilename(filename string) string {
	ext := strings.ToLower(filepath.Ext(filename))
	switch ext {
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".png":
		return "image/png"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	case ".mp4":
		return "video/mp4"
	case ".wav":
		return "audio/wav"
	case ".mp3":
		return "audio/mpeg"
	case ".pdf":
		return "application/pdf"
	default:
		return "application/octet-stream"
	}
}

func sendMediaResponse(ctx context.Context, client *api.Client, to, contextToken string, response types.ChatResponse) error {
	mediaURL := response.Media.FilePath

	// Download remote URL if needed
	var filePath string
	if strings.HasPrefix(mediaURL, "http://") || strings.HasPrefix(mediaURL, "https://") {
		var err error
		filePath, err = cdn.DownloadRemoteToTemp(ctx, mediaURL, filepath.Join(mediaTempDir, "outbound"))
		if err != nil {
			return fmt.Errorf("download remote media: %w", err)
		}
	} else {
		filePath = mediaURL
		if !filepath.IsAbs(filePath) {
			var err error
			filePath, err = filepath.Abs(filePath)
			if err != nil {
				return err
			}
		}
	}

	// Determine media type and upload
	mediaType := response.Media.Type
	var apiMediaType int
	switch mediaType {
	case types.MediaTypeImage:
		apiMediaType = api.UploadMediaTypeImage
	case types.MediaTypeVideo:
		apiMediaType = api.UploadMediaTypeVideo
	default:
		apiMediaType = api.UploadMediaTypeFile
	}

	uploaded, err := cdn.UploadMediaToCDN(ctx, filePath, to, apiMediaType, client)
	if err != nil {
		return fmt.Errorf("upload media: %w", err)
	}

	text := ""
	if response.Text != "" {
		text = MarkdownToPlainText(response.Text)
	}

	switch mediaType {
	case types.MediaTypeImage:
		return SendImageMessage(ctx, client, to, text, contextToken, uploaded)
	case types.MediaTypeVideo:
		return SendVideoMessage(ctx, client, to, text, contextToken, uploaded)
	default:
		fileName := response.Media.FileName
		if fileName == "" {
			fileName = filepath.Base(filePath)
		}
		return SendFileMessage(ctx, client, to, text, fileName, contextToken, uploaded)
	}
}

func sendErrorNotice(ctx context.Context, client *api.Client, to, contextToken string, err error) {
	msg := fmt.Sprintf("⚠️ 处理消息失败：%v", err)
	_ = SendTextMessage(ctx, client, to, msg, contextToken)
}
