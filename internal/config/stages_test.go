package config_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/chirag3003/dictation/internal/config"
	"github.com/chirag3003/dictation/internal/provider"
)

func withProvider(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.toml")
	ps := []provider.Provider{{ID: "groq-1", Name: "Groq", Preset: provider.Groq, BaseURL: "https://x/v1"}}
	if err := config.SetProviders(path, ps); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestStagesAreLocalOnAFreshInstall(t *testing.T) {
	c, _ := config.Load(filepath.Join(t.TempDir(), "missing.toml"))
	for _, st := range []provider.Stage{provider.Speech, provider.Cleanup} {
		if got := c.Effective(st); got.Mode != config.Local {
			t.Fatalf("%s = %+v", st, got)
		}
	}
}

func TestStageStaysLocalUntilProviderModelAndConsent(t *testing.T) {
	path := withProvider(t)
	cloud := config.Stage{Mode: config.Cloud, Provider: "groq-1", Model: "llama"}
	for _, bad := range []config.Stage{
		{Mode: config.Cloud, Provider: "groq-1"},
		{Mode: config.Cloud, Provider: "nope", Model: "llama"},
		cloud, // no consent yet
	} {
		if err := config.SetStage(path, provider.Cleanup, bad); err == nil {
			t.Fatalf("SetStage(%+v) accepted", bad)
		}
	}
	if c, _ := config.Load(path); c.Effective(provider.Cleanup).Mode != config.Local {
		t.Fatal("stage left Local")
	}
	if err := config.AddConsent(path, "groq-1", provider.Cleanup); err != nil {
		t.Fatal(err)
	}
	if err := config.SetStage(path, provider.Cleanup, cloud); err != nil {
		t.Fatal(err)
	}
	c, _ := config.Load(path)
	if got := c.Effective(provider.Cleanup); got != cloud {
		t.Fatalf("Effective = %+v", got)
	}
	if c.Effective(provider.Speech).Mode != config.Local {
		t.Fatal("consent for Cleanup moved Speech")
	}
	if !c.Consented("groq-1", provider.Cleanup) || c.Consented("groq-1", provider.Speech) {
		t.Fatal("consent is per Provider and stage")
	}
	if got := c.StageUsing("groq-1"); got != "the Cleanup model" {
		t.Fatalf("StageUsing = %q", got)
	}
}

func TestConfigSetSwitchesTheStageMode(t *testing.T) {
	path := withProvider(t)
	if err := config.Set(path, "cleanup_mode", "cloud"); err == nil || !strings.Contains(err.Error(), "Hub") {
		t.Fatalf("cloud without a Provider: %v", err)
	}
	if err := config.Set(path, "cleanup_mode", "sky"); err == nil {
		t.Fatal("bad mode accepted")
	}
	config.Set(path, "cleanup_provider", "groq-1")
	config.Set(path, "cleanup_cloud_model", "llama")
	config.AddConsent(path, "groq-1", provider.Cleanup)
	if err := config.Set(path, "cleanup_mode", "cloud"); err != nil {
		t.Fatal(err)
	}
	if c, _ := config.Load(path); c.Effective(provider.Cleanup).Mode != config.Cloud {
		t.Fatal("not Cloud")
	}
	if err := config.Set(path, "cleanup_mode", "local"); err != nil {
		t.Fatal(err)
	}
	if c, _ := config.Load(path); c.Effective(provider.Cleanup).Mode != config.Local {
		t.Fatal("not Local")
	}
}

func TestCloudCleanupTurnsOnTheLLMPassWithoutAGPU(t *testing.T) {
	defer func(f func() bool) { config.DiscreteGPU = f }(config.DiscreteGPU)
	config.DiscreteGPU = func() bool { return false }
	path := withProvider(t)
	config.AddConsent(path, "groq-1", provider.Cleanup)
	if err := config.SetStage(path, provider.Cleanup, config.Stage{Mode: config.Cloud, Provider: "groq-1", Model: "m"}); err != nil {
		t.Fatal(err)
	}
	c, _ := config.Load(path)
	if !c.CleanupLLM || !c.EffectiveFormatting() {
		t.Fatalf("CleanupLLM %v, Formatting %v", c.CleanupLLM, c.Formatting)
	}
}
