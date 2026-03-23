// Package messaging provides message processing utilities.
package messaging

import (
	"sync"

	"github.com/wereliang/weixin-agent-sdk/pkg/sdk/api"
)

// contextTokenStore holds context tokens per account+user.
var (
	contextTokenStore = make(map[string]string)
	contextTokenMu    sync.RWMutex
)

func contextTokenKey(accountID, userID string) string {
	return accountID + ":" + userID
}

// SetContextToken stores a context token for a given account+user pair.
func SetContextToken(accountID, userID, token string) {
	contextTokenMu.Lock()
	defer contextTokenMu.Unlock()
	contextTokenStore[contextTokenKey(accountID, userID)] = token
}

// GetContextToken retrieves the cached context token.
func GetContextToken(accountID, userID string) string {
	contextTokenMu.RLock()
	defer contextTokenMu.RUnlock()
	return contextTokenStore[contextTokenKey(accountID, userID)]
}

// IsMediaItem returns true if the item is a media type.
func IsMediaItem(item *api.MessageItem) bool {
	if item == nil {
		return false
	}
	return item.Type == api.MessageItemTypeImage ||
		item.Type == api.MessageItemTypeVideo ||
		item.Type == api.MessageItemTypeFile ||
		item.Type == api.MessageItemTypeVoice
}

// BodyFromItemList extracts text content from a message item list.
func BodyFromItemList(itemList []*api.MessageItem) string {
	if len(itemList) == 0 {
		return ""
	}

	for _, item := range itemList {
		if item.Type == api.MessageItemTypeText && item.TextItem != nil && item.TextItem.Text != "" {
			text := item.TextItem.Text
			ref := item.RefMsg
			if ref == nil {
				return text
			}
			// Quoted media is passed separately; only include the current text
			if ref.MessageItem != nil && IsMediaItem(ref.MessageItem) {
				return text
			}
			// Build quoted context
			parts := []string{}
			if ref.Title != "" {
				parts = append(parts, ref.Title)
			}
			if ref.MessageItem != nil {
				refBody := BodyFromItemList([]*api.MessageItem{ref.MessageItem})
				if refBody != "" {
					parts = append(parts, refBody)
				}
			}
			if len(parts) == 0 {
				return text
			}
			return "[引用: " + joinStrings(parts, " | ") + "]\n" + text
		}

		// Voice-to-text transcription
		if item.Type == api.MessageItemTypeVoice && item.VoiceItem != nil && item.VoiceItem.Text != "" {
			return item.VoiceItem.Text
		}
	}

	return ""
}

func joinStrings(parts []string, sep string) string {
	if len(parts) == 0 {
		return ""
	}
	result := parts[0]
	for i := 1; i < len(parts); i++ {
		result += sep + parts[i]
	}
	return result
}

// FindMediaItem finds the first downloadable media item from a message.
func FindMediaItem(itemList []*api.MessageItem) *api.MessageItem {
	if len(itemList) == 0 {
		return nil
	}

	// Direct media: IMAGE > VIDEO > FILE > VOICE (skip voice with transcription)
	for _, item := range itemList {
		if item.Type == api.MessageItemTypeImage && item.ImageItem != nil &&
			item.ImageItem.Media != nil && item.ImageItem.Media.EncryptQueryParam != "" {
			return item
		}
	}
	for _, item := range itemList {
		if item.Type == api.MessageItemTypeVideo && item.VideoItem != nil &&
			item.VideoItem.Media != nil && item.VideoItem.Media.EncryptQueryParam != "" {
			return item
		}
	}
	for _, item := range itemList {
		if item.Type == api.MessageItemTypeFile && item.FileItem != nil &&
			item.FileItem.Media != nil && item.FileItem.Media.EncryptQueryParam != "" {
			return item
		}
	}
	for _, item := range itemList {
		if item.Type == api.MessageItemTypeVoice && item.VoiceItem != nil &&
			item.VoiceItem.Media != nil && item.VoiceItem.Media.EncryptQueryParam != "" &&
			item.VoiceItem.Text == "" { // Skip voice with transcription
			return item
		}
	}

	// Quoted media: check ref_msg
	for _, item := range itemList {
		if item.Type == api.MessageItemTypeText && item.RefMsg != nil &&
			item.RefMsg.MessageItem != nil && IsMediaItem(item.RefMsg.MessageItem) {
			return item.RefMsg.MessageItem
		}
	}

	return nil
}
