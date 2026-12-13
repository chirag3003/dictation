package bridge

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/chirag3003/dictation/internal/hub"
	"github.com/chirag3003/dictation/internal/style"
)

var update = flag.Bool("update", false, "rewrite the golden contract files")

// contractDir is shared test data: the Go side writes it, Vitest parses
// every file with the matching Zod schema (contract.ts), and the e2e
// smoke test replays requests.jsonl through the real sidecar.
const contractDir = "testdata/contract"

// golden is one method's contract file: what the Rust sidecar and the
// TypeScript Hub must agree on.
type golden struct {
	Method   string          `json:"method"`
	ReadOnly bool            `json:"readOnly"`
	Params   json.RawMessage `json:"params"`
	Result   json.RawMessage `json:"result"`
}

// goldenRequest is one line of requests.jsonl, the e2e smoke test's input.
type goldenRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      int             `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

// contractHub is the Go Hub logic with deterministic answers, so the
// golden files only change when the contract does.
func contractHub() Hub {
	entry := hub.Entry{
		ID: 1, TimeMs: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC).UnixMilli(),
		Text: "Remember to renew the domain.", Model: "Parakeet TDT 0.6B",
		LatencyMs: 640, InsertionMethod: "paste", TargetApp: "Notes",
		Transcript: "remember to renew the domain", Style: "Default",
		SpeechCloud: "", CleanupCloud: "",
	}
	return Hub{
		Version:  "0.0.0-test",
		History:  fixedHistory{page: hub.Page{State: hub.StateOK, Entries: []hub.Entry{entry}}},
		Settings: fixedSettings{summary: hub.Summary{Hotkey: "<Super>z", CleanupLLM: true}},
		Setup:    fixedSetup{status: hub.SetupStatus{Done: true, Extension: hub.ExtStatus{State: "enabled"}}},
		Config: fixedConfig{values: hub.Values{
			Device: "", Devices: []string{"Built-in Audio", "USB Microphone"}, Sounds: true,
			History: true, HistoryDays: 90, WarmMicSeconds: 0, TapThresholdMs: 250,
			RightCtrl: false, LiveTextInApp: false, Hotkey: "<Super>z",
			CleanupLLM: true, CleanupModel: "qwen3-4b", CleanupStatus: "ready",
		}},
		Mic: &fakeMic{level: 0.12},
		Dictionary: fixedDictionary{entries: []hub.DictEntry{
			{Phrase: "Kubernetes", Boost: 0},
			{Phrase: "Wails", Boost: 3},
			{Phrase: "GNOME", Boost: 5},
		}},
		Models: fixedModels{models: []hub.Model{{
			ID: "nemotron-en-0.6b-560ms-int8", Name: "Nemotron Speech Streaming EN 0.6B (int8, 560 ms)",
			Size: 463945051, Installed: true, Streaming: true, Selected: true,
		}}, cleanup: []hub.CleanupModel{{
			ID: "qwen3.5-2b-q4_k_m", Name: "Qwen3.5 2B (Q4_K_M)", Size: 1280835840,
			VRAM: 1800 << 20, Speed: "fast", Installed: true, Selected: true,
		}, {
			ID: "qwen3.5-9b-q4_k_m", Name: "Qwen3.5 9B (Q4_K_M, opt-in, over budget)", Size: 5680000000,
			VRAM: 6 << 30, Speed: "slow", OverBudget: true, Downloading: true, Done: 1 << 30, Total: 5680000000,
			Error: "",
		}}},
		Styles: fixedStyles{page: hub.StylesPage{Active: true, Styles: []hub.StyleView{
			{
				Style: style.Style{
					ID: "custom-1", Name: "Standup",
					Matches:      []style.Match{{App: "slack", Title: "standup"}},
					Instructions: "Short sentences, one thought per line.",
					Examples:     []style.Example{{Spoken: "um we shipped it", Expected: "We shipped it."}},
					Formatting:   true, MayRewrite: true, ShortParagraphs: true,
				},
				Warnings: []string{"Long instructions slow Cleanup and can confuse small models; aim for under 150 words."},
			},
			// The engine's List never marshals a null slice; its
			// empties come out as [].
			{Style: style.Style{ID: style.DefaultID, Name: "Default", Matches: []style.Match{}, Examples: []style.Example{}, Formatting: true}, Builtin: true, Warnings: []string{}},
		}}},
		Providers: fixedProviders{},
		Stages:    fixedStages{},
		InstalledApps: func() []hub.InstalledApp {
			return []hub.InstalledApp{{ID: "thunderbird", Name: "Thunderbird", WMClass: "thunderbird"}}
		},
	}
}

type fixedHistory struct{ page hub.Page }

func (f fixedHistory) List(string) (hub.Page, error) { return f.page, nil }

func (f fixedHistory) Delete(int64) error { return nil }

func (f fixedHistory) Text(int64) (string, error) { return f.page.Entries[0].Text, nil }

func (f fixedHistory) Transcript(int64) (string, error) { return f.page.Entries[0].Transcript, nil }

func (f fixedHistory) Reinsert(int64) (string, error) { return f.page.Entries[0].InsertionMethod, nil }

type fixedSettings struct{ summary hub.Summary }

func (f fixedSettings) Summary() (hub.Summary, error) { return f.summary, nil }

// fixedSetup answers with a canned setup state; MarkDone records that it
// was called, so tests can see the flag being written.
type fixedSetup struct {
	status hub.SetupStatus
	done   *bool
	err    error
}

func (f fixedSetup) Status() hub.SetupStatus { return f.status }

func (f fixedSetup) MarkDone() error {
	if f.done != nil {
		*f.done = true
	}
	return f.err
}

func (f fixedSetup) EnableExtension() (hub.ExtStatus, error) {
	return f.status.Extension, f.err
}

type fixedDictionary struct{ entries []hub.DictEntry }

func (f fixedDictionary) List() ([]hub.DictEntry, error) { return f.entries, nil }

func (f fixedDictionary) Add(string, float64) (hub.Result, error) {
	return hub.Result{Applied: true}, nil
}

func (f fixedDictionary) Edit(string, string, float64) (hub.Result, error) {
	return hub.Result{Applied: true}, nil
}

func (f fixedDictionary) Remove(string) (hub.Result, error) { return hub.Result{Applied: true}, nil }

type fixedModels struct {
	models  []hub.Model
	cleanup []hub.CleanupModel
}

func (f fixedModels) Models() ([]hub.Model, error)               { return f.models, nil }
func (f fixedModels) CleanupModels() ([]hub.CleanupModel, error) { return f.cleanup, nil }
func (fixedModels) Download(string) error                        { return nil }
func (fixedModels) Delete(string) error                          { return nil }
func (fixedModels) Use(string) error                             { return nil }
func (fixedModels) DownloadCleanup(string) error                 { return nil }
func (fixedModels) DeleteCleanup(string) error                   { return nil }
func (fixedModels) UseCleanup(string) error                      { return nil }

// fixedStyles answers with a canned Styles page and canned results, so
// the golden files only change when the contract does.
type fixedStyles struct{ page hub.StylesPage }

func (f fixedStyles) List() (hub.StylesPage, error)          { return f.page, nil }
func (f fixedStyles) Save([]style.Style) (hub.Result, error) { return hub.Result{Applied: true}, nil }
func (f fixedStyles) Add(string) (string, error)             { return "custom-1", nil }
func (f fixedStyles) Delete(string) (hub.Result, error)      { return hub.Result{Applied: true}, nil }
func (f fixedStyles) Reset(string) (hub.Result, error)       { return hub.Result{Applied: true}, nil }
func (f fixedStyles) Try(style.Style, string) (hub.TryResult, error) {
	return hub.TryResult{Text: "We should ship it on Friday.", Verdict: "accepted"}, nil
}

// TestContractGoldens writes one golden JSON file per implemented method
// into shared test data. Vitest parses each with its Zod schema; the e2e
// smoke test replays requests.jsonl, so methods added later are covered
// there without touching the test.
func TestContractGoldens(t *testing.T) {
	s := testServer(contractHub())
	var requests bytes.Buffer
	id := 0
	for _, m := range s.Registry().Methods() {
		id++
		params, err := json.Marshal(m.Example) // nil example (no params) becomes null
		if err != nil {
			t.Fatalf("%s: encoding example params: %v", m.Name, err)
		}
		result, err := m.Handle(context.Background(), params)
		if err != nil {
			t.Fatalf("%s: %v", m.Name, err)
		}
		raw, err := json.Marshal(result)
		if err != nil {
			t.Fatalf("%s: encoding result: %v", m.Name, err)
		}
		wire, err := json.MarshalIndent(golden{
			Method: m.Name, ReadOnly: m.Read, Params: params, Result: raw,
		}, "", "  ")
		if err != nil {
			t.Fatalf("%s: %v", m.Name, err)
		}
		checkGolden(t, filepath.Join(contractDir, m.Name+".json"), append(wire, '\n'))

		if m.Read {
			req, err := json.Marshal(goldenRequest{
				JSONRPC: "2.0", ID: id, Method: m.Name, Params: params,
			})
			if err != nil {
				t.Fatalf("%s: %v", m.Name, err)
			}
			requests.Write(append(req, '\n'))
		}
	}
	checkGolden(t, filepath.Join(contractDir, "requests.jsonl"), requests.Bytes())
}

// checkGolden compares data with the file at path, rewriting it with
// -update or when it is missing. Every golden file must be committed.
func checkGolden(t *testing.T, path string, data []byte) {
	t.Helper()
	want, err := os.ReadFile(path)
	want = bytes.ReplaceAll(want, []byte("\r\n"), []byte("\n"))
	switch {
	case err == nil && bytes.Equal(want, data):
		return
	case err != nil && !os.IsNotExist(err):
		t.Fatalf("reading %s: %v", path, err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("creating %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("writing %s: %v", path, err)
	}
	if len(want) > 0 && !*update {
		t.Errorf("%s is out of date; run: go test ./internal/bridge -update", path)
	}
}

// fixedConfig answers with canned settings and results.
type fixedConfig struct{ values hub.Values }

func (f fixedConfig) Get() (hub.Values, error)               { return f.values, nil }
func (f fixedConfig) Set(string, string) (hub.Result, error) { return hub.Result{Applied: true}, nil }
func (f fixedConfig) SetHotkey(string) error                 { return nil }
