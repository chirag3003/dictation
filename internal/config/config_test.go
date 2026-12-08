package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chirag3003/dictation/internal/config"
)

func TestSetModelCreatesTheFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "config.toml")
	if err := config.SetModel(path, "moonshine-v2-base-en"); err != nil {
		t.Fatal(err)
	}
	c, err := config.Load(path)
	if err != nil || c.Model != "moonshine-v2-base-en" {
		t.Fatalf("Model = %q, %v", c.Model, err)
	}
}

func TestSetModelKeepsOtherSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	orig := "# my settings\nnum_threads = 2\nmodel = \"old\"\nsounds = false\n"
	if err := os.WriteFile(path, []byte(orig), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := config.SetModel(path, "new"); err != nil {
		t.Fatal(err)
	}
	c, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if c.Model != "new" || c.NumThreads != 2 || c.Sounds {
		t.Fatalf("config = %+v", c)
	}
	b, _ := os.ReadFile(path)
	if !strings.Contains(string(b), "# my settings") || strings.Count(string(b), "model") != 1 {
		t.Fatalf("file = %q", b)
	}
}

func TestSetModelPutsTheKeyBeforeAnyTable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte("history = true\n[extra]\nx = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := config.SetModel(path, "new"); err != nil {
		t.Fatal(err)
	}
	c, err := config.Load(path)
	if err != nil || c.Model != "new" {
		t.Fatalf("Model = %q, %v", c.Model, err)
	}
}
