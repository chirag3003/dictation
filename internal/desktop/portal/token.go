package portal

import (
	"os"
	"path/filepath"
	"strings"
)

// TokenFile stores the RemoteDesktop restore token, so the permission
// prompt appears only the first time. Tokens are single-use: save the new
// one after every Start.
type TokenFile string

// Load returns the stored token, or "" if there is none.
func (f TokenFile) Load() string {
	b, err := os.ReadFile(string(f))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// Save replaces the stored token.
func (f TokenFile) Save(token string) error {
	if err := os.MkdirAll(filepath.Dir(string(f)), 0o700); err != nil {
		return err
	}
	return os.WriteFile(string(f), []byte(token+"\n"), 0o600)
}
