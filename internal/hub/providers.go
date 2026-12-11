package hub

import (
	"errors"
	"fmt"

	"github.com/chirag3003/dictation/internal/provider"
)

// ProviderService is the part of the background service the Providers
// screen uses: in practice a *dbusapi.Client. Keys go in once and never
// come back.
type ProviderService interface {
	Providers() ([]provider.Provider, error)
	AddProvider(preset provider.PresetID, name, baseURL, key string) (id, check string, err error)
	ReplaceProviderKey(id, key string) (check string, err error)
	RemoveProvider(id string) error
	TestProvider(id string) (check string, err error)
	ProviderModels(id string, stage provider.Stage) ([]string, error)
}

// PresetInfo is a Provider preset as the frontend sees it.
type PresetInfo struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	BaseURL  string `json:"baseUrl"`
	NeedsURL bool   `json:"needsUrl"` // Custom: the user gives the base URL
	Speech   string `json:"speech"`   // recommended Speech model, "" for none
	Cleanup  string `json:"cleanup"`  // recommended Cleanup model, "" for none
}

// ProviderInfo is a Provider as the frontend sees it; it has no key.
type ProviderInfo struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Preset     string `json:"preset"`
	PresetName string `json:"presetName"`
	BaseURL    string `json:"baseUrl"`
}

// ProvidersPage is what the Providers screen shows.
type ProvidersPage struct {
	Presets   []PresetInfo   `json:"presets"`
	Providers []ProviderInfo `json:"providers"`
}

// KeyResult is the outcome of saving or testing a key. Warning holds the
// Provider's error when the key check failed; the key is saved anyway.
type KeyResult struct {
	ID      string `json:"id,omitempty"`
	Note    string `json:"note,omitempty"`
	Warning string `json:"warning,omitempty"`
}

// Providers backs the Providers screen.
type Providers struct {
	svc ProviderService
}

// NewProviders returns the screen's logic; svc is nil without a session
// bus.
func NewProviders(svc ProviderService) *Providers { return &Providers{svc: svc} }

func presetName(id provider.PresetID) string {
	if p, ok := provider.PresetByID(id); ok {
		return p.Name
	}
	return string(id)
}

func (p *Providers) service() (ProviderService, error) {
	if p.svc == nil {
		return nil, errors.New("the background service is unreachable: there is no session bus")
	}
	return p.svc, nil
}

// explain turns a service error into a sentence for the screen.
func explain(err error) error {
	if serviceDown(err) {
		return errors.New("the background service isn't running; start it to manage Providers")
	}
	return err
}

// Page lists the presets and the Providers set up so far.
func (p *Providers) Page() (ProvidersPage, error) {
	pg := ProvidersPage{Presets: []PresetInfo{}, Providers: []ProviderInfo{}}
	for _, pr := range provider.Presets() {
		pg.Presets = append(pg.Presets, PresetInfo{
			ID: string(pr.ID), Name: pr.Name, BaseURL: pr.BaseURL, NeedsURL: pr.ID == provider.Custom,
			Speech: pr.Recommended[provider.Speech], Cleanup: pr.Recommended[provider.Cleanup],
		})
	}
	svc, err := p.service()
	if err != nil {
		return pg, err
	}
	ps, err := svc.Providers()
	if err != nil {
		return pg, explain(err)
	}
	for _, x := range ps {
		pg.Providers = append(pg.Providers, ProviderInfo{ID: x.ID, Name: x.Name, Preset: string(x.Preset),
			PresetName: presetName(x.Preset), BaseURL: x.BaseURL})
	}
	return pg, nil
}

func keyResult(id, check string) KeyResult {
	if check != "" {
		return KeyResult{ID: id, Warning: "Key saved, but the check failed: " + check}
	}
	return KeyResult{ID: id, Note: "Key saved; it works"}
}

// Add sets up a Provider from a preset; baseURL is only for Custom.
func (p *Providers) Add(preset, name, baseURL, key string) (KeyResult, error) {
	svc, err := p.service()
	if err != nil {
		return KeyResult{}, err
	}
	id, check, err := svc.AddProvider(provider.PresetID(preset), name, baseURL, key)
	if err != nil {
		return KeyResult{}, explain(err)
	}
	return keyResult(id, check), nil
}

// ReplaceKey stores a new key for the Provider and checks it.
func (p *Providers) ReplaceKey(id, key string) (KeyResult, error) {
	svc, err := p.service()
	if err != nil {
		return KeyResult{}, err
	}
	check, err := svc.ReplaceProviderKey(id, key)
	if err != nil {
		return KeyResult{}, explain(err)
	}
	return keyResult(id, check), nil
}

// Test checks the Provider's stored key.
func (p *Providers) Test(id string) (KeyResult, error) {
	svc, err := p.service()
	if err != nil {
		return KeyResult{}, err
	}
	check, err := svc.TestProvider(id)
	if err != nil {
		return KeyResult{}, explain(err)
	}
	if check != "" {
		return KeyResult{ID: id, Warning: check}, nil
	}
	return KeyResult{ID: id, Note: "The key works"}, nil
}

// Remove deletes the Provider and its key.
func (p *Providers) Remove(id string) error {
	svc, err := p.service()
	if err != nil {
		return err
	}
	return explain(svc.RemoveProvider(id))
}

// Models lists a Provider's models for stage ("speech" or "cleanup").
func (p *Providers) Models(id, stage string) ([]string, error) {
	st := provider.Stage(stage)
	if st != provider.Speech && st != provider.Cleanup {
		return nil, fmt.Errorf("unknown stage %q", stage)
	}
	svc, err := p.service()
	if err != nil {
		return nil, err
	}
	ms, err := svc.ProviderModels(id, st)
	return ms, explain(err)
}
