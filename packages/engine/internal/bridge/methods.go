package bridge

import (
	"context"
	"fmt"

	"github.com/chirag3003/dictation/internal/hub"
	"github.com/chirag3003/dictation/internal/style"
)

// APIVersion is the Hub contract version this sidecar serves; it must
// match `HUB_API_VERSION` in apps/desktop/src/hub/contract.ts.
const APIVersion = 1

// Hub is the Go Hub logic the bridge serves: the screens of internal/hub
// over the background service's D-Bus API. Each part may be nil where the
// platform has none; the methods then report the same "unavailable" the
// Wails Hub reports.
type Hub struct {
	History    HistoryAPI
	Settings   SettingsAPI
	Setup      SetupAPI
	Dictionary DictionaryAPI
	Models     ModelsAPI
	Styles     StylesAPI
	// Config backs the Settings screen's values and changes; Mic its
	// microphone test.
	Config    ConfigAPI
	Mic       MicAPI
	Providers ProvidersAPI
	Stages    StagesAPI
	// InstalledApps lists the desktop apps for the Styles screen's App
	// picker; in practice hub.InstalledApps.
	InstalledApps func() []hub.InstalledApp
	// Capabilities overrides the default Linux capability flags reported by
	// platform.info when non-nil (e.g. on Windows).
	Capabilities *Capabilities
	// ServiceControl backs internal tray/lifecycle actions (Pause/Resume,
	// Quit) invoked by the Tauri shell.
	ServiceControl ServiceControlAPI
	// Version is the engine's version, reported by platform.info.
	Version string
}

// ServiceControlAPI is the subset of service control actions the Tauri tray
// invokes through the sidecar (ADR 0010).
type ServiceControlAPI interface {
	SetPaused(on bool) error
	Shutdown() error
}

// HistoryAPI is hub.History's List, the part the History screen and the
// status card's recovery probe use, and the per-entry actions of Home:
// Copy and CopyTranscript return the text (the Hub's clipboard write is on
// its side), Delete removes an entry and Reinsert places its text in the
// previously focused app, returning the Insertion method.
type HistoryAPI interface {
	List(query string) (hub.Page, error)
	Delete(id int64) error
	Text(id int64) (string, error)
	Transcript(id int64) (string, error)
	Reinsert(id int64) (string, error)
}

// SettingsAPI is hub.Settings's Summary, the part the status card shows.
type SettingsAPI interface {
	Summary() (hub.Summary, error)
}

// DictionaryAPI is hub.Dictionary's List, Add, Edit and Remove, the parts
// the Personal dictionary screen uses. Add, Edit and Remove return what
// became of the change (`ChangeResult` in contract.ts): whether the
// running service applied it, and a note when it did not.
type DictionaryAPI interface {
	List() ([]hub.DictEntry, error)
	Add(phrase string, boost float64) (hub.Result, error)
	Edit(old, phrase string, boost float64) (hub.Result, error)
	Remove(phrase string) (hub.Result, error)
}

// ModelsAPI is hub.Settings's model methods: the Speech and Cleanup model
// lists (the Dictionary screen's hint reads the first) and the Models
// screen's download, delete and use for each. Downloads run in the
// background; the lists report their progress.
type ModelsAPI interface {
	Models() ([]hub.Model, error)
	CleanupModels() ([]hub.CleanupModel, error)
	Download(id string) error
	Delete(id string) error
	Use(id string) error
	DownloadCleanup(id string) error
	DeleteCleanup(id string) error
	UseCleanup(id string) error
}

// StylesAPI is hub.Styles, the part the Styles screen uses.
type StylesAPI interface {
	List() (hub.StylesPage, error)
	Save(styles []style.Style) (hub.Result, error)
	Add(name string) (string, error)
	Delete(id string) (hub.Result, error)
	Reset(id string) (hub.Result, error)
	Try(style.Style, string) (hub.TryResult, error)
}

// Capabilities are the engine features the UI shows or hides by
// (`Capabilities` in contract.ts). The Linux engine has them all.
type Capabilities struct {
	HotkeyConfig        bool `json:"hotkeyConfig"`
	FocusedAppDetection bool `json:"focusedAppDetection"`
	FormattedInsertion  bool `json:"formattedInsertion"`
	InsertAgain         bool `json:"insertAgain"`
	GnomeExtension      bool `json:"gnomeExtension"`
	RightCtrl           bool `json:"rightCtrl"`
	InstalledApps       bool `json:"installedApps"`
	ServiceStartHint    bool `json:"serviceStartHint"`
}

// PlatformInfo is what platform.info reports (`PlatformInfo` in
// contract.ts).
type PlatformInfo struct {
	Version      string       `json:"version"`
	APIVersion   int          `json:"apiVersion"`
	Capabilities Capabilities `json:"capabilities"`
}

