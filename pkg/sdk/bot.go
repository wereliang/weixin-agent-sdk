package sdk

import (
	"context"
	"fmt"
	"os"

	qrterminal "github.com/mdp/qrterminal/v3"

	"github.com/wereliang/weixin-agent-sdk/pkg/sdk/api"
	"github.com/wereliang/weixin-agent-sdk/pkg/sdk/auth"
	"github.com/wereliang/weixin-agent-sdk/pkg/sdk/monitor"
)

// LoginOptions holds options for QR code login.
type LoginOptions struct {
	// BaseURL overrides the API base URL.
	BaseURL string
	// Log is the log callback (defaults to fmt.Println).
	Log func(string)
}

// StartOptions holds options for starting the bot.
type StartOptions struct {
	// AccountID is the account ID to use. Auto-selects the first registered account if omitted.
	AccountID string
	// Log is the log callback (defaults to fmt.Println).
	Log func(string)
}

// Login performs interactive QR-code login.
// Prints the QR code to the terminal and waits for the user to scan it with WeChat.
// Returns the normalized account ID on success.
func Login(ctx context.Context, opts *LoginOptions) (string, error) {
	if opts == nil {
		opts = &LoginOptions{}
	}
	log := opts.Log
	if log == nil {
		log = func(msg string) { fmt.Println(msg) }
	}

	baseURL := opts.BaseURL
	if baseURL == "" {
		baseURL = api.DefaultBaseURL
	}

	log("正在启动微信扫码登录...")

	result, err := auth.Login(ctx, auth.LoginOptions{
		BaseURL: baseURL,
		OnQRCode: func(qrcodeURL string) {
			log("\n使用微信扫描以下二维码，以完成连接：\n")
			qrterminal.GenerateWithConfig(qrcodeURL, qrterminal.Config{
				Level:     qrterminal.L,
				Writer:    os.Stdout,
				BlackChar: qrterminal.WHITE,
				WhiteChar: qrterminal.BLACK,
				QuietZone: 1,
			})
			log("")
		},
		OnScanned: func() {
			log("👀 已扫码，在微信继续操作...")
		},
		OnExpired: func(refreshCount, maxRefresh int) {
			log(fmt.Sprintf("⏳ 二维码已过期，正在刷新...(%d/%d)", refreshCount, maxRefresh))
		},
	})
	if err != nil {
		return "", err
	}

	// Save account
	normalizedID := auth.NormalizeAccountID(result.AccountID)
	if err := auth.SaveAccount(normalizedID, auth.AccountData{
		Token:   result.BotToken,
		BaseURL: result.BaseURL,
		UserID:  result.UserID,
	}); err != nil {
		return "", fmt.Errorf("save account: %w", err)
	}
	if err := auth.RegisterAccountID(normalizedID); err != nil {
		return "", fmt.Errorf("register account: %w", err)
	}

	log("\n✅ 与微信连接成功！")
	return normalizedID, nil
}

// Start starts the bot - long-polls for new messages and dispatches them to the agent.
// Blocks until the context is canceled or an unrecoverable error occurs.
func Start(ctx context.Context, agent Agent, opts *StartOptions) error {
	if opts == nil {
		opts = &StartOptions{}
	}
	log := opts.Log
	if log == nil {
		log = func(msg string) { fmt.Println(msg) }
	}

	// Resolve account
	accountID := opts.AccountID
	if accountID == "" {
		ids := auth.ListAccountIDs()
		if len(ids) == 0 {
			return fmt.Errorf("没有已登录的账号，请先运行 Login")
		}
		accountID = ids[0]
		if len(ids) > 1 {
			log(fmt.Sprintf("[weixin] 检测到多个账号，使用第一个: %s", accountID))
		}
	}

	account, err := auth.ResolveAccount(accountID)
	if err != nil {
		return err
	}
	if account == nil || !account.Configured {
		return fmt.Errorf("账号 %s 未配置 (缺少 token)，请先运行 Login", accountID)
	}

	log(fmt.Sprintf("[weixin] 启动 bot, account=%s", account.AccountID))

	return monitor.Monitor(ctx, monitor.MonitorOptions{
		BaseURL:    account.BaseURL,
		CDNBaseURL: account.CDNBaseURL,
		Token:      account.Token,
		AccountID:  account.AccountID,
		Agent:      agent,
		Log:        log,
		ErrLog:     log,
	})
}
