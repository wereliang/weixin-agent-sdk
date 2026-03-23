// Package monitor provides the message long-polling loop.
package monitor

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/wereliang/weixin-agent-sdk/pkg/sdk/api"
	"github.com/wereliang/weixin-agent-sdk/pkg/sdk/messaging"
	"github.com/wereliang/weixin-agent-sdk/pkg/sdk/storage"
	"github.com/wereliang/weixin-agent-sdk/pkg/sdk/types"
)

const (
	DefaultLongPollTimeout = 35 * time.Second
	MaxConsecutiveFailures = 3
	BackoffDelay           = 30 * time.Second
	RetryDelay             = 2 * time.Second
	SessionExpiredErrcode  = -14
	SessionPauseDuration   = 1 * time.Hour
)

// sessionPauseStore holds session pause states.
var (
	sessionPauseStore = make(map[string]time.Time)
	sessionPauseMu    sync.RWMutex
)

func pauseSession(accountID string) {
	sessionPauseMu.Lock()
	defer sessionPauseMu.Unlock()
	sessionPauseStore[accountID] = time.Now().Add(SessionPauseDuration)
}

func getRemainingPauseMs(accountID string) time.Duration {
	sessionPauseMu.RLock()
	defer sessionPauseMu.RUnlock()
	if pauseUntil, ok := sessionPauseStore[accountID]; ok {
		remaining := time.Until(pauseUntil)
		if remaining > 0 {
			return remaining
		}
	}
	return 0
}

// MonitorOptions holds options for the monitor loop.
type MonitorOptions struct {
	BaseURL            string
	CDNBaseURL         string
	Token              string
	AccountID          string
	Agent              types.Agent
	LongPollTimeout    time.Duration
	Log                func(string)
	ErrLog             func(string)
}

// Monitor runs the long-polling loop for receiving messages.
func Monitor(ctx context.Context, opts MonitorOptions) error {
	if opts.Log == nil {
		opts.Log = func(msg string) { fmt.Println(msg) }
	}
	if opts.ErrLog == nil {
		opts.ErrLog = opts.Log
	}
	if opts.LongPollTimeout == 0 {
		opts.LongPollTimeout = DefaultLongPollTimeout
	}

	opts.Log(fmt.Sprintf("[weixin] monitor started (%s, account=%s)", opts.BaseURL, opts.AccountID))

	// Create API client
	client := api.NewClient(opts.BaseURL, opts.Token)
	client.CDNBaseURL = opts.CDNBaseURL

	// Load previous sync buffer
	syncFilePath := storage.GetSyncBufFilePath(opts.AccountID)
	getUpdatesBuf := storage.LoadGetUpdatesBuf(syncFilePath)

	if getUpdatesBuf != "" {
		opts.Log(fmt.Sprintf("[weixin] resuming from previous sync buf (%d bytes)", len(getUpdatesBuf)))
	} else {
		opts.Log("[weixin] no previous sync buf, starting fresh")
	}

	// Config manager for typing tickets
	configCache := make(map[string]string)
	var configMu sync.RWMutex

	getTypingTicket := func(userID, contextToken string) string {
		configMu.RLock()
		ticket := configCache[userID]
		configMu.RUnlock()
		if ticket != "" {
			return ticket
		}

		// Fetch config
		resp, err := client.GetConfig(ctx, userID, contextToken)
		if err == nil && resp.TypingTicket != "" {
			configMu.Lock()
			configCache[userID] = resp.TypingTicket
			configMu.Unlock()
			return resp.TypingTicket
		}
		return ""
	}

	nextTimeoutMs := opts.LongPollTimeout
	consecutiveFailures := 0

	for {
		select {
		case <-ctx.Done():
			opts.Log("[weixin] monitor stopped (context canceled)")
			return ctx.Err()
		default:
		}

		// Check for session pause
		if pauseMs := getRemainingPauseMs(opts.AccountID); pauseMs > 0 {
			opts.Log(fmt.Sprintf("[weixin] session paused, sleeping for %v", pauseMs))
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(pauseMs):
			}
			continue
		}

		// Long-poll getUpdates
		resp, err := client.GetUpdates(ctx, getUpdatesBuf, nextTimeoutMs)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			consecutiveFailures++
			opts.ErrLog(fmt.Sprintf("[weixin] getUpdates error (%d/%d): %v", consecutiveFailures, MaxConsecutiveFailures, err))
			if consecutiveFailures >= MaxConsecutiveFailures {
				consecutiveFailures = 0
				sleepWithContext(ctx, BackoffDelay)
			} else {
				sleepWithContext(ctx, RetryDelay)
			}
			continue
		}

		// Update timeout from server suggestion
		if resp.LongPollingTimeoutMs > 0 {
			nextTimeoutMs = time.Duration(resp.LongPollingTimeoutMs) * time.Millisecond
		}

		// Check for API errors
		isAPIError := (resp.Ret != 0) || (resp.ErrCode != 0)
		if isAPIError {
			isSessionExpired := resp.ErrCode == SessionExpiredErrcode || resp.Ret == SessionExpiredErrcode
			if isSessionExpired {
				pauseSession(opts.AccountID)
				pauseMs := getRemainingPauseMs(opts.AccountID)
				opts.ErrLog(fmt.Sprintf("[weixin] session expired (errcode %d), pausing for %v", SessionExpiredErrcode, pauseMs))
				consecutiveFailures = 0
				sleepWithContext(ctx, pauseMs)
				continue
			}

			consecutiveFailures++
			opts.ErrLog(fmt.Sprintf("[weixin] getUpdates failed: ret=%d errcode=%d errmsg=%s (%d/%d)",
				resp.Ret, resp.ErrCode, resp.ErrMsg, consecutiveFailures, MaxConsecutiveFailures))
			if consecutiveFailures >= MaxConsecutiveFailures {
				consecutiveFailures = 0
				sleepWithContext(ctx, BackoffDelay)
			} else {
				sleepWithContext(ctx, RetryDelay)
			}
			continue
		}

		consecutiveFailures = 0

		// Save sync buffer
		if resp.GetUpdatesBuf != "" {
			if err := storage.SaveGetUpdatesBuf(syncFilePath, resp.GetUpdatesBuf); err != nil {
				opts.ErrLog(fmt.Sprintf("[weixin] save sync buf failed: %v", err))
			}
			getUpdatesBuf = resp.GetUpdatesBuf
		}

		// Process messages
		for _, msg := range resp.Msgs {
			fromUserID := msg.FromUserID
			typingTicket := getTypingTicket(fromUserID, msg.ContextToken)

			deps := messaging.ProcessMessageDeps{
				AccountID:    opts.AccountID,
				Agent:        opts.Agent,
				Client:       client,
				TypingTicket: typingTicket,
				Log:          opts.Log,
				ErrLog:       opts.ErrLog,
			}

			if err := messaging.ProcessOneMessage(ctx, msg, deps); err != nil {
				opts.ErrLog(fmt.Sprintf("[weixin] process message failed: %v", err))
			}
		}
	}
}

func sleepWithContext(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}
