package messaging

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/wereliang/weixin-agent-sdk/pkg/sdk/api"
	"github.com/wereliang/weixin-agent-sdk/pkg/sdk/cdn"
)

// GenerateClientID generates a unique client ID.
func GenerateClientID() string {
	randBytes := make([]byte, 4)
	rand.Read(randBytes)
	return fmt.Sprintf("openclaw-weixin:%d-%s", time.Now().UnixMilli(), hex.EncodeToString(randBytes))
}

// MarkdownToPlainText converts markdown to plain text for WeChat delivery.
func MarkdownToPlainText(text string) string {
	result := text

	// Code blocks: strip fences, keep code content
	codeBlockRe := regexp.MustCompile("```[^\n]*\n?([\\s\\S]*?)```")
	result = codeBlockRe.ReplaceAllStringFunc(result, func(match string) string {
		// Extract code content
		re := regexp.MustCompile("```[^\n]*\n?([\\s\\S]*?)```")
		groups := re.FindStringSubmatch(match)
		if len(groups) > 1 {
			return strings.TrimSpace(groups[1])
		}
		return ""
	})

	// Images: remove entirely
	imgRe := regexp.MustCompile(`!\[[^\]]*\]\([^)]*\)`)
	result = imgRe.ReplaceAllString(result, "")

	// Links: keep display text only
	linkRe := regexp.MustCompile(`\[([^\]]+)\]\([^)]*\)`)
	result = linkRe.ReplaceAllString(result, "$1")

	// Tables: remove separator rows
	tableSepRe := regexp.MustCompile(`^\|[\s:|-]+\|$`)
	lines := strings.Split(result, "\n")
	var filteredLines []string
	for _, line := range lines {
		if !tableSepRe.MatchString(line) {
			filteredLines = append(filteredLines, line)
		}
	}
	result = strings.Join(filteredLines, "\n")

	// Table rows: strip pipes and convert to spaces
	tableRowRe := regexp.MustCompile(`^\|(.+)\|$`)
	lines = strings.Split(result, "\n")
	for i, line := range lines {
		if tableRowRe.MatchString(line) {
			matches := tableRowRe.FindStringSubmatch(line)
			if len(matches) > 1 {
				cells := strings.Split(matches[1], "|")
				for j := range cells {
					cells[j] = strings.TrimSpace(cells[j])
				}
				lines[i] = strings.Join(cells, "  ")
			}
		}
	}
	result = strings.Join(lines, "\n")

	// Strip inline markdown formatting
	result = regexp.MustCompile(`\*\*(.+?)\*\*`).ReplaceAllString(result, "$1")
	result = regexp.MustCompile(`\*(.+?)\*`).ReplaceAllString(result, "$1")
	result = regexp.MustCompile(`__(.+?)__`).ReplaceAllString(result, "$1")
	result = regexp.MustCompile(`_(.+?)_`).ReplaceAllString(result, "$1")
	result = regexp.MustCompile(`~~(.+?)~~`).ReplaceAllString(result, "$1")
	result = regexp.MustCompile("`(.+?)`").ReplaceAllString(result, "$1")

	return result
}

// SendTextMessage sends a plain text message.
func SendTextMessage(ctx context.Context, client *api.Client, to, text, contextToken string) error {
	if contextToken == "" {
		return fmt.Errorf("contextToken is required")
	}

	clientID := GenerateClientID()
	var itemList []*api.MessageItem
	if text != "" {
		itemList = []*api.MessageItem{
			{
				Type:     api.MessageItemTypeText,
				TextItem: &api.TextItem{Text: text},
			},
		}
	}

	req := &api.SendMessageReq{
		Msg: &api.WeixinMessage{
			FromUserID:   "",
			ToUserID:     to,
			ClientID:     clientID,
			MessageType:  api.MessageTypeBot,
			MessageState: api.MessageStateFinish,
			ItemList:     itemList,
			ContextToken: contextToken,
		},
	}

	return client.SendMessage(ctx, req)
}

