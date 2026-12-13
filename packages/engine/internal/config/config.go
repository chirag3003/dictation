// Package config loads ~/.config/dictation/config.toml.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/BurntSushi/toml"

	"github.com/chirag3003/dictation/internal/llmserver"
	"github.com/chirag3003/dictation/internal/models"
	"github.com/chirag3003/dictation/internal/provider"
)

// DiscreteGPU reports whether a usable discrete GPU is present; it decides
// the defaults of cleanup_llm and formatting. Tests replace it.
var DiscreteGPU = func() bool {
	g := llmserver.DetectGPU()
	return g.NVIDIA || g.Vulkan
}

// Config holds user settings. Missing keys keep their defaults.
type Config struct {
	// Model is the catalogue ID of the speech model to load.
	Model string `toml:"model"`
	// NumThreads is the number of CPU threads for speech recognition.
	NumThreads int `toml:"num_threads"`
	// TrailingAudioMs is how much audio is still captured after stop, to
	// catch a word still being spoken.
	TrailingAudioMs int `toml:"trailing_audio_ms"`
	// WarmMicSeconds is how long the mic stays open after a Dictation.
	WarmMicSeconds int `toml:"warm_mic_seconds"`
	// TapThresholdMs separates a tap of the hotkey, which starts a
	// Hands-free Dictation, from a hold, which is Hold-to-talk.
	TapThresholdMs int `toml:"tap_threshold_ms"`
	// Device is the capture device name; empty means the default source.
	Device string `toml:"device"`
	// History turns saving completed Dictations on or off.
	History bool `toml:"history"`
	// HistoryDays is how many days History keeps entries; 0 keeps them
	// forever.
	HistoryDays int `toml:"history_days"`
	// Sounds turns the quiet start and stop sounds on or off.
	Sounds bool `toml:"sounds"`
	// Hotkey is the global Dictation hotkey on non-GNOME platforms (e.g.
	// "RightCtrl" or "<Ctrl><Alt>space" on Windows). On GNOME, the Shell
	// extension's GSettings key is used instead.
	Hotkey string `toml:"hotkey"`
	// RightCtrl turns on Right Ctrl mode: holding Right Ctrl alone is the
	// hotkey, read from keyboard input devices. Off by default, because
	// reading them needs the input group, which lets any program the user
	// runs read keystrokes.
	RightCtrl bool `toml:"right_ctrl"`
	// LiveTextInApp (experimental) shows Live text as greyed-out
	// provisional text inside the focused field, replaced by the final
	// text when the Dictation ends. Off by default: only apps with an
	// input-method focus show it, and some show it badly.
	LiveTextInApp bool `toml:"live_text_in_app"`
	// CleanupLLM turns on the optional LLM pass of Cleanup. When not set,
	// Load turns it on with a usable discrete GPU and off without one;
	// rules-only Cleanup always runs.
	CleanupLLM bool `toml:"cleanup_llm"`
	// CleanupModel is the catalogue ID of the Cleanup LLM.
	CleanupModel string `toml:"cleanup_model"`
	// LlamaDir holds the llama-server-{cuda,vulkan,cpu} builds; empty means
	// the directory of the dictationd executable.
	LlamaDir string `toml:"llama_dir"`
	// Formatting lets the Cleanup LLM give structure, such as a list, to
	// the final text. Moved into the Default Style (styles.toml): only read
	// once, to seed it when styles.toml does not exist yet.
	Formatting bool `toml:"formatting"`
	// CleanupRewrites lets the Cleanup LLM restructure sentences. Moved
	// into the Default Style's may rewrite switch: only read once, to seed
	// it when styles.toml does not exist yet.
	CleanupRewrites bool `toml:"cleanup_rewrites"`
	// CleanupIdleACMinutes is how long the Cleanup LLM may sit idle on AC
	// power before it is unloaded; 0 keeps it loaded (ADR 0002).
	CleanupIdleACMinutes int `toml:"cleanup_idle_ac_minutes"`
	// CleanupIdleBatteryMinutes is the same on battery; 0 keeps it loaded.
	CleanupIdleBatteryMinutes int `toml:"cleanup_idle_battery_minutes"`
	// Providers are the Providers the user set up in the Hub, without
	// their keys, which live only in the keyring (ADR 0007). Written by
	// SetProviders, never by Set.
	Providers []provider.Provider `toml:"providers"`

	// Each stage runs Local or in the Cloud on a Provider (ADR 0007); see
	// Stage and Effective. Mode is "local" (or empty) or "cloud".
	SpeechMode        string `toml:"speech_mode"`
	SpeechProvider    string `toml:"speech_provider"`
	SpeechCloudModel  string `toml:"speech_cloud_model"`
	CleanupMode       string `toml:"cleanup_mode"`
	CleanupProvider   string `toml:"cleanup_provider"`
	CleanupCloudModel string `toml:"cleanup_cloud_model"`
	// CloudConsent lists the one-time consents given, as
	// "<provider id>/<stage>". Written by AddConsent, never by Set.
	CloudConsent []string `toml:"cloud_consent"`
}

// IdlePolicy is the Cleanup LLM's residency policy (ADR 0002).
func (c Config) IdlePolicy() llmserver.Policy {
	return llmserver.Policy{
		ACIdle:      time.Duration(c.CleanupIdleACMinutes) * time.Minute,
		BatteryIdle: time.Duration(c.CleanupIdleBatteryMinutes) * time.Minute,
	}
}

