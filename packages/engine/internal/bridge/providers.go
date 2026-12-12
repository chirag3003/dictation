package bridge

import (
	"context"

	"github.com/chirag3003/dictation/internal/hub"
)

// ProvidersAPI is hub.Providers, the part the Providers screen uses. Keys
// go in once (Add, ReplaceKey) and never come back out.
type ProvidersAPI interface {
	Page() (hub.ProvidersPage, error)
	Add(preset, name, baseURL, key string) (hub.KeyResult, error)
	ReplaceKey(id, key string) (hub.KeyResult, error)
	Test(id string) (hub.KeyResult, error)
	Remove(id string) error
	Models(id, stage string) ([]string, error)
}

// StagesAPI is hub.Stages, the Local/Cloud switch of the Speech and
// Cleanup stages. It also tells first-run Setup what is left to download
// (SetupPlanAPI, setup.go), which follows from where the stages run.
type StagesAPI interface {
	Page(stage string) (hub.StagePage, error)
	Set(stage, mode, providerID, model string) (hub.Result, error)
	Consent(stage, providerID string) error
	SetupPlanAPI
}

// providerAddParams is providers.add's params (`contract.ts`).
type providerAddParams struct {
	Preset  string `json:"preset"`
	Name    string `json:"name"`
	BaseURL string `json:"baseUrl"`
	Key     string `json:"key"`
}

// providerReplaceKeyParams is providers.replaceKey's params.
type providerReplaceKeyParams struct {
	ID  string `json:"id"`
	Key string `json:"key"`
}

// providerIDParams is providers.test's and providers.remove's params.
type providerIDParams struct {
	ID string `json:"id"`
}

// providerModelsParams is providers.models's params.
type providerModelsParams struct {
	ID    string `json:"id"`
	Stage string `json:"stage"`
}

// stageParams is providers.stagePage's params.
type stageParams struct {
	Stage string `json:"stage"`
}

// stageSetParams is providers.setStage's params.
type stageSetParams struct {
	Stage    string `json:"stage"`
	Mode     string `json:"mode"`
	Provider string `json:"provider"`
	Model    string `json:"model"`
}

// stageConsentParams is providers.giveConsent's params.
type stageConsentParams struct {
	Stage    string `json:"stage"`
	Provider string `json:"provider"`
}

// registerProviderMethods registers the Providers and stage methods.
func registerProviderMethods(r *Registry, h Hub) {
	if p := h.Providers; p != nil {
		DeclareVoid(r, "providers.page", true, func(context.Context) (hub.ProvidersPage, error) {
			return p.Page()
		})
		Declare(r, "providers.add", false,
			providerAddParams{Preset: "custom", Name: "Ollama", BaseURL: "http://localhost:11434/v1", Key: "sk-example"},
			func(_ context.Context, a providerAddParams) (hub.KeyResult, error) {
				return p.Add(a.Preset, a.Name, a.BaseURL, a.Key)
			})
		Declare(r, "providers.replaceKey", false, providerReplaceKeyParams{ID: "openai-1", Key: "sk-new"},
			func(_ context.Context, a providerReplaceKeyParams) (hub.KeyResult, error) {
				return p.ReplaceKey(a.ID, a.Key)
			})
		Declare(r, "providers.test", false, providerIDParams{ID: "openai-1"},
			func(_ context.Context, a providerIDParams) (hub.KeyResult, error) {
				return p.Test(a.ID)
			})
		Declare(r, "providers.remove", false, providerIDParams{ID: "openai-1"},
			func(_ context.Context, a providerIDParams) (any, error) {
				return nil, p.Remove(a.ID)
			})
		// Not read-only for the smoke test: it asks the Provider over the network.
		Declare(r, "providers.models", false, providerModelsParams{ID: "openai-1", Stage: "cleanup"},
			func(_ context.Context, a providerModelsParams) ([]string, error) {
				ms, err := p.Models(a.ID, a.Stage)
				if ms == nil && err == nil {
					ms = []string{}
				}
				return ms, err
			})
	}
	if s := h.Stages; s != nil {
		Declare(r, "providers.stagePage", true, stageParams{Stage: "cleanup"},
			func(_ context.Context, a stageParams) (hub.StagePage, error) {
				return s.Page(a.Stage)
			})
		Declare(r, "providers.setStage", false,
			stageSetParams{Stage: "cleanup", Mode: "cloud", Provider: "openai-1", Model: "gpt-4.1-nano"},
			func(_ context.Context, a stageSetParams) (hub.Result, error) {
				return s.Set(a.Stage, a.Mode, a.Provider, a.Model)
			})
		Declare(r, "providers.giveConsent", false, stageConsentParams{Stage: "cleanup", Provider: "openai-1"},
			func(_ context.Context, a stageConsentParams) (any, error) {
				return nil, s.Consent(a.Stage, a.Provider)
			})
	}
}
