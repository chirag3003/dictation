// Package paths resolves the app's per-user configuration, data, state and
// cache directories across Linux (XDG) and Windows (%APPDATA% / %LOCALAPPDATA%).
package paths

import (
	"os"
	"path/filepath"
	"runtime"
)

func xdg(env, fallback string) string {
	if v := os.Getenv(env); v != "" {
		return v
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, fallback)
}

func configDir() string {
	if runtime.GOOS == "windows" {
		if v := os.Getenv("APPDATA"); v != "" {
			return filepath.Join(v, "dictation")
		}
		if d, err := os.UserConfigDir(); err == nil && d != "" {
			return filepath.Join(d, "dictation")
		}
	}
	return filepath.Join(xdg("XDG_CONFIG_HOME", ".config"), "dictation")
}

func localDataDir(xdgEnv, xdgFallback string) string {
	if runtime.GOOS == "windows" {
		if v := os.Getenv("LOCALAPPDATA"); v != "" {
			return filepath.Join(v, "dictation")
		}
		if d, err := os.UserCacheDir(); err == nil && d != "" {
			return filepath.Join(d, "dictation")
		}
	}
	return filepath.Join(xdg(xdgEnv, xdgFallback), "dictation")
}

// ConfigFile is ~/.config/dictation/config.toml on Linux and
// %APPDATA%\dictation\config.toml on Windows.
func ConfigFile() string {
	return filepath.Join(configDir(), "config.toml")
}

// StylesFile is the Styles' file, next to the config file.
func StylesFile() string {
	return filepath.Join(filepath.Dir(ConfigFile()), "styles.toml")
}

// ModelsDir is ~/.local/share/dictation/models on Linux and
// %LOCALAPPDATA%\dictation\models on Windows.
func ModelsDir() string {
	return filepath.Join(localDataDir("XDG_DATA_HOME", ".local/share"), "models")
}

// HistoryFile is ~/.local/share/dictation/history.db on Linux and
// %LOCALAPPDATA%\dictation\history.db on Windows.
func HistoryFile() string {
	return filepath.Join(localDataDir("XDG_DATA_HOME", ".local/share"), "history.db")
}

// DictionaryFile is ~/.config/dictation/dictionary.txt on Linux and
// %APPDATA%\dictation\dictionary.txt on Windows.
func DictionaryFile() string {
	return filepath.Join(configDir(), "dictionary.txt")
}

// RemoteDesktopTokenFile is ~/.local/state/dictation/remote-desktop-token,
// the portal restore token for Insertion without the GNOME extension.
func RemoteDesktopTokenFile() string {
	return filepath.Join(localDataDir("XDG_STATE_HOME", ".local/state"), "remote-desktop-token")
}

// SetupDoneFile is ~/.local/state/dictation/setup-done on Linux and
// %LOCALAPPDATA%\dictation\setup-done on Windows.
func SetupDoneFile() string {
	return filepath.Join(localDataDir("XDG_STATE_HOME", ".local/state"), "setup-done")
}

// LlamaProbeFile is ~/.cache/dictation/llama-probe.json on Linux and
// %LOCALAPPDATA%\dictation\llama-probe.json on Windows.
func LlamaProbeFile() string {
	return filepath.Join(localDataDir("XDG_CACHE_HOME", ".cache"), "llama-probe.json")
}

// LlamaDir is where downloaded llama-server runtimes are stored on demand
// (%LOCALAPPDATA%\dictation\llama on Windows).
func LlamaDir() string {
	return filepath.Join(localDataDir("XDG_DATA_HOME", ".local/share"), "llama")
}

// SocketFile is the Unix domain socket used by non-Linux platforms to reach
// the background service (ADR 0009). Kept short to stay well under Windows'
// 108-byte AF_UNIX path limit.
func SocketFile() string {
	return filepath.Join(localDataDir("XDG_RUNTIME_DIR", ".local/state"), "d.sock")
}
