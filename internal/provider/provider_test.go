package provider_test

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/chirag3003/dictation/internal/provider"
	"github.com/chirag3003/dictation/internal/provider/providertest"
)

func TestPresets(t *testing.T) {
	want := map[provider.PresetID]struct {
		base   string
		format provider.SpeechFormat
	}{
		provider.OpenAI:     {"https://api.openai.com/v1", provider.FormatOpenAI},
		provider.OpenRouter: {"https://openrouter.ai/api/v1", provider.FormatOpenAI},
		provider.Groq:       {"https://api.groq.com/openai/v1", provider.FormatOpenAI},
		provider.Sarvam:     {"https://api.sarvam.ai/v2", provider.FormatSarvam},
		provider.Custom:     {"", provider.FormatOpenAI},
	}
	ps := provider.Presets()
	if len(ps) != len(want) {
		t.Fatalf("got %d presets", len(ps))
	}
	for _, p := range ps {
		w, ok := want[p.ID]
		if !ok || p.BaseURL != w.base || p.SpeechFormat != w.format || p.Name == "" {
			t.Errorf("preset %+v", p)
		}
	}
	or, _ := provider.PresetByID(provider.OpenRouter)
	if or.Recommended[provider.Speech] != "" || or.Recommended[provider.Cleanup] != "" {
		t.Errorf("OpenRouter recommends %v; want none", or.Recommended)
	}
	for _, id := range []provider.PresetID{provider.OpenAI, provider.Groq, provider.Sarvam} {
		p, _ := provider.PresetByID(id)
		if p.Recommended[provider.Speech] == "" || p.Recommended[provider.Cleanup] == "" {
			t.Errorf("%s recommends %v; want a model per stage", id, p.Recommended)
		}
	}
}

func TestNewTakesTheBaseURLFromThePreset(t *testing.T) {
	p, err := provider.New(provider.Groq, "  Work Groq ", "https://ignored.example")
	if err != nil || p.BaseURL != "https://api.groq.com/openai/v1" || p.Name != "Work Groq" || p.ID == "" || p.SpeechFormat != provider.FormatOpenAI {
		t.Fatalf("New = %+v, %v", p, err)
	}
	q, _ := provider.New(provider.Groq, "Work Groq", "")
	if q.ID == p.ID {
		t.Fatal("two Providers share an ID")
	}
}

func TestNewCustomNeedsAnHTTPBaseURL(t *testing.T) {
	p, err := provider.New(provider.Custom, "Ollama", "http://localhost:11434/v1/")
	if err != nil || p.BaseURL != "http://localhost:11434/v1" || p.SpeechFormat != provider.FormatOpenAI {
		t.Fatalf("New = %+v, %v", p, err)
	}
	for _, u := range []string{"", "localhost:11434", "ftp://x/v1"} {
		if _, err := provider.New(provider.Custom, "x", u); err == nil {
			t.Errorf("base URL %q accepted", u)
		}
	}
	if _, err := provider.New(provider.OpenAI, " ", ""); err == nil {
		t.Error("blank name accepted")
	}
	if _, err := provider.New("nope", "x", ""); err == nil {
		t.Error("unknown preset accepted")
	}
}

func fake(t *testing.T, preset provider.PresetID) (*providertest.Server, provider.Provider) {
	t.Helper()
	s := providertest.New(t)
	s.SetKey("good")
	p, err := provider.New(provider.Custom, "Fake", s.URL+"/v1")
	if err != nil {
		t.Fatal(err)
	}
	p.Preset = preset
	if preset == provider.Sarvam {
		p.SpeechFormat = provider.FormatSarvam
	}
	return s, p
}

func TestCheckKeyListsModels(t *testing.T) {
	s, p := fake(t, provider.Custom)
	c := provider.Client{}
	if err := c.CheckKey(context.Background(), p, "good"); err != nil {
		t.Fatalf("CheckKey = %v", err)
	}
	r := s.Requests()
	if len(r) != 1 || r[0].Method != "GET" || r[0].Path != "/v1/models" || r[0].Key != "good" {
		t.Fatalf("requests = %+v", r)
	}
}

func TestCheckKeyOnOpenRouterUsesThePerKeyList(t *testing.T) {
	// OpenRouter's /models answers without a key, so it cannot check one.
	s, p := fake(t, provider.OpenRouter)
	if err := (provider.Client{}).CheckKey(context.Background(), p, "good"); err != nil {
		t.Fatal(err)
	}
	if r := s.Requests(); r[0].Path != "/v1/models/user" {
		t.Fatalf("path = %s", r[0].Path)
	}
}

func TestCheckKeyReportsTheProvidersError(t *testing.T) {
	_, p := fake(t, provider.Custom)
	err := (provider.Client{}).CheckKey(context.Background(), p, "bad")
	var pe *provider.Error
	if !errors.As(err, &pe) || pe.Status != 401 || !strings.Contains(err.Error(), "Incorrect API key provided") {
		t.Fatalf("CheckKey = %v", err)
	}
	if !errors.Is(err, provider.ErrRejectedKey) {
		t.Fatalf("401 is not ErrRejectedKey: %v", err)
	}
}

