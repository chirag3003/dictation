// Package provider describes Providers: services the user sets up, with
// their own key, to run Cloud models (ADR 0007). It holds the Provider
// presets, the key check and model listing, and the Registry that adds,
// tests and removes Providers with their keys.
package provider

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// PresetID names a Provider preset.
type PresetID string

const (
	OpenAI     PresetID = "openai"
	OpenRouter PresetID = "openrouter"
	Groq       PresetID = "groq"
	Sarvam     PresetID = "sarvam"
	Custom     PresetID = "custom" // any OpenAI-compatible base URL
)

// SpeechFormat is how a Provider takes speech requests.
type SpeechFormat string

const (
	// FormatOpenAI posts to {base}/audio/transcriptions.
	FormatOpenAI SpeechFormat = "openai"
	// FormatSarvam posts to Sarvam's /speech-to-text, at most 30 s each.
	FormatSarvam SpeechFormat = "sarvam"
)

// Stage is a model stage a Provider can run.
type Stage string

const (
	Speech  Stage = "speech"
	Cleanup Stage = "cleanup"
)

// Preset is a built-in starting point for a Provider.
type Preset struct {
	ID           PresetID
	Name         string
	BaseURL      string // "" for Custom: the user gives it
	SpeechFormat SpeechFormat
	// Recommended is the model pre-selected per stage; none for OpenRouter.
	Recommended map[Stage]string
}

// Model IDs checked against each provider's docs in December 2026.
var presets = []Preset{
	{ID: OpenAI, Name: "OpenAI", BaseURL: "https://api.openai.com/v1", SpeechFormat: FormatOpenAI,
		Recommended: map[Stage]string{Speech: "gpt-4o-mini-transcribe", Cleanup: "gpt-4.1-nano"}},
	{ID: OpenRouter, Name: "OpenRouter", BaseURL: "https://openrouter.ai/api/v1", SpeechFormat: FormatOpenAI,
		Recommended: map[Stage]string{}},
	{ID: Groq, Name: "Groq", BaseURL: "https://api.groq.com/openai/v1", SpeechFormat: FormatOpenAI,
		Recommended: map[Stage]string{Speech: "whisper-large-v3-turbo", Cleanup: "llama-3.1-8b-instant"}},
	{ID: Sarvam, Name: "Sarvam", BaseURL: "https://api.sarvam.ai/v2", SpeechFormat: FormatSarvam,
		Recommended: map[Stage]string{Speech: sarvamSpeechModel, Cleanup: "sarvam-105b"}},
	{ID: Custom, Name: "Custom", SpeechFormat: FormatOpenAI, Recommended: map[Stage]string{}},
}

// sarvamSpeechModel is Sarvam's speech-to-text model; its model list
// carries only chat models.
const sarvamSpeechModel = "saaras:v4"

// Presets returns the Provider presets, Custom last.
func Presets() []Preset {
	out := make([]Preset, len(presets))
	for i, p := range presets {
		p.Recommended = cloneMap(p.Recommended)
		out[i] = p
	}
	return out
}

// PresetByID returns the preset with id.
func PresetByID(id PresetID) (Preset, bool) {
	for _, p := range Presets() {
		if p.ID == id {
			return p, true
		}
	}
	return Preset{}, false
}

func cloneMap(m map[Stage]string) map[Stage]string {
	out := make(map[Stage]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// Provider is a service set up by the user. It never holds the key, which
// lives only in the keyring.
type Provider struct {
	ID           string       `toml:"id" json:"id"`
	Name         string       `toml:"name" json:"name"`
	Preset       PresetID     `toml:"preset" json:"preset"`
	BaseURL      string       `toml:"base_url" json:"baseUrl"`
	SpeechFormat SpeechFormat `toml:"speech_format" json:"speechFormat"`
}

// New makes a Provider from a preset with a fresh ID. baseURL is used only
// for Custom, and must be an http(s) URL there.
func New(preset PresetID, name, baseURL string) (Provider, error) {
	pr, ok := PresetByID(preset)
	if !ok {
		return Provider{}, fmt.Errorf("unknown Provider preset %q", preset)
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return Provider{}, errors.New("give the Provider a name")
	}
	base := pr.BaseURL
	if preset == Custom {
		var err error
		if base, err = checkBaseURL(baseURL); err != nil {
			return Provider{}, err
		}
	}
	return Provider{ID: newID(preset), Name: name, Preset: preset, BaseURL: base, SpeechFormat: pr.SpeechFormat}, nil
}

func checkBaseURL(s string) (string, error) {
	s = strings.TrimRight(strings.TrimSpace(s), "/")
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", fmt.Errorf("the base URL must start with http:// or https://, such as http://localhost:11434/v1")
	}
	return s, nil
}

func newID(preset PresetID) string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return string(preset) + "-" + hex.EncodeToString(b)
}

// Recommended is the preset's recommended model for stage, "" if none.
func (p Provider) Recommended(stage Stage) string {
	pr, _ := PresetByID(p.Preset)
	return pr.Recommended[stage]
}

// SpeechURL is where speech requests go: {base}/audio/transcriptions, or
// Sarvam's /speech-to-text at the root of its host.
func (p Provider) SpeechURL() string {
	if p.SpeechFormat == FormatSarvam {
		if u, err := url.Parse(p.BaseURL); err == nil {
			return u.Scheme + "://" + u.Host + "/speech-to-text"
		}
	}
	return p.BaseURL + "/audio/transcriptions"
}
