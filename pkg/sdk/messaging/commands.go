package messaging

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/wereliang/weixin-agent-sdk/pkg/sdk/api"
)

// SlashCommandResult holds the result of a slash command.
type SlashCommandResult struct {
	Handled bool
}

// SlashCommandContext holds context for slash command handling.
type SlashCommandContext struct {
	To           string
	ContextToken string
	Client       *api.Client
	AccountID    string
	OnClear      func()
}

// debugModeStore holds debug mode state per account.
var (
	debugModeStore = make(map[string]bool)
	debugModeMu    sync.RWMutex
)

// IsDebugMode returns whether debug mode is enabled for an account.
func IsDebugMode(accountID string) bool {
	debugModeMu.RLock()
	defer debugModeMu.RUnlock()
	return debugModeStore[accountID]
}

// ToggleDebugMode toggles debug mode for an account.
func ToggleDebugMode(accountID string) bool {
	debugModeMu.Lock()
	defer debugModeMu.Unlock()
	debugModeStore[accountID] = !debugModeStore[accountID]
	return debugModeStore[accountID]
}

// HandleSlashCommand handles slash commands.
func HandleSlashCommand(ctx context.Context, content string, sctx SlashCommandContext, receivedAt time.Time, eventTimestamp int64) (*SlashCommandResult, error) {
	trimmed := strings.TrimSpace(content)
	if !strings.HasPrefix(trimmed, "/") {
		return &SlashCommandResult{Handled: false}, nil
	}

	spaceIdx := strings.Index(trimmed, " ")
	var command, args string
	if spaceIdx == -1 {
		command = strings.ToLower(trimmed)
		args = ""
	} else {
		command = strings.ToLower(trimmed[:spaceIdx])
		args = trimmed[spaceIdx+1:]
	}

	switch command {
	case "/echo":
		return handleEcho(ctx, sctx, args, receivedAt, eventTimestamp)
	case "/toggle-debug":
		return handleToggleDebug(ctx, sctx)
	case "/clear":
		return handleClear(ctx, sctx)
	default:
		return &SlashCommandResult{Handled: false}, nil
	}
}

func handleEcho(ctx context.Context, sctx SlashCommandContext, args string, receivedAt time.Time, eventTimestamp int64) (*SlashCommandResult, error) {
	message := strings.TrimSpace(args)
	if message != "" {
		if err := SendTextMessage(ctx, sctx.Client, sctx.To, message, sctx.ContextToken); err != nil {
			return nil, err
		}
	}

	eventTs := time.UnixMilli(eventTimestamp)
	platformDelay := "N/A"
	if eventTimestamp > 0 {
		platformDelay = fmt.Sprintf("%dms", receivedAt.Sub(eventTs).Milliseconds())
	}

	timing := fmt.Sprintf(`⏱ 通道耗时
├ 事件时间: %s
├ 平台→插件: %s
└ 插件处理: %dms`,
		func() string {
			if eventTimestamp > 0 {
				return eventTs.Format(time.RFC3339)
			}
			return "N/A"
		}(),
		platformDelay,
		time.Since(receivedAt).Milliseconds())

	if err := SendTextMessage(ctx, sctx.Client, sctx.To, timing, sctx.ContextToken); err != nil {
		return nil, err
	}

	return &SlashCommandResult{Handled: true}, nil
}

func handleToggleDebug(ctx context.Context, sctx SlashCommandContext) (*SlashCommandResult, error) {
	enabled := ToggleDebugMode(sctx.AccountID)
	var msg string
	if enabled {
		msg = "Debug 模式已开启"
	} else {
		msg = "Debug 模式已关闭"
	}

	if err := SendTextMessage(ctx, sctx.Client, sctx.To, msg, sctx.ContextToken); err != nil {
		return nil, err
	}

	return &SlashCommandResult{Handled: true}, nil
}

func handleClear(ctx context.Context, sctx SlashCommandContext) (*SlashCommandResult, error) {
	if sctx.OnClear != nil {
		sctx.OnClear()
	}

	if err := SendTextMessage(ctx, sctx.Client, sctx.To, "✅ 会话已清除，重新开始对话", sctx.ContextToken); err != nil {
		return nil, err
	}

	return &SlashCommandResult{Handled: true}, nil
}
