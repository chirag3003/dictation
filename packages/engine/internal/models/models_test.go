package models_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/chirag3003/dictation/internal/models"
)

const tinySHA256 = "bd5989879e7d38e130d69c54661460e86b715749d09d0efcc4a28b2ef7891ff9"

func serveFixture(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.FileServer(http.Dir("testdata")))
	t.Cleanup(srv.Close)
	return srv
}

func tinyModel(srv *httptest.Server, sha string) models.Model {
	return models.Model{
		ID:     "tiny",
		URL:    srv.URL + "/tiny-model.tar.bz2",
		SHA256: sha,
		Dir:    "tiny-model",
	}
}

func TestPullInstallsVerifiedModel(t *testing.T) {
	srv := serveFixture(t)
	store := models.Store{Root: t.TempDir()}
	m := tinyModel(srv, tinySHA256)

	if store.Installed(m) {
		t.Fatal("model reported installed before pull")
	}
	if err := store.Pull(context.Background(), m, nil); err != nil {
		t.Fatalf("Pull: %v", err)
	}
	if !store.Installed(m) {
		t.Fatal("model not reported installed after pull")
	}
	got, err := os.ReadFile(filepath.Join(store.Path(m), "tokens.txt"))
	if err != nil {
		t.Fatalf("reading extracted file: %v", err)
	}
	if string(got) != "hello\n" {
		t.Fatalf("tokens.txt = %q, want %q", got, "hello\n")
	}
}

func TestPullRejectsChecksumMismatch(t *testing.T) {
	srv := serveFixture(t)
	root := t.TempDir()
	store := models.Store{Root: root}
	m := tinyModel(srv, "0000000000000000000000000000000000000000000000000000000000000000")

	if err := store.Pull(context.Background(), m, nil); err == nil {
		t.Fatal("Pull succeeded despite checksum mismatch")
	}
	if store.Installed(m) {
		t.Fatal("model installed despite checksum mismatch")
	}
	entries, _ := os.ReadDir(root)
	if len(entries) != 0 {
		t.Fatalf("leftover files after failed pull: %v", entries)
	}
}

func TestPullReportsProgress(t *testing.T) {
	srv := serveFixture(t)
	store := models.Store{Root: t.TempDir()}
	var last, total int64
	err := store.Pull(context.Background(), tinyModel(srv, tinySHA256), func(done, tot int64) {
		last, total = done, tot
	})
	if err != nil {
		t.Fatalf("Pull: %v", err)
	}
	fi, _ := os.Stat("testdata/tiny-model.tar.bz2")
	if last != fi.Size() || total != fi.Size() {
		t.Fatalf("final progress = %d/%d, want %d/%d", last, total, fi.Size(), fi.Size())
	}
}

func TestRemoveDeletesInstalledModel(t *testing.T) {
	srv := serveFixture(t)
	store := models.Store{Root: t.TempDir()}
	m := tinyModel(srv, tinySHA256)
	if err := store.Pull(context.Background(), m, nil); err != nil {
		t.Fatalf("Pull: %v", err)
	}
	if err := store.Remove(m); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if store.Installed(m) {
		t.Fatal("model still installed after Remove")
	}
}

func TestPullInstallsSingleFileModel(t *testing.T) {
	body := []byte("onnx bytes")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(body) }))
	t.Cleanup(srv.Close)
	store := models.Store{Root: t.TempDir()}
	m := models.Model{
		ID:   "vad",
		URL:  srv.URL + "/vad.onnx",
		Dir:  "vad",
		File: "vad.onnx",
	}
	m.SHA256 = sha256Hex(body)
	if err := store.Pull(context.Background(), m, nil); err != nil {
		t.Fatalf("Pull: %v", err)
	}
	if !store.Installed(m) {
		t.Fatal("single-file model not installed")
	}
	got, err := os.ReadFile(store.FilePath(m))
	if err != nil || string(got) != string(body) {
		t.Fatalf("installed file = %q, %v", got, err)
	}
	if err := store.Remove(m); err != nil || store.Installed(m) {
		t.Fatalf("Remove: %v, installed=%v", err, store.Installed(m))
	}
}

func TestCatalogueModelsHaveKindsAndChecksums(t *testing.T) {
	seen := map[string]bool{}
	for _, m := range models.Catalogue {
		if seen[m.ID] {
			t.Errorf("duplicate id %s", m.ID)
		}
		seen[m.ID] = true
		if m.Kind == "" || len(m.SHA256) != 64 || m.Dir == "" {
			t.Errorf("%s: incomplete entry %+v", m.ID, m)
		}
	}
	for _, id := range []string{models.NemotronEN.ID, models.SileroVAD.ID} {
		if _, ok := models.Lookup(id); !ok {
			t.Errorf("%s missing from catalogue", id)
		}
	}
	if len(models.SpeechModels()) < 5 {
		t.Errorf("SpeechModels = %d, want Nemotron, Parakeet Unified, TDT v2, ultra, Moonshine", len(models.SpeechModels()))
	}
	for _, m := range models.SpeechModels() {
		if m.Kind == models.KindVAD {
			t.Errorf("SpeechModels lists the VAD %s", m.ID)
		}
	}
}

func sha256Hex(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func TestCleanupModelsListGGUFsWithVRAMAndBudget(t *testing.T) {
	cm := models.CleanupModels()
	if len(cm) != 5 {
		t.Fatalf("CleanupModels = %d, want 5", len(cm))
	}
	for _, m := range cm {
		if m.Kind != models.KindCleanupLLM || m.File == "" || m.VRAM <= 0 {
			t.Errorf("%s: bad cleanup entry %+v", m.ID, m)
		}
		overBudget := m.VRAM > models.CleanupVRAMBudget
		if overBudget != m.OptIn {
			t.Errorf("%s: VRAM %d vs 3 GB budget but OptIn=%v", m.ID, m.VRAM, m.OptIn)
		}
	}
	if !cm[len(cm)-1].OptIn || cm[0].OptIn {
		t.Errorf("want smallest first and Qwen3.5 9B last as opt-in")
	}
	for _, m := range models.SpeechModels() {
		if m.Kind == models.KindCleanupLLM {
			t.Errorf("SpeechModels lists cleanup model %s", m.ID)
		}
	}
}
