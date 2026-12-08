package llmserver_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/chirag3003/dictation/internal/llmserver"
)

func supply(t *testing.T, root, name, typ, online string) {
	t.Helper()
	d := filepath.Join(root, name)
	os.MkdirAll(d, 0o755)
	os.WriteFile(filepath.Join(d, "type"), []byte(typ+"\n"), 0o644)
	if online != "" {
		os.WriteFile(filepath.Join(d, "online"), []byte(online+"\n"), 0o644)
	}
}

func TestOnACPower(t *testing.T) {
	desktop := t.TempDir() // no supplies at all: a desktop, treat as AC
	if !llmserver.OnACPower(desktop) {
		t.Error("no power supplies should count as AC")
	}
	laptop := t.TempDir()
	supply(t, laptop, "BAT0", "Battery", "")
	supply(t, laptop, "AC", "Mains", "0")
	if llmserver.OnACPower(laptop) {
		t.Error("mains offline should be battery")
	}
	supply(t, laptop, "AC", "Mains", "1")
	if !llmserver.OnACPower(laptop) {
		t.Error("mains online should be AC")
	}
}
