package hub

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"sync"

	"github.com/chirag3003/dictation/internal/config"
	"github.com/chirag3003/dictation/internal/dictation"
	"github.com/chirag3003/dictation/internal/models"
	"github.com/chirag3003/dictation/internal/stt"
)

// ConfigService is the part of the background service the Settings screen
// uses: in practice a *dbusapi.Client.
type ConfigService interface {
	ReloadConfig() error
	UseModel(id string) error
	CleanupStatus() (string, error)
}

// Hotkey reads and writes the extension's hotkey (a GTK accelerator such
// as <Super>z).
type Hotkey interface {
	Get() (string, error)
	Set(accel string) error
}

// Values are the settings the Settings screen shows.
type Values struct {
	Device          string   `json:"device"`
	Devices         []string `json:"devices"` // capture device names, for the picker
	DevicesError    string   `json:"devicesError"`
	Sounds          bool     `json:"sounds"`
	History         bool     `json:"history"`
	HistoryDays     int      `json:"historyDays"`
	WarmMicSeconds  int      `json:"warmMicSeconds"`
	TapThresholdMs  int      `json:"tapThresholdMs"`
	RightCtrl       bool     `json:"rightCtrl"`
	LiveTextInApp   bool     `json:"liveTextInApp"`
	Hotkey          string   `json:"hotkey"`
	HotkeyError     string   `json:"hotkeyError"` // why the hotkey can't be shown (no extension)
	CleanupLLM      bool     `json:"cleanupLLM"`
	Formatting      bool     `json:"formatting"`      // needs CleanupLLM
	CleanupRewrites bool     `json:"cleanupRewrites"` // needs CleanupLLM
	CleanupModel    string   `json:"cleanupModel"`
	CleanupStatus   string   `json:"cleanupStatus"` // the Cleanup LLM's state while CleanupLLM is on
}

// Result says what became of a changed setting.
type Result struct {
	Applied bool   `json:"applied"` // the running service applied it
	Note    string `json:"note"`    // shown to the user, e.g. needs a restart
}

// Model is a speech model as the Settings screen sees it.
type Model struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Size        int64  `json:"size"`
	Installed   bool   `json:"installed"`
	Streaming   bool   `json:"streaming"`
	Selected    bool   `json:"selected"` // the configured model
	Downloading bool   `json:"downloading"`
	Done        int64  `json:"done"`
	Total       int64  `json:"total"`
	Error       string `json:"error"` // the last download's failure
}

// settable are the config keys the Settings screen may change. The model
// has its own methods; num_threads is left to the config file.
var settable = map[string]bool{
	"device": true, "sounds": true, "history": true, "history_days": true,
	"warm_mic_seconds": true, "tap_threshold_ms": true, "right_ctrl": true,
	"live_text_in_app": true, "cleanup_llm": true, "formatting": true, "cleanup_rewrites": true,
}

// needsCleanupLLM are the settable keys that can only be turned on with
// cleanup_llm, by the name the Settings screen shows.
var needsCleanupLLM = map[string]string{"formatting": "Formatting", "cleanup_rewrites": "Allow rewrites"}

type download struct {
	done, total int64
	running     bool
	err         string
}

// Settings backs the Settings screen. It writes the config file and asks
// the service to apply it.
type Settings struct {
	path    string
	svc     ConfigService
	store   models.Store
	hotkey  Hotkey
	devices func() ([]string, error)
	pull    func(context.Context, models.Model, models.Progress) error

	mu        sync.Mutex
	downloads map[string]*download
}

// NewSettings returns Settings over the config file at path. svc, hotkey
// and devices may be nil when unavailable.
func NewSettings(path string, svc ConfigService, store models.Store, hotkey Hotkey, devices func() ([]string, error)) *Settings {
	s := &Settings{path: path, svc: svc, store: store, hotkey: hotkey, devices: devices, downloads: map[string]*download{}}
	s.pull = func(ctx context.Context, m models.Model, p models.Progress) error { return store.Pull(ctx, m, p) }
	return s
}

