package paths_test

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/chirag3003/dictation/internal/paths"
)

func TestWindowsPathsUseAppDataAndLocalAppData(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows-specific path conventions")
	}
	roaming := t.TempDir()
	local := t.TempDir()
	t.Setenv("APPDATA", roaming)
	t.Setenv("LOCALAPPDATA", local)

	if got, want := paths.ConfigFile(), filepath.Join(roaming, "dictation", "config.toml"); got != want {
		t.Fatalf("ConfigFile = %q, want %q", got, want)
	}
	if got, want := paths.StylesFile(), filepath.Join(roaming, "dictation", "styles.toml"); got != want {
		t.Fatalf("StylesFile = %q, want %q", got, want)
	}
	if got, want := paths.DictionaryFile(), filepath.Join(roaming, "dictation", "dictionary.txt"); got != want {
		t.Fatalf("DictionaryFile = %q, want %q", got, want)
	}
	if got, want := paths.ModelsDir(), filepath.Join(local, "dictation", "models"); got != want {
		t.Fatalf("ModelsDir = %q, want %q", got, want)
	}
	if got, want := paths.HistoryFile(), filepath.Join(local, "dictation", "history.db"); got != want {
		t.Fatalf("HistoryFile = %q, want %q", got, want)
	}
	if got, want := paths.LlamaDir(), filepath.Join(local, "dictation", "llama"); got != want {
		t.Fatalf("LlamaDir = %q, want %q", got, want)
	}
	if got := paths.SocketFile(); !strings.HasPrefix(got, filepath.Join(local, "dictation")) || !strings.HasSuffix(got, "d.sock") {
		t.Fatalf("SocketFile = %q, unexpected path", got)
	}
}