// EngineStatus is the engine.status Hub event (`HubEvent` in contract.ts).
type EngineStatus struct {
	Type       string `json:"type"`
	Connection string `json:"connection"`
}

// HistoryChanged is the history.changed Hub event (`HubEvent` in
// contract.ts).
type HistoryChanged struct {
	Type string `json:"type"`
}

// SettingsChanged is the settings.changed Hub event.
type SettingsChanged struct {
	Type string `json:"type"`
}

// pageSignature fingerprints a history page so the watcher can tell that
// it changed: the entry count, newest id and oldest id. It is never empty.
func pageSignature(p hub.Page) string {
	if len(p.Entries) == 0 {
		return "0"
	}
	return fmt.Sprintf("%d:%d:%d", len(p.Entries), p.Entries[0].ID, p.Entries[len(p.Entries)-1].ID)
}

// historyListParams is history.list's params (`contract.ts`).
type historyListParams struct {
	Query string `json:"query"`
}

// dictionaryAddParams is dictionary.add's params (`contract.ts`).
type dictionaryAddParams struct {
	Phrase string  `json:"phrase"`
	Boost  float64 `json:"boost"`
}

// dictionaryEditParams is dictionary.edit's params (`contract.ts`).
type dictionaryEditParams struct {
	Old    string  `json:"old"`
	Phrase string  `json:"phrase"`
	Boost  float64 `json:"boost"`
}

// dictionaryRemoveParams is dictionary.remove's params (`contract.ts`).
type dictionaryRemoveParams struct {
	Phrase string `json:"phrase"`
}

// stylesSaveParams is styles.save's params (`contract.ts`).
type stylesSaveParams struct {
	Styles []style.Style `json:"styles"`
}

// styleAddParams is styles.add's params (`contract.ts`).
type styleAddParams struct {
	Name string `json:"name"`
}

// styleIDParams is styles.delete's and styles.reset's params (`contract.ts`).
type styleIDParams struct {
	ID string `json:"id"`
}

// stylesTryParams is styles.try's params (`contract.ts`).
type stylesTryParams struct {
	Style style.Style `json:"style"`
	Text  string      `json:"text"`
}

// styleID is styles.add's result (`contract.ts`).
type styleID struct {
	ID string `json:"id"`
}

// historyIDParams is the params of history.copy, history.copyTranscript,
// history.delete and history.reinsert (`HistoryId` in contract.ts).
type historyIDParams struct {
	ID int64 `json:"id"`
}

// modelIDParams is the params of every models.* action on one model
// (`ModelId` in contract.ts).
type modelIDParams struct {
	ID string `json:"id"`
}

