package hub

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/godbus/dbus/v5"

	"github.com/chirag3003/dictation/internal/audio"
)

// ExtInfo is what GNOME Shell knows of an extension.
type ExtInfo struct {
	Known   bool // the running Shell has loaded its files
	Enabled bool
}

// Extensions is GNOME Shell's extension manager.
type Extensions interface {
	Info(uuid string) (ExtInfo, error)
	Enable(uuid string) error
}

// MicSource is a capture device the mic test opens: an *audio.Mic.
type MicSource interface {
	Open(onFrames func([]float32)) error
	Close()
}

// Extension states for the setup flow.
const (
	ExtEnabled     = "enabled"
	ExtDisabled    = "disabled"     // installed and known; can be enabled here
	ExtNeedsLogout = "needs-logout" // installed but the Shell started before it was
	ExtMissing     = "missing"
	ExtUnknown     = "unknown" // the Shell can't be asked
)

// ExtStatus is the GNOME Shell extension's state as the setup flow shows it.
type ExtStatus struct {
	State   string `json:"state"`
	Message string `json:"message"`
}

// SetupStatus is the first-run setup's state.
type SetupStatus struct {
	Done      bool      `json:"done"`
	Extension ExtStatus `json:"extension"`
}

// Setup backs the first-run setup flow: the "setup done" flag, the mic
// test and the extension check. Model download and settings reuse
// Settings.
type Setup struct {
	flag      string
	ext       Extensions
	uuid      string
	installed func() bool
	newMic    func(device string) MicSource

	mu    sync.Mutex
	mic   MicSource
	level float64
}

// NewSetup returns Setup with its done flag at flag. ext and newMic may be
// nil when unavailable; installed reports whether the extension's files
// are on disk.
func NewSetup(flag string, ext Extensions, uuid string, installed func() bool, newMic func(string) MicSource) *Setup {
	return &Setup{flag: flag, ext: ext, uuid: uuid, installed: installed, newMic: newMic}
}

// Status reports whether setup was completed and the extension's state.
func (s *Setup) Status() SetupStatus {
	_, err := os.Stat(s.flag)
	return SetupStatus{Done: err == nil, Extension: s.extension()}
}

// MarkDone records that setup was completed, so the Hub stops opening it.
func (s *Setup) MarkDone() error {
	if err := os.MkdirAll(filepath.Dir(s.flag), 0o755); err != nil {
		return err
	}
	return os.WriteFile(s.flag, nil, 0o644)
}

func (s *Setup) extension() ExtStatus {
	if s.ext == nil {
		return ExtStatus{ExtUnknown, "GNOME Shell can't be reached; enable the extension with: gnome-extensions enable " + s.uuid}
	}
	info, err := s.ext.Info(s.uuid)
	if err != nil {
		return ExtStatus{ExtUnknown, "Couldn't ask GNOME Shell: " + err.Error()}
	}
	switch {
	case info.Known && info.Enabled:
		return ExtStatus{State: ExtEnabled}
	case info.Known:
		return ExtStatus{ExtDisabled, "The Dictation extension is installed but turned off."}
	case s.installed():
		return ExtStatus{ExtNeedsLogout, "The extension was installed after you logged in. Log out and back in, then reopen setup to enable it."}
	}
	return ExtStatus{ExtMissing, "The Dictation GNOME Shell extension is not installed; reinstall the dictation package."}
}

// EnableExtension turns the extension on for this user when the Shell
// knows it, and returns its new state.
func (s *Setup) EnableExtension() (ExtStatus, error) {
	st := s.extension()
	if st.State != ExtDisabled {
		return st, nil
	}
	if err := s.ext.Enable(s.uuid); err != nil {
		return st, fmt.Errorf("enabling the extension: %w", err)
	}
	return s.extension(), nil
}

// StartMicTest opens device ("" for the default) and starts measuring its
// level; MicLevel reads it.
func (s *Setup) StartMicTest(device string) error {
	if s.newMic == nil {
		return errors.New("the mic test is unavailable")
	}
	s.StopMicTest()
	m := s.newMic(device)
	err := m.Open(func(frames []float32) {
		l := audio.RMS(frames)
		s.mu.Lock()
		s.level = l
		s.mu.Unlock()
	})
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.mic = m
	s.mu.Unlock()
	return nil
}

// MicLevel is the mic test's latest RMS level, 0 when it is stopped.
func (s *Setup) MicLevel() float64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.level
}

// StopMicTest closes the mic test's device.
func (s *Setup) StopMicTest() {
	s.mu.Lock()
	m := s.mic
	s.mic = nil
	s.mu.Unlock()
	if m != nil {
		m.Close()
	}
	s.mu.Lock()
	s.level = 0
	s.mu.Unlock()
}

// ShellExtensions is GNOME Shell's org.gnome.Shell.Extensions D-Bus API.
type ShellExtensions struct {
	Conn *dbus.Conn
}

func (e ShellExtensions) obj() dbus.BusObject {
	return e.Conn.Object("org.gnome.Shell.Extensions", "/org/gnome/Shell/Extensions")
}

// Info reads the extension's state; an extension the Shell has not loaded
// comes back as an empty dictionary.
func (e ShellExtensions) Info(uuid string) (ExtInfo, error) {
	var info map[string]dbus.Variant
	if err := e.obj().Call("org.gnome.Shell.Extensions.GetExtensionInfo", 0, uuid).Store(&info); err != nil {
		return ExtInfo{}, err
	}
	if len(info) == 0 {
		return ExtInfo{}, nil
	}
	var enabled bool
	if v, ok := info["enabled"]; ok {
		enabled, _ = v.Value().(bool)
	} else if v, ok := info["state"]; ok {
		st, _ := v.Value().(float64)
		enabled = st == 1 // ExtensionState.ENABLED (older Shells have no "enabled")
	}
	return ExtInfo{Known: true, Enabled: enabled}, nil
}

// Enable turns the extension on for the user.
func (e ShellExtensions) Enable(uuid string) error {
	var ok bool
	if err := e.obj().Call("org.gnome.Shell.Extensions.EnableExtension", 0, uuid).Store(&ok); err != nil {
		return err
	}
	if !ok {
		return errors.New("GNOME Shell refused to enable it")
	}
	return nil
}