// Get returns the current settings.
func (s *Settings) Get() (Values, error) {
	c, err := config.Load(s.path)
	if err != nil {
		return Values{}, err
	}
	v := Values{
		Device: c.Device, Devices: []string{}, Sounds: c.Sounds, History: c.History, HistoryDays: c.HistoryDays,
		WarmMicSeconds: c.WarmMicSeconds, TapThresholdMs: c.TapThresholdMs,
		RightCtrl: c.RightCtrl, LiveTextInApp: c.LiveTextInApp,
		CleanupLLM: c.CleanupLLM, Formatting: c.Formatting, CleanupRewrites: c.CleanupRewrites, CleanupModel: c.CleanupModel,
	}
	if s.hotkey == nil {
		v.HotkeyError = "the GNOME Shell extension is not installed"
	} else if v.Hotkey, err = s.hotkey.Get(); err != nil {
		v.HotkeyError = err.Error()
	}
	if s.devices == nil {
		v.DevicesError = "listing microphones is unavailable"
	} else if ds, err := s.devices(); err != nil {
		v.DevicesError = err.Error()
	} else if ds != nil {
		v.Devices = ds
	}
	if c.CleanupLLM {
		v.CleanupStatus = s.cleanupStatus()
	}
	return v, nil
}

// cleanupStatus asks the service how the Cleanup LLM is doing.
func (s *Settings) cleanupStatus() string {
	if s.svc == nil {
		return "service not running"
	}
	st, err := s.svc.CleanupStatus()
	if err == nil {
		return st
	}
	if ss, ok := state(err); ok {
		switch ss {
		case StateServiceDown:
			return "service not running"
		case StateLoading:
			return "loading"
		}
	}
	return err.Error()
}

// Set changes one setting, given by its config key, and has a running
// service apply it.
func (s *Settings) Set(key, value string) (Result, error) {
	if !settable[key] {
		return Result{}, fmt.Errorf("setting %q cannot be changed here", key)
	}
	if name, ok := needsCleanupLLM[key]; ok {
		on, _ := strconv.ParseBool(value)
		c, err := config.Load(s.path)
		if err != nil {
			return Result{}, err
		}
		if on && !c.CleanupLLM {
			return Result{}, fmt.Errorf("%s needs Cleanup with the LLM on; turn Cleanup on first", name)
		}
	}
	if err := config.Set(s.path, key, value); err != nil {
		return Result{}, err
	}
	applied, err := s.reload()
	if err != nil {
		return Result{}, err
	}
	switch {
	case !applied:
		return Result{Note: "Saved; it applies when the service starts"}, nil
	case key == "device":
		return Result{Applied: true, Note: "Saved; the microphone changes after a restart: systemctl --user restart dictationd"}, nil
	}
	return Result{Applied: true}, nil
}

// reload asks the service to apply the config file; a service that is not
// running is not an error.
func (s *Settings) reload() (bool, error) {
	if s.svc == nil {
		return false, nil
	}
	err := s.svc.ReloadConfig()
	// Down, or still loading (it has nothing to reload into yet): the
	// file is saved either way, so that is not an error.
	if st, ok := state(err); ok && (st == StateServiceDown || st == StateLoading) {
		return false, nil
	}
	return err == nil, err
}

// SetHotkey changes the extension's hotkey; the extension rebinds it at
// once.
func (s *Settings) SetHotkey(accel string) error {
	accel = strings.TrimSpace(accel)
	if accel == "" {
		return errors.New("the hotkey can't be empty")
	}
	if s.hotkey == nil {
		return errors.New("the GNOME Shell extension is not installed")
	}
	return s.hotkey.Set(accel)
}

func isStreaming(m models.Model) bool { return stt.Streaming(m.Kind) }

// Models lists the speech models with their install and download state.
func (s *Settings) Models() ([]Model, error) {
	c, err := config.Load(s.path)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Model
	for _, m := range models.SpeechModels() {
		mm := Model{
			ID: m.ID, Name: m.Name, Size: m.Size, Installed: dictation.Ready(s.store, m),
			Streaming: isStreaming(m), Selected: m.ID == c.Model,
		}
		if d := s.downloads[m.ID]; d != nil {
			mm.Downloading, mm.Done, mm.Total, mm.Error = d.running, d.done, d.total, d.err
		}
		out = append(out, mm)
	}
	return out, nil
}

