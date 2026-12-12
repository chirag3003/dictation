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
	History  HistoryAPI
	Settings SettingsAPI
	Setup    SetupAPI
	// Version is the engine's version, reported by platform.info.
	Version string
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

// SetupAPI is hub.Setup's Status, the part first-run setup opens on.
type SetupAPI interface {
	Status() hub.SetupStatus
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

// historyIDParams is the params of history.copy, history.copyTranscript,
// history.delete and history.reinsert (`HistoryId` in contract.ts).
type historyIDParams struct {
	ID int64 `json:"id"`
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
