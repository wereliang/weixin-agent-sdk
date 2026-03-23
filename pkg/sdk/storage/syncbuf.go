package storage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// SyncBufData holds the persisted sync buffer.
type SyncBufData struct {
	GetUpdatesBuf string `json:"get_updates_buf"`
}

// GetSyncBufFilePath returns the path to the sync buffer file for an account.
func GetSyncBufFilePath(accountID string) string {
	return filepath.Join(ResolveAccountsDir(), accountID+".sync.json")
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

// readSyncBufFile reads a sync buffer file.
func readSyncBufFile(filePath string) (string, bool) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return "", false
	}
	var buf SyncBufData
	if err := json.Unmarshal(data, &buf); err != nil {
		return "", false
	}
	return buf.GetUpdatesBuf, buf.GetUpdatesBuf != ""
}

// LoadGetUpdatesBuf loads the persisted get_updates_buf.
// Falls back to compatibility paths for old installs.
func LoadGetUpdatesBuf(filePath string) string {
	// Primary path
	if buf, ok := readSyncBufFile(filePath); ok {
		return buf
	}

	// Compat: try raw accountID derived from normalized
	accountID := strings.TrimSuffix(filepath.Base(filePath), ".sync.json")
	if rawID := deriveRawAccountID(accountID); rawID != "" {
		compatPath := filepath.Join(ResolveAccountsDir(), rawID+".sync.json")
		if buf, ok := readSyncBufFile(compatPath); ok {
			return buf
		}
	}

	// Legacy: old single-account installs
	legacyPath := filepath.Join(
		ResolveStateDir(),
		"agents", "default", "sessions", ".openclaw-weixin-sync", "default.json",
	)
	if buf, ok := readSyncBufFile(legacyPath); ok {
		return buf
	}

	return ""
}

// SaveGetUpdatesBuf persists the get_updates_buf.
func SaveGetUpdatesBuf(filePath, getUpdatesBuf string) error {
	dir := filepath.Dir(filePath)
	if err := EnsureDir(dir); err != nil {
		return err
	}

	data := SyncBufData{GetUpdatesBuf: getUpdatesBuf}
	buf, err := json.Marshal(data)
	if err != nil {
		return err
	}

	return os.WriteFile(filePath, buf, 0644)
}