// EffectiveFormatting is whether Formatting applies: it needs cleanup_llm,
// so a stored formatting = true without it has no effect.
func (c Config) EffectiveFormatting() bool { return c.Formatting && c.CleanupLLM }

// Default returns the built-in settings.
func Default() Config {
	return Config{
		Model:           models.NemotronEN.ID,
		NumThreads:      4,
		TrailingAudioMs: 100,
		WarmMicSeconds:  10,
		TapThresholdMs:  350,
		History:         true,
		HistoryDays:     30,
		Sounds:          true,
		CleanupModel:    models.DefaultCleanup.ID,

		CleanupIdleACMinutes:      int(llmserver.DefaultPolicy.ACIdle / time.Minute),
		CleanupIdleBatteryMinutes: int(llmserver.DefaultPolicy.BatteryIdle / time.Minute),
	}
}

// TrailingAudio is TrailingAudioMs as a duration.
func (c Config) TrailingAudio() time.Duration {
	return time.Duration(c.TrailingAudioMs) * time.Millisecond
}

// WarmMic is WarmMicSeconds as a duration.
func (c Config) WarmMic() time.Duration {
	return time.Duration(c.WarmMicSeconds) * time.Second
}

// TapThreshold is TapThresholdMs as a duration.
func (c Config) TapThreshold() time.Duration {
	return time.Duration(c.TapThresholdMs) * time.Millisecond
}

// HistoryRetention is HistoryDays as a duration; zero means forever.
func (c Config) HistoryRetention() time.Duration {
	return time.Duration(c.HistoryDays) * 24 * time.Hour
}

// Load reads path over the defaults. A missing file is not an error.
// cleanup_llm and formatting, when not set, default to on with a usable
// discrete GPU and off without one.
func Load(path string) (Config, error) {
	c := Default()
	md, err := toml.DecodeFile(path, &c)
	if errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	if !md.IsDefined("cleanup_llm") || !md.IsDefined("formatting") {
		// Cloud Cleanup needs no GPU (ADR 0007).
		gpu := c.Effective(provider.Cleanup).Mode == Cloud || DiscreteGPU()
		if !md.IsDefined("cleanup_llm") {
			c.CleanupLLM = gpu
		}
		if !md.IsDefined("formatting") {
			c.Formatting = gpu
		}
	}
	return c, err
}

// SetModel persists the selected speech model in the config file at path,
// keeping every other line (and comment) as it is.
func SetModel(path, id string) error {
	return Set(path, "model", id)
}

// Set persists one setting, given by its config key and written as on the
// command line (true, 5, USB Mic), in the config file at path, keeping
// every other line (and comment) as it is. Unknown keys and invalid
// values are refused and leave the file untouched.
func Set(path, key, value string) error {
	var f reflect.StructField
	t := reflect.TypeOf(Config{})
	for i := range t.NumField() {
		if t.Field(i).Tag.Get("toml") == key {
			f = t.Field(i)
		}
	}
	if f.Name == "" {
		return fmt.Errorf("unknown setting %q", key)
	}
	var line string
	switch f.Type.Kind() {
	case reflect.String:
		line = fmt.Sprintf("%s = %q", key, value)
	case reflect.Bool:
		v, err := strconv.ParseBool(value)
		if err != nil {
			return fmt.Errorf("%s: want true or false, got %q", key, value)
		}
		line = fmt.Sprintf("%s = %t", key, v)
	case reflect.Int:
		v, err := strconv.Atoi(value)
		if err != nil || v < 0 {
			return fmt.Errorf("%s: want a whole number of at least 0, got %q", key, value)
		}
		line = fmt.Sprintf("%s = %d", key, v)
	default:
		return fmt.Errorf("setting %q cannot be set", key)
	}
	if strings.HasSuffix(key, "_mode") && value != string(Local) && value != string(Cloud) {
		return fmt.Errorf("%s: want local or cloud, got %q", key, value)
	}
	return setLine(path, key, line, func(c Config) error {
		if st, ok := strings.CutSuffix(key, "_mode"); ok && value == string(Cloud) {
			return c.CloudReady(provider.Stage(st))
		}
		return nil
	})
}

// setLine writes line as the top-level setting key, if the resulting
// config passes check.
func setLine(path, key, line string, check func(Config) error) error {
	keyLine := regexp.MustCompile(`^\s*` + regexp.QuoteMeta(key) + `\s*=`)
	b, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	if len(b) == 0 {
		lines = nil
	}
	done := false
	insertAt := len(lines) // before the first table, so the key stays top-level
	for i, l := range lines {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "[") {
			insertAt = min(insertAt, i)
			break
		}
		if keyLine.MatchString(l) {
			lines[i] = line
			done = true
			break
		}
	}
	if !done {
		lines = append(lines[:insertAt], append([]string{line}, lines[insertAt:]...)...)
	}
	out := strings.Join(lines, "\n") + "\n"
	if check != nil {
		c := Default()
		if _, err := toml.Decode(out, &c); err != nil {
			return fmt.Errorf("updating %s: %w", path, err)
		}
		if err := check(c); err != nil {
			return err
		}
	}
	return write(path, out)
}

// write checks that out still parses, then replaces the file at path.
func write(path, out string) error {
	if _, err := toml.Decode(out, &Config{}); err != nil {
		return fmt.Errorf("updating %s: %w", path, err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(out), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