func speechModel(id string) (models.Model, error) {
	m, ok := models.Lookup(id)
	if !ok || m.Kind == models.KindVAD || m.Kind == models.KindCleanupLLM {
		return models.Model{}, fmt.Errorf("unknown speech model %q", id)
	}
	return m, nil
}

// Download starts downloading a model (and the VAD, if it needs one and it
// is missing); Models reports the progress.
func (s *Settings) Download(id string) error {
	m, err := speechModel(id)
	if err != nil {
		return err
	}
	return s.download(m)
}

func (s *Settings) download(m models.Model) error {
	id := m.ID
	s.mu.Lock()
	defer s.mu.Unlock()
	if d := s.downloads[id]; d != nil && d.running {
		return fmt.Errorf("%s is already downloading", id)
	}
	d := &download{running: true, total: m.Size}
	s.downloads[id] = d
	go func() {
		progress := func(done, total int64) {
			s.mu.Lock()
			d.done = done
			if total > 0 {
				d.total = total
			}
			s.mu.Unlock()
		}
		err := s.pull(context.Background(), m, progress)
		if err == nil && m.Kind != models.KindCleanupLLM && !isStreaming(m) && !s.store.Installed(models.SileroVAD) {
			err = s.pull(context.Background(), models.SileroVAD, func(int64, int64) {})
		}
		s.mu.Lock()
		d.running = false
		if err != nil {
			d.err = err.Error()
		}
		s.mu.Unlock()
	}()
	return nil
}

// Delete removes a downloaded model; the selected one is kept.
func (s *Settings) Delete(id string) error {
	m, err := speechModel(id)
	if err != nil {
		return err
	}
	c, err := config.Load(s.path)
	if err != nil {
		return err
	}
	if c.Model == id {
		return errors.New("this is the model in use; select another one first")
	}
	s.mu.Lock()
	busy := s.downloads[id] != nil && s.downloads[id].running
	s.mu.Unlock()
	if busy {
		return fmt.Errorf("%s is downloading", id)
	}
	return s.store.Remove(m)
}

// Use selects a speech model. A running service switches to it (and saves
// the choice); otherwise it is saved for the next start.
func (s *Settings) Use(id string) error {
	m, err := speechModel(id)
	if err != nil {
		return err
	}
	if !dictation.Ready(s.store, m) {
		return fmt.Errorf("%s is not downloaded", id)
	}
	if s.svc != nil {
		err := s.svc.UseModel(id)
		if st, ok := state(err); !ok || st != StateServiceDown {
			return err
		}
	}
	return config.SetModel(s.path, id)
}

// ExtensionHotkey is the extension's hotkey setting, read and written
// with gsettings. The extension's schema is not installed system-wide, so
// SchemaDir names the extension's schemas directory.
type ExtensionHotkey struct {
	SchemaDir string
}

const (
	hotkeySchema = "org.gnome.shell.extensions.dictation"
	hotkeyKey    = "hotkey"
)

func (h ExtensionHotkey) gsettings(args ...string) (string, error) {
	out, err := exec.Command("gsettings", append([]string{"--schemadir", h.SchemaDir}, args...)...).Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) && len(ee.Stderr) > 0 {
			return "", fmt.Errorf("gsettings: %s", strings.TrimSpace(string(ee.Stderr)))
		}
		return "", fmt.Errorf("gsettings: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

// Get returns the first hotkey accelerator.
func (h ExtensionHotkey) Get() (string, error) {
	out, err := h.gsettings("get", hotkeySchema, hotkeyKey)
	if err != nil {
		return "", err
	}
	// out is a GVariant string array such as ['<Super>z'] or @as [].
	out = strings.TrimPrefix(out, "@as ")
	out = strings.Trim(out, "[]")
	first, _, _ := strings.Cut(out, ",")
	return strings.Trim(strings.TrimSpace(first), `'"`), nil
}

// Set replaces the hotkey with accel.
func (h ExtensionHotkey) Set(accel string) error {
	if strings.ContainsAny(accel, `'"\[],`) {
		return fmt.Errorf("invalid hotkey %q", accel)
	}
	_, err := h.gsettings("set", hotkeySchema, hotkeyKey, "['"+accel+"']")
	return err
}
