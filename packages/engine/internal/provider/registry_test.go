package provider_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/chirag3003/dictation/internal/keystore"
	"github.com/chirag3003/dictation/internal/provider"
	"github.com/chirag3003/dictation/internal/provider/providertest"
)

// memConfig is a ConfigStore in memory.
type memConfig struct{ ps []provider.Provider }

func (m *memConfig) Load() ([]provider.Provider, error) { return slices.Clone(m.ps), nil }
func (m *memConfig) Save(ps []provider.Provider) error  { m.ps = slices.Clone(ps); return nil }

func newRegistry(t *testing.T) (*provider.Registry, *providertest.Server, *keystore.Fake, *memConfig) {
	t.Helper()
	s := providertest.New(t)
	s.SetKey("good")
	s.SetModels("m1")
	keys := keystore.NewFake()
	cfg := &memConfig{}
	return &provider.Registry{Config: cfg, Keys: keys}, s, keys, cfg
}

var ctx = context.Background()

func TestAddSavesTheKeyInTheKeyringAndChecksIt(t *testing.T) {
	r, s, keys, cfg := newRegistry(t)
	p, checkErr, err := r.Add(ctx, provider.Custom, "Fake", s.URL+"/v1", "good")
	if err != nil || checkErr != nil {
		t.Fatalf("Add = %v, %v", checkErr, err)
	}
	if keys.Keys()[p.ID] != "good" || len(cfg.ps) != 1 || cfg.ps[0] != p {
		t.Fatalf("keys %v, config %v", keys.Keys(), cfg.ps)
	}
	if rs := s.Requests(); len(rs) != 1 || !strings.HasSuffix(rs[0].Path, "/models") {
		t.Fatalf("requests = %+v", rs)
	}
	list, _ := r.List()
	if len(list) != 1 || list[0] != p {
		t.Fatalf("List = %v", list)
	}
}

func TestAddWithAFailingCheckStillSavesTheKey(t *testing.T) {
	r, s, keys, cfg := newRegistry(t)
	p, checkErr, err := r.Add(ctx, provider.Custom, "Fake", s.URL+"/v1", "bad")
	if err != nil || !errors.Is(checkErr, provider.ErrRejectedKey) || !strings.Contains(checkErr.Error(), "Incorrect API key") {
		t.Fatalf("Add = %v, %v", checkErr, err)
	}
	if keys.Keys()[p.ID] != "bad" || len(cfg.ps) != 1 {
		t.Fatal("key or Provider not saved")
	}
}

func TestAddWithoutAKeyringIsRefused(t *testing.T) {
	r, s, keys, cfg := newRegistry(t)
	keys.SetUnavailable(true)
	_, _, err := r.Add(ctx, provider.Custom, "Fake", s.URL+"/v1", "good")
	if !errors.Is(err, keystore.ErrUnavailable) || len(cfg.ps) != 0 || len(s.Requests()) != 0 {
		t.Fatalf("Add = %v; config %v; requests %d", err, cfg.ps, len(s.Requests()))
	}
}

func TestAddRefusesABlankKey(t *testing.T) {
	r, s, _, cfg := newRegistry(t)
	if _, _, err := r.Add(ctx, provider.Custom, "Fake", s.URL+"/v1", "  "); err == nil || len(cfg.ps) != 0 {
		t.Fatalf("Add = %v", err)
	}
}

func TestReplaceKeyAndTest(t *testing.T) {
	r, s, keys, _ := newRegistry(t)
	p, _, _ := r.Add(ctx, provider.Custom, "Fake", s.URL+"/v1", "bad")
	if err := r.Test(ctx, p.ID); !errors.Is(err, provider.ErrRejectedKey) {
		t.Fatalf("Test with bad key = %v", err)
	}
	if checkErr, err := r.ReplaceKey(ctx, p.ID, "good"); err != nil || checkErr != nil {
		t.Fatalf("ReplaceKey = %v, %v", checkErr, err)
	}
	if keys.Keys()[p.ID] != "good" {
		t.Fatal("key not replaced")
	}
	if err := r.Test(ctx, p.ID); err != nil {
		t.Fatalf("Test = %v", err)
	}
	if _, err := r.ReplaceKey(ctx, "nope", "k"); !errors.Is(err, provider.ErrNotFound) {
		t.Fatalf("ReplaceKey of unknown = %v", err)
	}
}

func TestRemoveDeletesTheKey(t *testing.T) {
	r, s, keys, cfg := newRegistry(t)
	p, _, _ := r.Add(ctx, provider.Custom, "Fake", s.URL+"/v1", "good")
	q, _, _ := r.Add(ctx, provider.Custom, "Other", s.URL+"/v1", "good")
	if err := r.Remove(p.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok := keys.Keys()[p.ID]; ok || len(cfg.ps) != 1 || cfg.ps[0].ID != q.ID {
		t.Fatalf("keys %v, config %v", keys.Keys(), cfg.ps)
	}
	if err := r.Remove(p.ID); !errors.Is(err, provider.ErrNotFound) {
		t.Fatalf("second Remove = %v", err)
	}
}

func TestRemoveRefusesAProviderInUse(t *testing.T) {
	r, s, keys, cfg := newRegistry(t)
	p, _, _ := r.Add(ctx, provider.Custom, "Fake", s.URL+"/v1", "good")
	r.InUse = func(id string) string {
		if id == p.ID {
			return "the Speech model"
		}
		return ""
	}
	err := r.Remove(p.ID)
	if !errors.Is(err, provider.ErrInUse) || !strings.Contains(err.Error(), "the Speech model") {
		t.Fatalf("Remove = %v", err)
	}
	if keys.Keys()[p.ID] == "" || len(cfg.ps) != 1 {
		t.Fatal("Provider in use was removed")
	}
}

func TestRegistryListModels(t *testing.T) {
	r, s, _, _ := newRegistry(t)
	p, _, _ := r.Add(ctx, provider.Custom, "Fake", s.URL+"/v1", "good")
	ms, err := r.ListModels(ctx, p.ID, provider.Cleanup)
	if err != nil || !slices.Equal(ms, []string{"m1"}) {
		t.Fatalf("ListModels = %v, %v", ms, err)
	}
	if rs := s.Requests(); rs[len(rs)-1].Key != "good" {
		t.Fatal("model list not fetched with the stored key")
	}
}

func TestEmptyRegistryMakesNoRequests(t *testing.T) {
	r, s, _, _ := newRegistry(t)
	if ps, err := r.List(); err != nil || len(ps) != 0 {
		t.Fatalf("List = %v, %v", ps, err)
	}
	if len(s.Requests()) != 0 {
		t.Fatal("listing Providers made a request")
	}
}
