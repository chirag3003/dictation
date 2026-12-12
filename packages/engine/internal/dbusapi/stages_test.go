package dbusapi_test

import (
	"errors"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/chirag3003/dictation/internal/config"
	"github.com/chirag3003/dictation/internal/dbusapi"
	"github.com/chirag3003/dictation/internal/dictation"
	"github.com/chirag3003/dictation/internal/keystore"
	"github.com/chirag3003/dictation/internal/provider"
	"github.com/chirag3003/dictation/internal/provider/providertest"
	"path/filepath"
)

func TestStageMethods(t *testing.T) {
	srv, c := serve(t, &fakeBackend{state: dictation.Idle})
	fake := providertest.New(t)
	keys := keystore.NewFake()
	cfg := filepath.Join(t.TempDir(), "config.toml")
	var reloads atomic.Int32
	srv.SetConfigReloader(func() error { reloads.Add(1); return nil })
	srv.SetProviders(&provider.Registry{Config: config.ProviderFile(cfg), Keys: keys,
		InUse: func(id string) string { cc, _ := config.Load(cfg); return cc.StageUsing(id) }})
	srv.SetStageConfig(cfg)
	id, _, err := c.AddProvider(provider.Custom, "Fake", fake.URL+"/v1", "k")
	if err != nil {
		t.Fatal(err)
	}

	st, err := c.Stage(provider.Cleanup)
	if err != nil || st.Stage.Mode != config.Local || len(st.Consented) != 0 {
		t.Fatalf("Stage on a fresh install = %+v, %v", st, err)
	}
	cloud := config.Stage{Mode: config.Cloud, Provider: id, Model: "m"}
	if err := c.SetStage(provider.Cleanup, cloud); !errors.Is(err, dbusapi.ErrNeedsConsent) {
		t.Fatalf("SetStage without consent = %v", err)
	}
	if err := c.GiveConsent(provider.Cleanup, id); err != nil {
		t.Fatal(err)
	}
	if err := c.SetStage(provider.Cleanup, config.Stage{Mode: config.Cloud, Provider: id}); err == nil {
		t.Fatal("SetStage without a model succeeded")
	}
	if err := c.SetStage(provider.Cleanup, cloud); err != nil {
		t.Fatal(err)
	}
	srv.SetCleanupStatus("ready (Fake · m)")
	st, _ = c.Stage(provider.Cleanup)
	if st.Stage != cloud || !slices.Contains(st.Consented, id) || st.Status != "ready (Fake · m)" || reloads.Load() == 0 {
		t.Fatalf("Stage = %+v (reloads %d)", st, reloads.Load())
	}
	if err := c.RemoveProvider(id); !errors.Is(err, dbusapi.ErrProviderInUse) || !strings.Contains(err.Error(), "Cleanup") {
		t.Fatalf("RemoveProvider in use = %v", err)
	}
	if err := c.SetStage(provider.Cleanup, config.Stage{Mode: config.Local, Provider: id, Model: "m"}); err != nil {
		t.Fatal(err)
	}
	if err := c.RemoveProvider(id); err != nil {
		t.Fatal(err)
	}
}

func TestCloudStageNeedsAKey(t *testing.T) {
	srv, c := serve(t, &fakeBackend{state: dictation.Idle})
	keys := keystore.NewFake()
	cfg := filepath.Join(t.TempDir(), "config.toml")
	config.SetProviders(cfg, []provider.Provider{{ID: "p-1", Name: "P", Preset: provider.Custom, BaseURL: "http://x"}})
	config.AddConsent(cfg, "p-1", provider.Speech)
	srv.SetProviders(&provider.Registry{Config: config.ProviderFile(cfg), Keys: keys})
	srv.SetStageConfig(cfg)
	err := c.SetStage(provider.Speech, config.Stage{Mode: config.Cloud, Provider: "p-1", Model: "w"})
	if err == nil || !strings.Contains(err.Error(), "key") {
		t.Fatalf("SetStage without a key = %v", err)
	}
}
