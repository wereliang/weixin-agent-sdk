// Package storage provides state persistence utilities.
package storage

import (
	"os"
	"path/filepath"
)

// ResolveStateDir returns the OpenClaw state directory.
// Checks OPENCLAW_STATE_DIR env var, then falls back to ~/.openclaw
func ResolveStateDir() string {
	if dir := os.Getenv("OPENCLAW_STATE_DIR"); dir != "" {
		return dir
	}
	if dir := os.Getenv("CLAWDBOT_STATE_DIR"); dir != "" {
		return dir
	}
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	return filepath.Join(home, ".openclaw")
}

// ResolveWeixinStateDir returns the WeChat-specific state directory.
func ResolveWeixinStateDir() string {
	return filepath.Join(ResolveStateDir(), "openclaw-weixin")
}

// ResolveAccountsDir returns the accounts directory.
func ResolveAccountsDir() string {
	return filepath.Join(ResolveWeixinStateDir(), "accounts")
}

// EnsureDir creates a directory if it doesn't exist.
func EnsureDir(path string) error {
	return os.MkdirAll(path, 0755)
}
