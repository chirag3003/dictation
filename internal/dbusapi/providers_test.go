package dbusapi_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/chirag3003/dictation/internal/config"
	"github.com/chirag3003/dictation/internal/dbusapi"
	"github.com/chirag3003/dictation/internal/dictation"
	"github.com/chirag3003/dictation/internal/keystore"
	"github.com/chirag3003/dictation/internal/provider"
	"github.com/chirag3003/dictation/internal/provider/providertest"

	"os"
	"path/filepath"
)

func serveProviders(t *testing.T) (*dbusapi.Client, *providertest.Server, *keystore.Fake, string) {
	t.Helper()
	srv, c := serve(t, &fakeBackend{state: dictation.Idle})
	fake := providertest.New(t)
	fake.SetKey("good")
	fake.SetModels("gpt-4.1-nano", "whisper-1")
	keys := keystore.NewFake()
	cfg := filepath.Join(t.TempDir(), "config.toml")
	srv.SetProviders(&provider.Registry{Config: config.ProviderFile(cfg), Keys: keys})
	return c, fake, keys, cfg
}

func TestProviderMethods(t *testing.T) {
	c, fake, keys, cfg := serveProviders(t)

	if ps, err := c.Providers(); err != nil || len(ps) != 0 {
		t.Fatalf("Providers on a fresh install = %v, %v", ps, err)
	}
	id, check, err := c.AddProvider(provider.Custom, "Fake", fake.URL+"/v1", "good")
	if err != nil || check != "" || id == "" {
		t.Fatalf("AddProvider = %q, %q, %v", id, check, err)
	}
	ps, err := c.Providers()
	if err != nil || len(ps) != 1 || ps[0].ID != id || ps[0].Name != "Fake" || ps[0].BaseURL != fake.URL+"/v1" {
		t.Fatalf("Providers = %+v, %v", ps, err)
	}
	b, _ := os.ReadFile(cfg)
	if strings.Contains(string(b), "good") || keys.Keys()[id] != "good" {
		t.Fatalf("key in config or not in keyring: %s", b)
	}
	ms, err := c.ProviderModels(id, provider.Speech)
	if err != nil || !slices.Equal(ms, []string{"whisper-1"}) {
		t.Fatalf("ProviderModels = %v, %v", ms, err)
	}
	if check, err := c.ReplaceProviderKey(id, "bad"); err != nil || !strings.Contains(check, "Incorrect API key") {
		t.Fatalf("ReplaceProviderKey = %q, %v", check, err)
	}
	if check, err := c.TestProvider(id); err != nil || check == "" {
		t.Fatalf("TestProvider with bad key = %q, %v", check, err)
	}
	if err := c.RemoveProvider(id); err != nil {
		t.Fatal(err)
	}
	if len(keys.Keys()) != 0 {
		t.Fatal("key left in keyring")
	}
}

func TestAddProviderWithoutAKeyring(t *testing.T) {
	c, fake, keys, _ := serveProviders(t)
	keys.SetUnavailable(true)
	_, _, err := c.AddProvider(provider.Custom, "Fake", fake.URL+"/v1", "good")
	if !errors.Is(err, dbusapi.ErrNoKeyring) || !strings.Contains(err.Error(), "keyring") {
		t.Fatalf("AddProvider = %v", err)
	}
}

func TestProviderPresetsOverTheBus(t *testing.T) {
	c, _, _, _ := serveProviders(t)
	ps, err := c.ProviderPresets()
	if err != nil || len(ps) != 5 || ps[0].ID != provider.OpenAI || ps[0].Recommended[provider.Speech] == "" {
		t.Fatalf("ProviderPresets = %+v, %v", ps, err)
	}
}

func TestProviderMethodsWithoutARegistry(t *testing.T) {
	_, c := serve(t, &fakeBackend{state: dictation.Idle})
	if _, err := c.Providers(); err == nil {
		t.Fatal("Providers without a registry succeeded")
	}
}
