// Package paths resolves the app's XDG directories.
package paths

import (
	"os"
	"path/filepath"
)

func xdg(env, fallback string) string {
	if v := os.Getenv(env); v != "" {
		return v
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, fallback)
}

// ConfigFile is ~/.config/dictation/config.toml.
// StylesFile is the Styles' file, next to the config file.
func StylesFile() string {
	return filepath.Join(filepath.Dir(ConfigFile()), "styles.toml")
}

func ConfigFile() string {
	return filepath.Join(xdg("XDG_CONFIG_HOME", ".config"), "dictation", "config.toml")
}

// ModelsDir is ~/.local/share/dictation/models.
func ModelsDir() string {
	return filepath.Join(xdg("XDG_DATA_HOME", ".local/share"), "dictation", "models")
}

// HistoryFile is ~/.local/share/dictation/history.db.
func HistoryFile() string {
	return filepath.Join(xdg("XDG_DATA_HOME", ".local/share"), "dictation", "history.db")
}

// DictionaryFile is ~/.config/dictation/dictionary.txt, the Personal
// dictionary.
func DictionaryFile() string {
	return filepath.Join(xdg("XDG_CONFIG_HOME", ".config"), "dictation", "dictionary.txt")
}

// RemoteDesktopTokenFile is ~/.local/state/dictation/remote-desktop-token,
// the portal restore token for Insertion without the GNOME extension.
func RemoteDesktopTokenFile() string {
	return filepath.Join(xdg("XDG_STATE_HOME", ".local/state"), "dictation", "remote-desktop-token")
}

// SetupDoneFile is ~/.local/state/dictation/setup-done, present once the
// Hub's first-run setup was completed.
func SetupDoneFile() string {
	return filepath.Join(xdg("XDG_STATE_HOME", ".local/state"), "dictation", "setup-done")
}

// LlamaProbeFile is ~/.cache/dictation/llama-probe.json, what each
// llama-server build reported about its flags and devices.
func LlamaProbeFile() string {
	return filepath.Join(xdg("XDG_CACHE_HOME", ".cache"), "dictation", "llama-probe.json")
}
