package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/chirag3003/dictation/internal/models"
	"github.com/chirag3003/dictation/internal/stt"
)

func TestSarvamSpeechDownloadsTheVADWhenMissing(t *testing.T) {
	store := models.Store{Root: t.TempDir()}
	var pulled []string
	var loaded string
	s := speechStage{
		store: store,
		pull: func(_ context.Context, m models.Model) error {
			pulled = append(pulled, m.ID)
			os.MkdirAll(store.Path(m), 0o755)
			return os.WriteFile(store.FilePath(m), []byte("vad"), 0o644)
		},
		loadVAD: func(path string) (func() stt.VAD, error) {
			loaded = path
			return func() stt.VAD { return nil }, nil
		},
	}
	if _, err := s.vad(); err != nil {
		t.Fatal(err)
	}
	if len(pulled) != 1 || pulled[0] != models.SileroVAD.ID {
		t.Fatalf("pulled %v", pulled)
	}
	if loaded != filepath.Join(store.Root, "silero-vad", "silero_vad.onnx") {
		t.Fatalf("loaded %s", loaded)
	}
	if _, err := s.vad(); err != nil || len(pulled) != 1 {
		t.Fatalf("pulled again: %v, %v", pulled, err)
	}
}
