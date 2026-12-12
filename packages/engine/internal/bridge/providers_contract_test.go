package bridge

import (
	"context"
	"errors"
	"testing"

	"github.com/chirag3003/dictation/internal/hub"
)

// fixedProviders answers with a canned Providers page and key results.
type fixedProviders struct{}

func (fixedProviders) Page() (hub.ProvidersPage, error) {
	return hub.ProvidersPage{
		Presets: []hub.PresetInfo{
			{ID: "openai", Name: "OpenAI", BaseURL: "https://api.openai.com/v1", Speech: "gpt-live-transcribe", Cleanup: "gpt-4.1-nano"},
			{ID: "custom", Name: "Custom", NeedsURL: true},
		},
		Providers: []hub.ProviderInfo{
			{ID: "openai-1", Name: "OpenAI", Preset: "openai", PresetName: "OpenAI", BaseURL: "https://api.openai.com/v1"},
		},
	}, nil
}

func (fixedProviders) Add(string, string, string, string) (hub.KeyResult, error) {
	return hub.KeyResult{ID: "custom-1", Note: "Key saved; it works"}, nil
}

func (fixedProviders) ReplaceKey(string, string) (hub.KeyResult, error) {
	return hub.KeyResult{ID: "openai-1", Warning: "Key saved, but the check failed: 401 Unauthorized"}, nil
}

func (fixedProviders) Test(string) (hub.KeyResult, error) {
	return hub.KeyResult{ID: "openai-1", Note: "The key works"}, nil
}

func (fixedProviders) Remove(string) error { return nil }

func (fixedProviders) Models(string, string) ([]string, error) {
	return []string{"gpt-4.1-nano", "gpt-4.1-mini"}, nil
}

// fixedStages answers with a canned Cloud stage.
type fixedStages struct{}

func (fixedStages) Page(string) (hub.StagePage, error) {
	return hub.StagePage{
		Stage: "cleanup", Label: "Cleanup", Mode: "cloud", Provider: "openai-1", Model: "gpt-4.1-nano",
		WhatIsSent: hub.WhatIsSent("cleanup"), Status: "ready (gpt-4.1-nano)",
		Providers: []hub.StageProvider{
			{ID: "openai-1", Name: "OpenAI", PresetName: "OpenAI", Recommended: "gpt-4.1-nano", Consented: true},
		},
	}, nil
}

func (fixedStages) Set(string, string, string, string) (hub.Result, error) {
	return hub.Result{Applied: true, Note: "Applies from your next dictation"}, nil
}

func (fixedStages) Consent(string, string) error { return nil }

// SetupPlan is the plan of the stage above: Cleanup in the Cloud, Speech
// still on this computer, so Setup must download the Speech model.
func (fixedStages) SetupPlan() (hub.SetupPlan, error) {
	return hub.SetupPlan{SpeechCloud: false, CleanupCloud: true, SpeechDownload: true}, nil
}

// inUseProviders refuses to remove a Provider a stage uses, with the
// message the current Hub shows.
type inUseProviders struct{ fixedProviders }

func (inUseProviders) Remove(string) error {
	return errors.New("the Provider is in use: the Speech model uses it; switch that first")
}

func TestProviderRemoveInUseKeepsTheMessage(t *testing.T) {
	h := contractHub()
	h.Providers = inUseProviders{}
	m, ok := testServer(h).Registry().Lookup("providers.remove")
	if !ok {
		t.Fatal("providers.remove isn't registered")
	}
	_, err := m.Handle(context.Background(), []byte(`{"id":"openai-1"}`))
	if err == nil || err.Error() != "the Provider is in use: the Speech model uses it; switch that first" {
		t.Fatalf("err = %v", err)
	}
}

func TestProviderMethodsAreAbsentWithoutTheirParts(t *testing.T) {
	h := contractHub()
	h.Providers, h.Stages = nil, nil
	for _, name := range []string{"providers.page", "providers.stagePage", "providers.setStage"} {
		if _, ok := testServer(h).Registry().Lookup(name); ok {
			t.Errorf("%s registered without its part", name)
		}
	}
}
