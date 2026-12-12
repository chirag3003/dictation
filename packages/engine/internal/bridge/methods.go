package bridge

import (
	"context"

	"github.com/chirag3003/dictation/internal/hub"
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
	// Version is the engine's version, reported by platform.info.
	Version string
}

// HistoryAPI is hub.History's List, the part the History screen and the
// status card's recovery probe use.
type HistoryAPI interface {
	List(query string) (hub.Page, error)
}

// SettingsAPI is hub.Settings's Summary, the part the status card shows.
type SettingsAPI interface {
	Summary() (hub.Summary, error)
}

// SetupAPI is hub.Setup's Status, the part first-run setup opens on.
type SetupAPI interface {
	Status() hub.SetupStatus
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

// ModelsAPI is hub.Settings's Models, the speech models the Dictionary
// screen's hint reads. The Models screen's own methods come later.
type ModelsAPI interface {
	Models() ([]hub.Model, error)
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

// registerMethods registers the Hub API methods implemented so far. The
// rest of HubService follows the same three lines each; the golden
// contract and the e2e smoke test pick new ones up from the Registry.
func registerMethods(r *Registry, h Hub) {
	DeclareVoid(r, "platform.info", true, func(context.Context) (PlatformInfo, error) {
		return PlatformInfo{
			Version:    h.Version,
			APIVersion: APIVersion,
			Capabilities: Capabilities{
				HotkeyConfig: true, FocusedAppDetection: true, FormattedInsertion: true,
				InsertAgain: true, GnomeExtension: true, RightCtrl: true,
				InstalledApps: true, ServiceStartHint: true,
			},
		}, nil
	})
	if h.Setup != nil {
		DeclareVoid(r, "setup.status", true, func(context.Context) (hub.SetupStatus, error) {
			return h.Setup.Status(), nil
		})
	}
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
	}
}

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
