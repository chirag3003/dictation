// Package config loads ~/.config/dictation/config.toml.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/BurntSushi/toml"

	"github.com/chirag3003/dictation/internal/models"
)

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
}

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
func Load(path string) (Config, error) {
	c := Default()
	_, err := toml.DecodeFile(path, &c)
	if errors.Is(err, fs.ErrNotExist) {
		return c, nil
	}
	return c, err
}

var modelLine = regexp.MustCompile(`^\s*model\s*=`)

// SetModel persists the selected speech model in the config file at path,
// keeping every other line (and comment) as it is.
func SetModel(path, id string) error {
	b, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	line := fmt.Sprintf("model = %q", id)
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
		if modelLine.MatchString(l) {
			lines[i] = line
			done = true
			break
		}
	}
	if !done {
		lines = append(lines[:insertAt], append([]string{line}, lines[insertAt:]...)...)
	}
	out := strings.Join(lines, "\n") + "\n"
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
