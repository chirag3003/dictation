package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chirag3003/dictation/internal/config"
	"github.com/chirag3003/dictation/internal/provider"
)

func TestFreshConfigHasNoProviders(t *testing.T) {
	c, err := config.Load(filepath.Join(t.TempDir(), "missing.toml"))
	if err != nil || len(c.Providers) != 0 {
		t.Fatalf("Providers = %v, %v", c.Providers, err)
	}
}

func TestSetProvidersRoundTripsAndKeepsOtherSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	os.WriteFile(path, []byte("# mine\nsounds = false\n"), 0o644)
	ps := []provider.Provider{
		{ID: "groq-1", Name: "Groq", Preset: provider.Groq, BaseURL: "https://api.groq.com/openai/v1", SpeechFormat: provider.FormatOpenAI},
		{ID: "custom-2", Name: "Ollama \"home\"", Preset: provider.Custom, BaseURL: "http://localhost:11434/v1", SpeechFormat: provider.FormatOpenAI},
	}
	if err := config.SetProviders(path, ps); err != nil {
		t.Fatal(err)
	}
	// Later top-level settings must stay top-level, not join a Provider.
	if err := config.Set(path, "num_threads", "2"); err != nil {
		t.Fatal(err)
	}
	if err := config.SetProviders(path, ps[1:]); err != nil {
		t.Fatal(err)
	}
	c, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Providers) != 1 || c.Providers[0] != ps[1] || c.Sounds || c.NumThreads != 2 {
		t.Fatalf("config = %+v", c)
	}
	b, _ := os.ReadFile(path)
	if !strings.Contains(string(b), "# mine") || strings.Count(string(b), "[[providers]]") != 1 {
		t.Fatalf("file = %s", b)
	}
	if err := config.SetProviders(path, nil); err != nil {
		t.Fatal(err)
	}
	if c, _ := config.Load(path); len(c.Providers) != 0 || c.NumThreads != 2 {
		t.Fatalf("after removing all: %+v", c)
	}
}

func TestProviderFileHasNoKeyField(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	config.SetProviders(path, []provider.Provider{{ID: "openai-1", Name: "O", Preset: provider.OpenAI, BaseURL: "https://api.openai.com/v1", SpeechFormat: provider.FormatOpenAI}})
	b, _ := os.ReadFile(path)
	if strings.Contains(strings.ToLower(string(b)), "key") {
		t.Fatalf("config mentions a key: %s", b)
	}
}

func TestProviderFileStore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	var s provider.ConfigStore = config.ProviderFile(path)
	p := provider.Provider{ID: "x", Name: "X", Preset: provider.Custom, BaseURL: "http://h/v1", SpeechFormat: provider.FormatOpenAI}
	if err := s.Save([]provider.Provider{p}); err != nil {
		t.Fatal(err)
	}
	ps, err := s.Load()
	if err != nil || len(ps) != 1 || ps[0] != p {
		t.Fatalf("Load = %v, %v", ps, err)
	}
}
