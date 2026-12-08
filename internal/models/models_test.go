package models_test

import (
	"context"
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
