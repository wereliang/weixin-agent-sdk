// Package sdk provides the WeChat Agent SDK for Go.
package sdk

import (
	"github.com/wereliang/weixin-agent-sdk/pkg/sdk/types"
)

// Re-export types for convenience
type (
	MediaType    = types.MediaType
	MediaInfo    = types.MediaInfo
	ChatRequest  = types.ChatRequest
	ChatResponse = types.ChatResponse
	Agent        = types.Agent
)

// Re-export constants
const (
	MediaTypeImage = types.MediaTypeImage
	MediaTypeAudio = types.MediaTypeAudio
	MediaTypeVideo = types.MediaTypeVideo
	MediaTypeFile  = types.MediaTypeFile
)
