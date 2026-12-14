package windesktop

import (
	"path/filepath"
	"strings"

	"github.com/chirag3003/dictation/internal/style"
)

// FocusInfo describes the foreground Windows application.
type FocusInfo struct {
	HasFocus   bool
	AppID      string // process basename without .exe (e.g. "msedge", "WindowsTerminal")
	Title      string // window title
	IsTerminal bool
	IsMintty   bool // Git Bash / MSYS2 mintty uses Shift+Insert
	Elevated   bool // true when target runs elevated (UIPI blocks SendInput)
}

// StyleApp converts FocusInfo into the style package's App representation.
func (f FocusInfo) StyleApp() style.App {
	return style.App{ID: f.AppID, WMClass: f.AppID, Title: f.Title}
}

func normalizeExeName(fullPath string) string {
	base := filepath.Base(strings.TrimSpace(fullPath))
	if base == "." || base == string(filepath.Separator) {
		return ""
	}
	if strings.EqualFold(filepath.Ext(base), ".exe") {
		base = base[:len(base)-4]
	}
	return base
}

func classifyTerminal(appID string) (isTerminal, isMintty bool) {
	switch strings.ToLower(appID) {
	case "mintty":
		return true, true
	case "windowsterminal", "cmd", "powershell", "pwsh", "wezterm-gui", "alacritty", "conemu64", "conemu":
		return true, false
	default:
		return false, false
	}
}