// registerMethods registers the Hub API methods implemented so far. The
// rest of HubService follows the same three lines each; the golden
// contract and the e2e smoke test pick new ones up from the Registry.
func registerMethods(r *Registry, h Hub) {
	DeclareVoid(r, "platform.info", true, func(context.Context) (PlatformInfo, error) {
		caps := Capabilities{
			HotkeyConfig: true, FocusedAppDetection: true, FormattedInsertion: true,
			InsertAgain: true, GnomeExtension: true, RightCtrl: true,
			InstalledApps: true, ServiceStartHint: true,
		}
		if h.Capabilities != nil {
			caps = *h.Capabilities
		}
		return PlatformInfo{
			Version:      h.Version,
			APIVersion:   APIVersion,
			Capabilities: caps,
		}, nil
	})
	registerSetupMethods(r, h)
	if h.Settings != nil {
		DeclareVoid(r, "settings.summary", true, func(context.Context) (hub.Summary, error) {
			return h.Settings.Summary()
		})
	}
	if h.History != nil {
		Declare(r, "history.list", true, historyListParams{},
			func(_ context.Context, p historyListParams) (hub.Page, error) {
				return h.History.List(p.Query)
			})
		Declare(r, "history.copy", true, historyIDParams{ID: 1},
			func(_ context.Context, p historyIDParams) (string, error) {
				return h.History.Text(p.ID)
			})
		Declare(r, "history.copyTranscript", true, historyIDParams{ID: 1},
			func(_ context.Context, p historyIDParams) (string, error) {
				return h.History.Transcript(p.ID)
			})
		Declare(r, "history.delete", false, historyIDParams{ID: 1},
			func(_ context.Context, p historyIDParams) (any, error) {
				return nil, h.History.Delete(p.ID)
			})
		Declare(r, "history.reinsert", false, historyIDParams{ID: 1},
			func(_ context.Context, p historyIDParams) (string, error) {
				return h.History.Reinsert(p.ID)
			})
	}
	if h.Dictionary != nil {
		DeclareVoid(r, "dictionary.list", true, func(context.Context) ([]hub.DictEntry, error) {
			return h.Dictionary.List()
		})
		Declare(r, "dictionary.add", false, dictionaryAddParams{Phrase: "Kubernetes", Boost: 0},
			func(_ context.Context, p dictionaryAddParams) (hub.Result, error) {
				return h.Dictionary.Add(p.Phrase, p.Boost)
			})
		Declare(r, "dictionary.edit", false, dictionaryEditParams{Old: "Kubernetes", Phrase: "k8s", Boost: 3},
			func(_ context.Context, p dictionaryEditParams) (hub.Result, error) {
				return h.Dictionary.Edit(p.Old, p.Phrase, p.Boost)
			})
		Declare(r, "dictionary.remove", false, dictionaryRemoveParams{Phrase: "k8s"},
			func(_ context.Context, p dictionaryRemoveParams) (hub.Result, error) {
				return h.Dictionary.Remove(p.Phrase)
			})
	}
	if h.Models != nil {
		DeclareVoid(r, "models.list", true, func(context.Context) ([]hub.Model, error) {
			return h.Models.Models()
		})
		DeclareVoid(r, "models.cleanupList", true, func(context.Context) ([]hub.CleanupModel, error) {
			return h.Models.CleanupModels()
		})
		model := func(name, id string, call func(string) error) {
			Declare(r, name, false, modelIDParams{ID: id}, func(_ context.Context, p modelIDParams) (any, error) {
				return nil, call(p.ID)
			})
		}
		model("models.download", "parakeet-tdt-0.6b-v2-int8", h.Models.Download)
		model("models.delete", "parakeet-tdt-0.6b-v2-int8", h.Models.Delete)
		model("models.use", "parakeet-tdt-0.6b-v2-int8", h.Models.Use)
		model("models.cleanupDownload", "qwen3.5-2b-q4_k_m", h.Models.DownloadCleanup)
		model("models.cleanupDelete", "qwen3.5-2b-q4_k_m", h.Models.DeleteCleanup)
		model("models.cleanupUse", "qwen3.5-2b-q4_k_m", h.Models.UseCleanup)
	}
	if h.Styles != nil {
		DeclareVoid(r, "styles.list", true, func(context.Context) (hub.StylesPage, error) {
			return h.Styles.List()
		})
		Declare(r, "styles.save", false, stylesSaveParams{Styles: []style.Style{exampleStyle, exampleDefault}},
			func(_ context.Context, p stylesSaveParams) (hub.Result, error) {
				return h.Styles.Save(p.Styles)
			})
		Declare(r, "styles.add", false, styleAddParams{Name: "New Style"},
			func(_ context.Context, p styleAddParams) (styleID, error) {
				id, err := h.Styles.Add(p.Name)
				return styleID{ID: id}, err
			})
		Declare(r, "styles.delete", false, styleIDParams{ID: "custom-1"},
			func(_ context.Context, p styleIDParams) (hub.Result, error) {
				return h.Styles.Delete(p.ID)
			})
		Declare(r, "styles.reset", false, styleIDParams{ID: "email"},
			func(_ context.Context, p styleIDParams) (hub.Result, error) {
				return h.Styles.Reset(p.ID)
			})
		Declare(r, "styles.try", false, stylesTryParams{Style: exampleStyle, Text: "um so i think we should ship it on friday"},
			func(_ context.Context, p stylesTryParams) (hub.TryResult, error) {
				return h.Styles.Try(p.Style, p.Text)
			})
	}
	registerProviderMethods(r, h)
	if h.InstalledApps != nil {
		DeclareVoid(r, "styles.installedApps", true, func(context.Context) ([]hub.InstalledApp, error) {
			return h.InstalledApps(), nil
		})
	}
}

// exampleStyle is the golden contract's full Style: it carries every
// optional field, so the contract files pin them down. exampleDefault is
// the bare shape the engine marshals for an untouched Style, with the
// optional fields omitted.
var (
	exampleStyle = style.Style{
		ID: "custom-1", Name: "Standup",
		Matches:      []style.Match{{App: "slack", Title: "standup"}},
		Instructions: "Short sentences, one thought per line.",
		Examples:     []style.Example{{Spoken: "um we shipped it", Expected: "We shipped it."}},
		Formatting:   true, MayRewrite: true, ShortParagraphs: true,
	}
	exampleDefault = style.Style{ID: style.DefaultID, Name: "Default", Matches: []style.Match{}, Examples: []style.Example{}, Formatting: true}
)

// pageState maps a History page to the connection state the status card
// shows: History being off is still Dictation working.
func pageState(p hub.Page) string {
	switch p.State {
	case hub.StateOK, hub.StateHistoryOff:
		return "connected"
	case hub.StateLoading:
		return "loading"
	default:
		return "service-down"
	}
}