// SendImageMessage sends an image message.
func SendImageMessage(ctx context.Context, client *api.Client, to, text, contextToken string, uploaded *cdn.UploadedFileInfo) error {
	if contextToken == "" {
		return fmt.Errorf("contextToken is required")
	}

	// Convert hex aeskey to base64
	aesKeyBytes, _ := hex.DecodeString(uploaded.AesKey)
	aesKeyBase64 := base64.StdEncoding.EncodeToString(aesKeyBytes)

	items := []*api.MessageItem{}
	if text != "" {
		items = append(items, &api.MessageItem{
			Type:     api.MessageItemTypeText,
			TextItem: &api.TextItem{Text: text},
		})
	}
	items = append(items, &api.MessageItem{
		Type: api.MessageItemTypeImage,
		ImageItem: &api.ImageItem{
			Media: &api.CDNMedia{
				EncryptQueryParam: uploaded.DownloadEncryptedQueryParam,
				AesKey:            aesKeyBase64,
				EncryptType:       1,
			},
			MidSize: uploaded.FileSizeCiphertext,
		},
	})

	// Send each item separately
	for _, item := range items {
		clientID := GenerateClientID()
		req := &api.SendMessageReq{
			Msg: &api.WeixinMessage{
				FromUserID:   "",
				ToUserID:     to,
				ClientID:     clientID,
				MessageType:  api.MessageTypeBot,
				MessageState: api.MessageStateFinish,
				ItemList:     []*api.MessageItem{item},
				ContextToken: contextToken,
			},
		}
		if err := client.SendMessage(ctx, req); err != nil {
			return err
		}
	}

	return nil
}

// SendVideoMessage sends a video message.
func SendVideoMessage(ctx context.Context, client *api.Client, to, text, contextToken string, uploaded *cdn.UploadedFileInfo) error {
	if contextToken == "" {
		return fmt.Errorf("contextToken is required")
	}

	aesKeyBytes, _ := hex.DecodeString(uploaded.AesKey)
	aesKeyBase64 := base64.StdEncoding.EncodeToString(aesKeyBytes)

	items := []*api.MessageItem{}
	if text != "" {
		items = append(items, &api.MessageItem{
			Type:     api.MessageItemTypeText,
			TextItem: &api.TextItem{Text: text},
		})
	}
	items = append(items, &api.MessageItem{
		Type: api.MessageItemTypeVideo,
		VideoItem: &api.VideoItem{
			Media: &api.CDNMedia{
				EncryptQueryParam: uploaded.DownloadEncryptedQueryParam,
				AesKey:            aesKeyBase64,
				EncryptType:       1,
			},
			VideoSize: uploaded.FileSizeCiphertext,
		},
	})

	for _, item := range items {
		clientID := GenerateClientID()
		req := &api.SendMessageReq{
			Msg: &api.WeixinMessage{
				FromUserID:   "",
				ToUserID:     to,
				ClientID:     clientID,
				MessageType:  api.MessageTypeBot,
				MessageState: api.MessageStateFinish,
				ItemList:     []*api.MessageItem{item},
				ContextToken: contextToken,
			},
		}
		if err := client.SendMessage(ctx, req); err != nil {
			return err
		}
	}

	return nil
}

// SendFileMessage sends a file attachment.
func SendFileMessage(ctx context.Context, client *api.Client, to, text, fileName, contextToken string, uploaded *cdn.UploadedFileInfo) error {
	if contextToken == "" {
		return fmt.Errorf("contextToken is required")
	}

	aesKeyBytes, _ := hex.DecodeString(uploaded.AesKey)
	aesKeyBase64 := base64.StdEncoding.EncodeToString(aesKeyBytes)

	items := []*api.MessageItem{}
	if text != "" {
		items = append(items, &api.MessageItem{
			Type:     api.MessageItemTypeText,
			TextItem: &api.TextItem{Text: text},
		})
	}
	items = append(items, &api.MessageItem{
		Type: api.MessageItemTypeFile,
		FileItem: &api.FileItem{
			Media: &api.CDNMedia{
				EncryptQueryParam: uploaded.DownloadEncryptedQueryParam,
				AesKey:            aesKeyBase64,
				EncryptType:       1,
			},
			FileName: fileName,
			Len:      fmt.Sprintf("%d", uploaded.FileSize),
		},
	})

	for _, item := range items {
		clientID := GenerateClientID()
		req := &api.SendMessageReq{
			Msg: &api.WeixinMessage{
				FromUserID:   "",
				ToUserID:     to,
				ClientID:     clientID,
				MessageType:  api.MessageTypeBot,
				MessageState: api.MessageStateFinish,
				ItemList:     []*api.MessageItem{item},
				ContextToken: contextToken,
			},
		}
		if err := client.SendMessage(ctx, req); err != nil {
			return err
		}
	}

	return nil
}
