// Example: Simple echo bot that repeats what the user says.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/wereliang/weixin-agent-sdk/pkg/sdk"
)

// EchoAgent is a simple agent that echoes back the user's message.
type EchoAgent struct{}

func (a *EchoAgent) Chat(ctx context.Context, req sdk.ChatRequest) (sdk.ChatResponse, error) {
	response := fmt.Sprintf("你说了: %s", req.Text)
	if req.Media != nil {
		response += fmt.Sprintf("\n附件类型: %s", req.Media.Type)
	}
	return sdk.ChatResponse{Text: response}, nil
}

func (a *EchoAgent) ClearSession(conversationID string) {
	fmt.Printf("[echo] Session cleared for %s\n", conversationID)
}

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Handle signals
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigCh
		fmt.Println("\nShutting down...")
		cancel()
	}()

	// Check if we need to login
	if len(os.Args) > 1 && os.Args[1] == "login" {
		accountID, err := sdk.Login(ctx, nil)
		if err != nil {
			fmt.Printf("Login failed: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("Logged in as: %s\n", accountID)
		return
	}

	// Start the bot
	agent := &EchoAgent{}
	if err := sdk.Start(ctx, agent, nil); err != nil {
		if ctx.Err() == nil {
			fmt.Printf("Error: %v\n", err)
			os.Exit(1)
		}
	}
}
