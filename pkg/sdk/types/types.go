// Package types provides shared types for the WeChat Agent SDK.
package types

import "context"

// MediaType represents the type of media attachment.
type MediaType string

const (
	MediaTypeImage MediaType = "image"
	MediaTypeAudio MediaType = "audio"
	MediaTypeVideo MediaType = "video"
	MediaTypeFile  MediaType = "file"
)

// MediaInfo represents a media attachment in a chat message.
type MediaInfo struct {
	// Type of the media (image, audio, video, file).
	Type MediaType
	// FilePath is the local file path (for received media) or the path/URL to send.
	FilePath string
	// MimeType is the MIME type, e.g., "image/jpeg", "audio/wav".
	MimeType string
	// FileName is the original filename (for file attachments).
	FileName string
}

// ChatRequest represents an incoming chat message to be processed by an Agent.
type ChatRequest struct {
	// ConversationID is the unique identifier for the conversation (user ID).
	// Use this to maintain per-user context.
	ConversationID string
	// Text is the text content of the message.
	Text string
	// Media is the attached media file, if any.
	Media *MediaInfo
}

// ChatResponse represents the Agent's reply to a chat message.
type ChatResponse struct {
	// Text is the reply text (may contain markdown; will be converted to plain text).
	Text string
	// Media is the reply media file, if any.
	Media *MediaInfo
}

// Agent is the interface that any AI backend must implement to integrate with WeChat.
// Implement this interface to connect WeChat to your own AI service.
type Agent interface {
	// Chat processes a single message and returns a reply.
	Chat(ctx context.Context, req ChatRequest) (ChatResponse, error)
	// ClearSession clears/resets the session for a given conversation.
	// This is optional; the Agent can choose not to implement session management.
	ClearSession(conversationID string)
}
