package hub

import (
	"errors"
	"strings"
	"testing"

	"github.com/godbus/dbus/v5"

	"github.com/chirag3003/dictation/internal/dbusapi"
	"github.com/chirag3003/dictation/internal/provider"
)

// fakeProviderService is the service's Provider methods in memory. Keys
// go in and are only ever compared, as the service does.
type fakeProviderService struct {
	ps      []provider.Provider
	keys    map[string]string
	goodKey string
	err     error // returned by every call when set
}

func (f *fakeProviderService) check(key string) string {
	if key != f.goodKey {
		return "the Provider answered 401: Incorrect API key provided"
	}
	return ""
}

func (f *fakeProviderService) Providers() ([]provider.Provider, error) { return f.ps, f.err }

func (f *fakeProviderService) AddProvider(preset provider.PresetID, name, baseURL, key string) (string, string, error) {
	if f.err != nil {
		return "", "", f.err
	}
	p, err := provider.New(preset, name, baseURL)
	if err != nil {
		return "", "", err
	}
	f.ps = append(f.ps, p)
	f.keys[p.ID] = key
	return p.ID, f.check(key), nil
}

func (f *fakeProviderService) ReplaceProviderKey(id, key string) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	f.keys[id] = key
	return f.check(key), nil
}

func (f *fakeProviderService) RemoveProvider(id string) error {
	if f.err != nil {
		return f.err
	}
	for i, p := range f.ps {
		if p.ID == id {
			f.ps = append(f.ps[:i], f.ps[i+1:]...)
		}
	}
	delete(f.keys, id)
	return nil
}

func (f *fakeProviderService) TestProvider(id string) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	return f.check(f.keys[id]), nil
}

func (f *fakeProviderService) ProviderModels(id string, stage provider.Stage) ([]string, error) {
	return []string{"m-" + string(stage)}, f.err
}

func newProviders() (*Providers, *fakeProviderService) {
	f := &fakeProviderService{keys: map[string]string{}, goodKey: "good"}
	return NewProviders(f), f
}

func TestProvidersPageOnAFreshInstall(t *testing.T) {
	p, _ := newProviders()
	pg, err := p.Page()
	if err != nil || len(pg.Providers) != 0 || pg.Providers == nil || len(pg.Presets) != 5 {
		t.Fatalf("Page = %+v, %v", pg, err)
	}
	if pg.Presets[4].ID != "custom" || !pg.Presets[4].NeedsURL || pg.Presets[0].NeedsURL {
		t.Fatalf("presets = %+v", pg.Presets)
	}
}

func TestAddProviderReportsTheKeyCheck(t *testing.T) {
	p, f := newProviders()
	r, err := p.Add("groq", "Groq", "", "good")
	if err != nil || r.Warning != "" || r.ID == "" || !strings.Contains(r.Note, "works") {
		t.Fatalf("Add = %+v, %v", r, err)
	}
	r, err = p.Add("openai", "Work", "", "bad")
	if err != nil || !strings.Contains(r.Warning, "Incorrect API key") || len(f.ps) != 2 {
		t.Fatalf("Add with a bad key = %+v, %v", r, err)
	}
	pg, _ := p.Page()
	if len(pg.Providers) != 2 || pg.Providers[0].PresetName != "Groq" || pg.Providers[1].Name != "Work" {
		t.Fatalf("Providers = %+v", pg.Providers)
	}
}

func TestProviderTestReplaceRemove(t *testing.T) {
	p, f := newProviders()
	r, _ := p.Add("openai", "O", "", "bad")
	if t1, _ := p.Test(r.ID); t1.Warning == "" {
		t.Fatal("Test with bad key has no warning")
	}
	if r2, err := p.ReplaceKey(r.ID, "good"); err != nil || r2.Warning != "" {
		t.Fatalf("ReplaceKey = %+v, %v", r2, err)
	}
	if err := p.Remove(r.ID); err != nil || len(f.ps) != 0 || len(f.keys) != 0 {
		t.Fatalf("Remove = %v", err)
	}
}

func TestProvidersExplainErrors(t *testing.T) {
	p, f := newProviders()
	f.err = &wrappedErr{"no desktop keyring is available to store the key safely", dbusapi.ErrNoKeyring}
	if _, err := p.Add("openai", "O", "", "k"); err == nil || !strings.Contains(err.Error(), "keyring") {
		t.Fatalf("Add without keyring = %v", err)
	}
	f.err = dbus.Error{Name: "org.freedesktop.DBus.Error.ServiceUnknown"}
	if _, err := p.Page(); err == nil || !strings.Contains(err.Error(), "service") {
		t.Fatalf("Page with the service down = %v", err)
	}
	if _, err := (NewProviders(nil)).Page(); err == nil {
		t.Fatal("Page without a bus succeeded")
	}
}

func TestProviderModels(t *testing.T) {
	p, _ := newProviders()
	ms, err := p.Models("x", "speech")
	if err != nil || len(ms) != 1 || ms[0] != "m-speech" {
		t.Fatalf("Models = %v, %v", ms, err)
	}
	if _, err := p.Models("x", "nonsense"); err == nil {
		t.Fatal("unknown stage accepted")
	}
}

type wrappedErr struct {
	msg string
	err error
}

func (w *wrappedErr) Error() string { return w.msg }
func (w *wrappedErr) Unwrap() error { return w.err }

var _ = errors.Is
