# weixin-agent-sdk (Go)

微信 AI Agent 桥接框架的 Go 语言版本 —— 通过简单的 Agent 接口，将任意 AI 后端接入微信。

## 项目结构

```
go/
├── pkg/
│   └── sdk/                 # 核心 SDK
│       ├── agent.go        # Agent 接口定义
│       ├── bot.go          # Login() + Start() 入口
│       ├── api/            # WeChat API 客户端
│       ├── auth/           # 账号认证
│       ├── cdn/            # CDN 上传/下载/加密
│       ├── messaging/      # 消息处理
│       ├── monitor/        # 长轮询循环
│       └── storage/        # 状态持久化
└── examples/
    └── echo/               # Echo 示例
```

## 快速开始

### 安装依赖

```bash
cd go
go mod tidy
```

### 运行 Echo 示例

```bash
# 扫码登录
go run examples/echo/main.go login

# 启动 bot
go run examples/echo/main.go
```

## Agent 接口

```go
type Agent interface {
    // Chat 处理单条消息并返回回复
    Chat(ctx context.Context, req ChatRequest) (ChatResponse, error)
    // ClearSession 清除指定会话
    ClearSession(conversationID string)
}

type ChatRequest struct {
    ConversationID string     // 用户标识
    Text           string     // 文本内容
    Media          *MediaInfo // 附件（图片/语音/视频/文件）
}

type ChatResponse struct {
    Text  string     // 回复文本
    Media *MediaInfo // 回复媒体
}
```

## 最简示例

```go
package main

import (
    "context"
    "fmt"
    "github.com/wereliang/weixin-agent-sdk/pkg/sdk"
)

type MyAgent struct{}

func (a *MyAgent) Chat(ctx context.Context, req sdk.ChatRequest) (sdk.ChatResponse, error) {
    return sdk.ChatResponse{Text: fmt.Sprintf("你说了: %s", req.Text)}, nil
}

func (a *MyAgent) ClearSession(conversationID string) {}

func main() {
    ctx := context.Background()

    // 扫码登录（首次运行）
    sdk.Login(ctx, nil)

    // 启动 bot
    sdk.Start(ctx, &MyAgent{}, nil)
}
```

## 支持的消息类型

### 接收（微信 → Agent）

| 类型 | MediaInfo.Type | 说明 |
|------|---------------|------|
| 文本 | — | `request.Text` 直接拿到文字 |
| 图片 | `image` | 自动从 CDN 下载解密 |
| 语音 | `audio` | SILK 格式 |
| 视频 | `video` | 自动下载解密 |
| 文件 | `file` | 自动下载解密 |
| 语音转文字 | — | 微信侧转写的文字作为 `request.Text` |

### 发送（Agent → 微信）

| 类型 | 用法 |
|------|------|
| 文本 | 返回 `{Text: "..."}` |
| 图片 | 返回 `{Media: {Type: "image", FilePath: "/path/to/img.png"}}` |
| 视频 | 返回 `{Media: {Type: "video", FilePath: "/path/to/video.mp4"}}` |
| 文件 | 返回 `{Media: {Type: "file", FilePath: "/path/to/doc.pdf"}}` |
| 远程图片 | `FilePath` 填 HTTPS 链接，SDK 自动下载后上传 |

## 内置斜杠命令

- `/echo <消息>` — 直接回复（不经过 Agent）
- `/toggle-debug` — 开关 debug 模式
- `/clear` — 清除当前会话

## 技术细节

- 使用长轮询 (`getUpdates`) 接收消息
- 媒体文件通过微信 CDN 中转，AES-128-ECB 加密
- 状态持久化到 `~/.openclaw/`
- 会话过期自动重连（errcode -14 触发 1 小时冷却）

## 与 TypeScript 版本的对应关系

| TypeScript 文件 | Go 文件 |
|----------------|---------|
| `src/bot.ts` | `pkg/sdk/bot.go` |
| `src/agent/interface.ts` | `pkg/sdk/agent.go` |
| `src/api/types.ts` | `pkg/sdk/api/types.go` |
| `src/api/api.ts` | `pkg/sdk/api/client.go` |
| `src/auth/accounts.ts` | `pkg/sdk/auth/accounts.go` |
| `src/auth/login-qr.ts` | `pkg/sdk/auth/qrlogin.go` |
| `src/cdn/aes-ecb.ts` | `pkg/sdk/cdn/aes.go` |
| `src/messaging/process-message.ts` | `pkg/sdk/messaging/process.go` |
| `src/monitor/monitor.ts` | `pkg/sdk/monitor/monitor.go` |