func TestErrorKinds(t *testing.T) {
	s, p := fake(t, provider.Custom)
	s.Fail(429, "Rate limit reached")
	err := (provider.Client{}).CheckKey(context.Background(), p, "good")
	if !errors.Is(err, provider.ErrRateLimited) || !strings.Contains(err.Error(), "Rate limit reached") {
		t.Fatalf("429: %v", err)
	}
	s.Fail(403, "forbidden")
	if err := (provider.Client{}).CheckKey(context.Background(), p, "good"); !errors.Is(err, provider.ErrRejectedKey) {
		t.Fatalf("403: %v", err)
	}
	s.Fail(0, "")
	s.Stall(true)
	ctx, cancel := context.WithTimeout(context.Background(), 30_000_000)
	defer cancel()
	if err := (provider.Client{}).CheckKey(ctx, p, "good"); err == nil {
		t.Fatal("stalled check succeeded")
	}
}

func TestListModelsPerStage(t *testing.T) {
	s, p := fake(t, provider.Custom)
	s.SetModels("gpt-4.1-nano", "whisper-1", "gpt-4o-mini-transcribe", "tts-1")
	c := provider.Client{}
	ms, err := c.ListModels(context.Background(), p, "good", provider.Cleanup)
	if err != nil || len(ms) != 4 {
		t.Fatalf("Cleanup models = %v, %v", ms, err)
	}
	ms, err = c.ListModels(context.Background(), p, "good", provider.Speech)
	if err != nil || !slices.Equal(ms, []string{"gpt-4o-mini-transcribe", "whisper-1"}) {
		t.Fatalf("Speech models = %v, %v", ms, err)
	}
	// A server whose names say nothing about speech lists everything.
	s.SetModels("llama3", "mistral")
	if ms, _ := c.ListModels(context.Background(), p, "good", provider.Speech); len(ms) != 2 {
		t.Fatalf("unrecognised Speech models = %v", ms)
	}
}

func TestListModelsOpenRouterSpeechUsesTheTranscriptionList(t *testing.T) {
	s, p := fake(t, provider.OpenRouter)
	s.SetModels("openai/gpt-4.1-nano")
	s.SetTranscriptionModels("openai/whisper-large-v3-turbo")
	ms, err := (provider.Client{}).ListModels(context.Background(), p, "good", provider.Speech)
	if err != nil || !slices.Equal(ms, []string{"openai/whisper-large-v3-turbo"}) {
		t.Fatalf("models = %v, %v", ms, err)
	}
	if r := s.Requests(); r[len(r)-1].Path != "/v1/audio/transcriptions/models" {
		t.Fatalf("path = %s", r[len(r)-1].Path)
	}
}

func TestListModelsSarvamSpeechIsItsSpeechModel(t *testing.T) {
	s, p := fake(t, provider.Sarvam)
	s.SetModels("sarvam-105b")
	ms, err := (provider.Client{}).ListModels(context.Background(), p, "good", provider.Speech)
	if err != nil || !slices.Equal(ms, []string{"saaras:v4"}) {
		t.Fatalf("models = %v, %v", ms, err)
	}
	if ms, _ := (provider.Client{}).ListModels(context.Background(), p, "good", provider.Cleanup); !slices.Equal(ms, []string{"sarvam-105b"}) {
		t.Fatalf("Cleanup models = %v", ms)
	}
}

func TestSarvamSpeechURL(t *testing.T) {
	p, _ := provider.New(provider.Sarvam, "S", "")
	if u := p.SpeechURL(); u != "https://api.sarvam.ai/speech-to-text" {
		t.Fatalf("Sarvam SpeechURL = %s", u)
	}
	q, _ := provider.New(provider.OpenAI, "O", "")
	if u := q.SpeechURL(); u != "https://api.openai.com/v1/audio/transcriptions" {
		t.Fatalf("OpenAI SpeechURL = %s", u)
	}
}

func TestSendSetsAuthAndRedactsTheKeyFromErrors(t *testing.T) {
	s := providertest.New(t)
	s.SetKey("sk-secret")
	req, _ := http.NewRequest("GET", s.URL+"/v1/models", nil)
	if _, err := provider.Send(nil, req, provider.Bearer("sk-secret")); err != nil {
		t.Fatal(err)
	}
	if r := s.Requests(); r[len(r)-1].Key != "sk-secret" {
		t.Fatalf("key %q", r[len(r)-1].Key)
	}
	s.Fail(401, "Invalid header Bearer sk-secret; key sk-secret "+strings.Repeat("x", 400))
	req, _ = http.NewRequest("GET", s.URL+"/v1/models", nil)
	_, err := provider.Send(nil, req, provider.Bearer("sk-secret"))
	var pe *provider.Error
	if !errors.As(err, &pe) || pe.Status != 401 || strings.Contains(pe.Message, "sk-secret") {
		t.Fatalf("err = %v", err)
	}
	err = provider.Client{}.CheckKey(context.Background(), provider.Provider{BaseURL: s.URL + "/v1"}, "sk-secret")
	if err == nil || strings.Contains(err.Error(), "sk-secret") {
		t.Fatalf("CheckKey err = %v", err)
	}
}
