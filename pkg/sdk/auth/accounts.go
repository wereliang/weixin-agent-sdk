// Package auth provides authentication and account management.
package auth

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/wereliang/weixin-agent-sdk/pkg/sdk/api"
	"github.com/wereliang/weixin-agent-sdk/pkg/sdk/storage"
)

// AccountData holds per-account credentials.
type AccountData struct {
	Token   string `json:"token,omitempty"`
	SavedAt string `json:"savedAt,omitempty"`
	BaseURL string `json:"baseUrl,omitempty"`
	UserID  string `json:"userId,omitempty"`
}

// ResolvedAccount holds resolved account information.
type ResolvedAccount struct {
	AccountID  string
	BaseURL    string
	CDNBaseURL string
	Token      string
	Enabled    bool
	Configured bool
}

// NormalizeAccountID normalizes an account ID to a filesystem-safe string.
func NormalizeAccountID(raw string) string {
	id := strings.TrimSpace(raw)
	id = strings.ToLower(id)
	id = strings.ReplaceAll(id, "@", "-")
	id = strings.ReplaceAll(id, ".", "-")
	return id
}

// deriveRawAccountID reverses normalizeAccountID for known patterns.
func deriveRawAccountID(normalizedID string) string {
	if strings.HasSuffix(normalizedID, "-im-bot") {
		return normalizedID[:len(normalizedID)-7] + "@im.bot"
	}
	if strings.HasSuffix(normalizedID, "-im-wechat") {
		return normalizedID[:len(normalizedID)-10] + "@im.wechat"
	}
	return ""
}

func resolveAccountIndexPath() string {
	return filepath.Join(storage.ResolveWeixinStateDir(), "accounts.json")
}

func resolveAccountPath(accountID string) string {
	return filepath.Join(storage.ResolveAccountsDir(), accountID+".json")
}

// ListAccountIDs returns all registered account IDs.
func ListAccountIDs() []string {
	data, err := os.ReadFile(resolveAccountIndexPath())
	if err != nil {
		return nil
	}
	var ids []string
	if err := json.Unmarshal(data, &ids); err != nil {
		return nil
	}
	// Filter empty strings
	result := make([]string, 0, len(ids))
	for _, id := range ids {
		if strings.TrimSpace(id) != "" {
			result = append(result, id)
		}
	}
	return result
}

// RegisterAccountID registers an account ID as the sole account.
func RegisterAccountID(accountID string) error {
	dir := storage.ResolveWeixinStateDir()
	if err := storage.EnsureDir(dir); err != nil {
		return err
	}

	data, err := json.MarshalIndent([]string{accountID}, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(resolveAccountIndexPath(), data, 0644)
}

func readAccountFile(filePath string) *AccountData {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil
	}
	var account AccountData
	if err := json.Unmarshal(data, &account); err != nil {
		return nil
	}
	return &account
}

// LoadAccount loads account data by ID.
func LoadAccount(accountID string) *AccountData {
	// Primary path
	if account := readAccountFile(resolveAccountPath(accountID)); account != nil {
		return account
	}

	// Compat: try raw accountID
	if rawID := deriveRawAccountID(accountID); rawID != "" {
		if account := readAccountFile(resolveAccountPath(rawID)); account != nil {
			return account
		}
	}

	return nil
}

// SaveAccount saves account data after QR login.
func SaveAccount(accountID string, update AccountData) error {
	dir := storage.ResolveAccountsDir()
	if err := storage.EnsureDir(dir); err != nil {
		return err
	}

	existing := LoadAccount(accountID)
	if existing == nil {
		existing = &AccountData{}
	}

	// Merge fields
	if update.Token != "" {
		existing.Token = strings.TrimSpace(update.Token)
		existing.SavedAt = time.Now().UTC().Format(time.RFC3339)
	}
	if update.BaseURL != "" {
		existing.BaseURL = strings.TrimSpace(update.BaseURL)
	}
	if update.UserID != "" {
		existing.UserID = strings.TrimSpace(update.UserID)
	}

	data, err := json.MarshalIndent(existing, "", "  ")
	if err != nil {
		return err
	}

	filePath := resolveAccountPath(accountID)
	if err := os.WriteFile(filePath, data, 0600); err != nil {
		return err
	}

	return nil
}

// ClearAccount removes account data.
func ClearAccount(accountID string) {
	os.Remove(resolveAccountPath(accountID))
}

// ResolveAccount resolves an account by ID.
func ResolveAccount(accountID string) (*ResolvedAccount, error) {
	raw := strings.TrimSpace(accountID)
	if raw == "" {
		return nil, nil
	}
	id := NormalizeAccountID(raw)

	accountData := LoadAccount(id)
	token := ""
	stateBaseURL := ""
	if accountData != nil {
		token = strings.TrimSpace(accountData.Token)
		stateBaseURL = strings.TrimSpace(accountData.BaseURL)
	}

	baseURL := stateBaseURL
	if baseURL == "" {
		baseURL = api.DefaultBaseURL
	}

	return &ResolvedAccount{
		AccountID:  id,
		BaseURL:    baseURL,
		CDNBaseURL: api.CDNBaseURL,
		Token:      token,
		Enabled:    true,
		Configured: token != "",
	}, nil
}
