package windesktop

import (
	"errors"
	"fmt"
	"strings"
)

const (
	autostartRegPath   = `Software\Microsoft\Windows\CurrentVersion\Run`
	autostartValueName = "Dictation"
)

// regStore is the thin HKCU\...\Run registry seam for login autostart.
type regStore interface {
	getString(path, name string) (string, bool, error)
	setString(path, name, value string) error
	deleteValue(path, name string) error
}

// Autostart manages the per-user Windows login Run entry for
// dictation-desktop.exe --background.
type Autostart struct {
	store regStore
}

// NewAutostart returns an Autostart backed by the live Windows Registry.
func NewAutostart() *Autostart {
	return &Autostart{store: newWin32RegStore()}
}

func (a *Autostart) Enabled() (bool, error) {
	v, ok, err := a.store.getString(autostartRegPath, autostartValueName)
	if err != nil {
		return false, err
	}
	return ok && strings.TrimSpace(v) != "", nil
}

func (a *Autostart) SetEnabled(on bool, exePath string) error {
	if !on {
		return a.store.deleteValue(autostartRegPath, autostartValueName)
	}
	exePath = strings.TrimSpace(exePath)
	if exePath == "" {
		return errors.New("windesktop: autostart requires desktop executable path")
	}
	cmd := fmt.Sprintf(`"%s" --background`, exePath)
	return a.store.setString(autostartRegPath, autostartValueName, cmd)
}

