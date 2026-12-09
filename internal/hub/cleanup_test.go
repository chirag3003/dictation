package hub

import (
	"context"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/chirag3003/dictation/internal/config"
	"github.com/chirag3003/dictation/internal/models"
)

func TestMain(m *testing.M) {
	config.DiscreteGPU = func() bool { return false } // never probe the machine
	os.Exit(m.Run())
}

func cleanupModel(t *testing.T, s *Settings, id string) CleanupModel {
	t.Helper()
	ms, err := s.CleanupModels()
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range ms {
		if m.ID == id {
			return m
		}
	}
	t.Fatalf("no cleanup model %s", id)
	return CleanupModel{}
}

func TestGetShowsCleanupSettings(t *testing.T) {
	s, path := newSettings(t, &fakeConfigService{})
	config.Set(path, "cleanup_llm", "true")
	v, err := s.Get()
	if err != nil || !v.CleanupLLM || v.Formatting || v.CleanupModel != models.DefaultCleanup.ID {
		t.Fatalf("got %+v, %v", v, err)
	}
}

func TestFormattingNeedsCleanup(t *testing.T) {
	f := &fakeConfigService{}
	s, path := newSettings(t, f)
	if _, err := s.Set("formatting", "true"); err == nil || !strings.Contains(err.Error(), "Cleanup") {
		t.Fatalf("want a Cleanup error, got %v", err)
	}
	if r, err := s.Set("cleanup_llm", "true"); err != nil || !r.Applied {
		t.Fatalf("got %+v, %v", r, err)
	}
	if _, err := s.Set("formatting", "true"); err != nil {
		t.Fatal(err)
	}
	if c, _ := config.Load(path); !c.CleanupLLM || !c.Formatting || f.reloads != 2 {
		t.Fatalf("config %+v reloads %d", c, f.reloads)
	}
	if _, err := s.Set("formatting", "false"); err != nil {
		t.Fatal(err)
	}
}

func TestRewritesNeedCleanupAndAreShown(t *testing.T) {
	f := &fakeConfigService{}
	s, path := newSettings(t, f)
	if _, err := s.Set("cleanup_rewrites", "true"); err == nil || !strings.Contains(err.Error(), "Cleanup") {
		t.Fatalf("want a Cleanup error, got %v", err)
	}
	if _, err := s.Set("cleanup_llm", "true"); err != nil {
		t.Fatal(err)
	}
	if v, err := s.Get(); err != nil || v.CleanupRewrites {
		t.Fatalf("rewrites must start off: %+v, %v", v, err)
	}
	if r, err := s.Set("cleanup_rewrites", "true"); err != nil || !r.Applied {
		t.Fatalf("got %+v, %v", r, err)
	}
	if v, err := s.Get(); err != nil || !v.CleanupRewrites || f.reloads != 2 {
		t.Fatalf("got %+v, %v; reloads %d", v, err, f.reloads)
	}
	if _, err := s.Set("cleanup_rewrites", "false"); err != nil {
		t.Fatal(err)
	}
	if c, _ := config.Load(path); c.CleanupRewrites {
		t.Fatal("cleanup_rewrites still on")
	}
}

func TestCleanupModelsShowVRAMSpeedAndBudget(t *testing.T) {
	s, _ := newSettings(t, nil)
	ms, err := s.CleanupModels()
	if err != nil || len(ms) != len(models.CleanupModels()) {
		t.Fatalf("got %d models, %v", len(ms), err)
	}
	small := cleanupModel(t, s, "qwen3.5-0.8b-q8_0")
	if small.Selected || small.OverBudget || small.VRAM != 1150<<20 || small.Speed != "fastest" || small.Installed {
		t.Fatalf("small %+v", small)
	}
	if def := cleanupModel(t, s, "qwen3.5-2b-q4_k_m"); !def.Selected || def.OverBudget {
		t.Fatalf("default %+v", def)
	}
	big := cleanupModel(t, s, "qwen3.5-9b-q4_k_m")
	if !big.OverBudget || big.Selected || big.Speed != "slow" {
		t.Fatalf("big %+v", big)
	}
}

func TestDownloadCleanupModelSkipsVAD(t *testing.T) {
	s, _ := newSettings(t, nil)
	var mu sync.Mutex
	var pulled []string
	s.pull = func(ctx context.Context, m models.Model, p models.Progress) error {
		mu.Lock()
		pulled = append(pulled, m.ID)
		mu.Unlock()
		install(t, s.store, m)
		return nil
	}
	id := "qwen3.5-2b-q4_k_m"
	if err := s.DownloadCleanup(id); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { m := cleanupModel(t, s, id); return !m.Downloading && m.Installed })
	mu.Lock()
	defer mu.Unlock()
	if len(pulled) != 1 || pulled[0] != id {
		t.Fatalf("pulled %v", pulled)
	}
	if err := s.DownloadCleanup(models.NemotronEN.ID); err == nil {
		t.Fatal("want error for a speech model")
	}
}

func TestUseCleanupModelSavesAndReloads(t *testing.T) {
	f := &fakeConfigService{}
	s, path := newSettings(t, f)
	id := "gemma-4-e2b-it-q4_k_m"
	if err := s.UseCleanup(id); err == nil {
		t.Fatal("want error for a model that is not downloaded")
	}
	m, _ := models.Lookup(id)
	install(t, s.store, m)
	if err := s.UseCleanup(id); err != nil {
		t.Fatal(err)
	}
	if c, _ := config.Load(path); c.CleanupModel != id || f.reloads != 1 {
		t.Fatalf("cleanup_model %q reloads %d", c.CleanupModel, f.reloads)
	}
	if !cleanupModel(t, s, id).Selected {
		t.Fatal("not selected")
	}
}

func TestDeleteCleanupModel(t *testing.T) {
	s, path := newSettings(t, nil)
	sel := models.DefaultCleanup
	install(t, s.store, sel)
	config.Set(path, "cleanup_llm", "true")
	if err := s.DeleteCleanup(sel.ID); err == nil {
		t.Fatal("want error deleting the Cleanup model in use")
	}
	config.Set(path, "cleanup_llm", "false")
	if err := s.DeleteCleanup(sel.ID); err != nil || s.store.Installed(sel) {
		t.Fatalf("delete: %v", err)
	}
}

func TestGetShowsCleanupStatus(t *testing.T) {
	s, path := newSettings(t, &fakeConfigService{status: "llama-server not installed"})
	config.Set(path, "cleanup_llm", "true")
	if v, err := s.Get(); err != nil || v.CleanupStatus != "llama-server not installed" {
		t.Fatalf("got %q, %v", v.CleanupStatus, err)
	}
	s, path = newSettings(t, nil)
	config.Set(path, "cleanup_llm", "true")
	if v, err := s.Get(); err != nil || v.CleanupStatus != "service not running" {
		t.Fatalf("no service: got %q, %v", v.CleanupStatus, err)
	}
}
