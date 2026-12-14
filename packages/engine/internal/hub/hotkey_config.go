package hub

import (
	"fmt"
	"strings"

	"github.com/chirag3003/dictation/internal/config"
	windesktop "github.com/chirag3003/dictation/internal/desktop/windows"
)

// ConfigHotkey stores the global Dictation hotkey in config.toml (used on
// Windows and other non-GNOME platforms).
type ConfigHotkey struct {
	Path    string
	Service ConfigService
}

func (h ConfigHotkey) Get() (string, error) {
	c, err := config.Load(h.Path)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(c.Hotkey) == "" {
		return windesktop.DefaultHotkey, nil
	}
	return c.Hotkey, nil
}

func (h ConfigHotkey) Set(accel string) error {
	accel = strings.TrimSpace(accel)
	if _, err := windesktop.ParseAccelerator(accel); err != nil {
		return fmt.Errorf("invalid hotkey %q: %w", accel, err)
	}
	if err := config.Set(h.Path, "hotkey", accel); err != nil {
		return err
	}
	if h.Service != nil {
		_ = h.Service.ReloadConfig()
	}
	return nil
}

