package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chirag3003/dictation/internal/config"
	"github.com/chirag3003/dictation/internal/llmserver"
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

func TestSetWritesTypedValues(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte("# keep\nsounds = true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]string{"sounds": "false", "warm_mic_seconds": "5", "device": "USB Mic", "history_days": "0"} {
		if err := config.Set(path, k, v); err != nil {
			t.Fatalf("Set(%s): %v", k, err)
		}
	}
	c, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if c.Sounds || c.WarmMicSeconds != 5 || c.Device != "USB Mic" || c.HistoryDays != 0 {
		t.Fatalf("config = %+v", c)
	}
	b, _ := os.ReadFile(path)
	if !strings.Contains(string(b), "# keep") || strings.Count(string(b), "sounds") != 1 {
		t.Fatalf("file = %q", b)
	}
}

func TestSetRejectsUnknownKeysAndBadValues(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	for _, kv := range [][2]string{{"nope", "1"}, {"sounds", "maybe"}, {"warm_mic_seconds", "x"}, {"tap_threshold_ms", "-1"}} {
		if err := config.Set(path, kv[0], kv[1]); err == nil {
			t.Errorf("Set(%s, %s) succeeded", kv[0], kv[1])
		}
	}
	if _, err := os.Stat(path); err == nil {
		t.Fatal("file written for invalid settings")
	}
}

func TestRightCtrlIsOffByDefaultAndSettable(t *testing.T) {
	if config.Default().RightCtrl {
		t.Fatal("right_ctrl must be off by default")
	}
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := config.Set(path, "right_ctrl", "true"); err != nil {
		t.Fatal(err)
	}
	c, err := config.Load(path)
	if err != nil || !c.RightCtrl {
		t.Fatalf("Load = %+v, %v", c, err)
	}
}

func TestCleanupRewritesIsOffByDefaultEvenWithAGPUAndSettable(t *testing.T) {
	old := config.DiscreteGPU
	defer func() { config.DiscreteGPU = old }()
	config.DiscreteGPU = func() bool { return true }
	path := filepath.Join(t.TempDir(), "config.toml")
	if c, err := config.Load(path); err != nil || c.CleanupRewrites {
		t.Fatalf("cleanup_rewrites must be off by default: %+v, %v", c, err)
	}
	if err := config.Set(path, "cleanup_rewrites", "true"); err != nil {
		t.Fatal(err)
	}
	c, err := config.Load(path)
	if err != nil || !c.CleanupRewrites {
		t.Fatalf("Load = %+v, %v", c, err)
	}
}

func TestLiveTextInAppIsOffByDefaultAndSettable(t *testing.T) {
	if config.Default().LiveTextInApp {
		t.Fatal("live_text_in_app must be off by default")
	}
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := config.Set(path, "live_text_in_app", "true"); err != nil {
		t.Fatal(err)
	}
	c, err := config.Load(path)
	if err != nil || !c.LiveTextInApp {
		t.Fatalf("Load = %+v, %v", c, err)
	}
}

func TestLLMCleanupIsOffByDefaultWithQwen2BSelected(t *testing.T) {
	c := config.Default()
	if c.CleanupLLM {
		t.Fatal("cleanup_llm must be off by default")
	}
	if c.CleanupModel != "qwen3.5-2b-q4_k_m" { // 0.8B barely edits text
		t.Fatalf("cleanup_model = %q", c.CleanupModel)
	}
	path := filepath.Join(t.TempDir(), "config.toml")
	for k, v := range map[string]string{"cleanup_llm": "true", "cleanup_model": "gemma-4-e2b", "llama_dir": "/opt/llama"} {
		if err := config.Set(path, k, v); err != nil {
			t.Fatal(err)
		}
	}
	c, err := config.Load(path)
	if err != nil || !c.CleanupLLM || c.CleanupModel != "gemma-4-e2b" || c.LlamaDir != "/opt/llama" {
		t.Fatalf("Load = %+v, %v", c, err)
	}
}

func TestFormattingIsOffByDefault(t *testing.T) {
	if config.Default().Formatting {
		t.Fatal("formatting must be off by default")
	}
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := config.Set(path, "formatting", "true"); err != nil {
		t.Fatal(err)
	}
	c, err := config.Load(path)
	if err != nil || !c.Formatting {
		t.Fatalf("Load = %+v, %v", c, err)
	}
}

func TestCleanupDefaultsFollowDiscreteGPU(t *testing.T) {
	old := config.DiscreteGPU
	defer func() { config.DiscreteGPU = old }()
	path := filepath.Join(t.TempDir(), "config.toml")
	for _, gpu := range []bool{true, false} {
		config.DiscreteGPU = func() bool { return gpu }
		c, err := config.Load(path)
		if err != nil || c.CleanupLLM != gpu || c.Formatting != gpu {
			t.Fatalf("gpu %v: got cleanup %v formatting %v, %v", gpu, c.CleanupLLM, c.Formatting, err)
		}
	}
	config.DiscreteGPU = func() bool { return true }
	if err := config.Set(path, "cleanup_llm", "false"); err != nil {
		t.Fatal(err)
	}
	if c, _ := config.Load(path); c.CleanupLLM || !c.Formatting {
		t.Fatalf("explicit setting not kept: %+v", c)
	}
}

func TestIdlePolicyDefaultsToADR0002AndIsConfigurable(t *testing.T) {
	if got := config.Default().IdlePolicy(); got != llmserver.DefaultPolicy {
		t.Fatalf("default IdlePolicy = %+v; want %+v", got, llmserver.DefaultPolicy)
	}
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := config.Set(path, "cleanup_idle_ac_minutes", "30"); err != nil {
		t.Fatal(err)
	}
	if err := config.Set(path, "cleanup_idle_battery_minutes", "2"); err != nil {
		t.Fatal(err)
	}
	c, err := config.Load(path)
	want := llmserver.Policy{ACIdle: 30 * time.Minute, BatteryIdle: 2 * time.Minute}
	if err != nil || c.IdlePolicy() != want {
		t.Fatalf("IdlePolicy = %+v, %v; want %+v", c.IdlePolicy(), err, want)
	}
}

func TestEffectiveFormattingNeedsCleanupLLM(t *testing.T) {
	for _, c := range []struct{ llm, fmt, want bool }{
		{true, true, true}, {false, true, false}, {true, false, false},
	} {
		got := config.Config{CleanupLLM: c.llm, Formatting: c.fmt}.EffectiveFormatting()
		if got != c.want {
			t.Errorf("cleanup_llm %v formatting %v: EffectiveFormatting = %v", c.llm, c.fmt, got)
		}
	}
}
