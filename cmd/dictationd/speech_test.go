package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chirag3003/dictation/internal/config"
	"github.com/chirag3003/dictation/internal/dictation"
	"github.com/chirag3003/dictation/internal/models"
	"github.com/chirag3003/dictation/internal/provider"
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

func TestChoosingSarvamSpeechDownloadsTheVADAndRetriesAFailedDownload(t *testing.T) {
	store := models.Store{Root: t.TempDir()}
	var statuses []string
	pulls := 0
	s := speechStage{
		store:  store,
		status: func(_ provider.Stage, st string) { statuses = append(statuses, st) },
		pull: func(context.Context, models.Model) error {
			pulls++
			return errors.New("no route to host")
		},
		loadVAD: func(string) (func() stt.VAD, error) { return func() stt.VAD { return nil }, nil },
	}
	c := config.Default()
	c.Providers = []provider.Provider{{ID: "sv", Name: "Sarvam", Preset: provider.Sarvam, SpeechFormat: provider.FormatSarvam}}
	c.SpeechMode, c.SpeechProvider, c.SpeechCloudModel = "cloud", "sv", "saaras:v3"
	c.CloudConsent = []string{"sv/speech"}
	sw := &dictation.Switcher{}
	if err := s.apply(c, sw); err == nil {
		t.Fatal("apply succeeded")
	}
	if pulls != 1 || !strings.Contains(statuses[len(statuses)-1], "voice-activity model") {
		t.Fatalf("pulls %d, status %v", pulls, statuses)
	}
	s.apply(c, sw)
	if pulls != 2 {
		t.Fatalf("not retried: %d pulls", pulls)
	}
}
