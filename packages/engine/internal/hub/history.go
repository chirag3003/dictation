// Package hub is the Go side of the Hub: a thin layer over the service's
// D-Bus API that the Wails frontend calls. It holds no state of its own.
package hub

import (
	"errors"
	"strings"

	"github.com/godbus/dbus/v5"

	"github.com/chirag3003/dictation/internal/dbusapi"
	"github.com/chirag3003/dictation/internal/history"
	"github.com/chirag3003/dictation/internal/ipc"
)

// Service is the part of the background service the History screen uses:
// in practice a *dbusapi.Client.
type Service interface {
	History(limit int) ([]history.Entry, error)
	SearchHistory(query string, limit int) ([]history.Entry, error)
	GetHistory(id int64) (history.Entry, error)
	DeleteHistory(id int64) error
}

// Inserter places text in the focused app: in practice a *dbusapi.Shell.
type Inserter interface {
	Insert(text string) (method string, err error)
}

// States of a Page.
const (
	StateOK          = "ok"
	StateServiceDown = "service-down" // the service is not on the bus
	StateHistoryOff  = "history-off"  // History is turned off in the config
	StateLoading     = "loading"      // the service is still loading its model
)

// listLimit is how many entries the History screen shows.
const listLimit = 500

// Entry is a History entry as the frontend sees it.
type Entry struct {
	ID              int64  `json:"id"`
	TimeMs          int64  `json:"timeMs"`
	Text            string `json:"text"`
	Model           string `json:"model"`
	LatencyMs       int64  `json:"latencyMs"`
	InsertionMethod string `json:"insertionMethod"`
	TargetApp       string `json:"targetApp"`
	Transcript      string `json:"transcript"`   // empty for entries saved before Transcripts were kept
	Style           string `json:"style"`        // empty without the Cleanup LLM
	SpeechCloud     string `json:"speechCloud"`  // "Provider · model"; empty is Local
	CleanupCloud    string `json:"cleanupCloud"` // likewise
}

// Page is what the History screen shows: a state and, when it is ok, the
// entries.
type Page struct {
	State   string  `json:"state"`
	Entries []Entry `json:"entries"`
}

// History backs the History screen.
type History struct {
	svc Service
	ins Inserter
	// BeforeInsert runs before a re-insert, to hand focus back to the app
	// the user was in (the Hub hides its window).
	BeforeInsert func()
}

// NewHistory returns a History over svc and ins; either may be nil when
// there is no session bus.
func NewHistory(svc Service, ins Inserter) *History {
	return &History{svc: svc, ins: ins}
}

var errNoBus = errors.New("no session bus")

func (h *History) service() (Service, error) {
	if h.svc == nil {
		return nil, errNoBus
	}
	return h.svc, nil
}

// List returns the newest entries, or those containing query when it is
// not blank. A service that is down, loading or has History off is a
// state, not an error.
func (h *History) List(query string) (Page, error) {
	svc, err := h.service()
	var es []history.Entry
	if err == nil {
		if q := strings.TrimSpace(query); q != "" {
			es, err = svc.SearchHistory(q, listLimit)
		} else {
			es, err = svc.History(listLimit)
		}
	}
	if st, ok := state(err); ok {
		return Page{State: st, Entries: []Entry{}}, nil
	}
	if err != nil {
		return Page{}, err
	}
	out := make([]Entry, len(es))
	for i, e := range es {
		out[i] = Entry{
			ID: e.ID, TimeMs: e.Time.UnixMilli(), Text: e.Text, Model: e.Model,
			LatencyMs: e.Latency.Milliseconds(), InsertionMethod: e.InsertionMethod, TargetApp: e.TargetApp, Style: e.Style,
			Transcript: e.Transcript, SpeechCloud: e.SpeechCloud, CleanupCloud: e.CleanupCloud,
		}
	}
	return Page{State: StateOK, Entries: out}, nil
}

// state maps err to a Page state when it is one.
func state(err error) (string, bool) {
	switch {
	case err == nil:
		return StateOK, false
	case errors.Is(err, errNoBus), serviceDown(err):
		return StateServiceDown, true
	case errors.Is(err, dbusapi.ErrHistoryOff):
		return StateHistoryOff, true
	case errors.Is(err, dbusapi.ErrNotReady):
		return StateLoading, true
	}
	return "", false
}

func serviceDown(err error) bool {
	if ipc.IsUnavailable(err) {
		return true
	}
	var derr dbus.Error
	if !errors.As(err, &derr) {
		return false
	}
	switch derr.Name {
	case "org.freedesktop.DBus.Error.ServiceUnknown",
		"org.freedesktop.DBus.Error.NameHasNoOwner",
		"org.freedesktop.DBus.Error.NoReply",
		"org.freedesktop.DBus.Error.Spawn.ChildExited",
		"org.freedesktop.DBus.Error.Spawn.Failed":
		return true
	}
	return false
}

// Text returns an entry's final text, for copying.
func (h *History) Text(id int64) (string, error) {
	svc, err := h.service()
	if err != nil {
		return "", err
	}
	e, err := svc.GetHistory(id)
	return e.Text, err
}

// Transcript returns an entry's raw Transcript, for copying.
func (h *History) Transcript(id int64) (string, error) {
	svc, err := h.service()
	if err != nil {
		return "", err
	}
	e, err := svc.GetHistory(id)
	return e.Transcript, err
}

// Delete removes an entry.
func (h *History) Delete(id int64) error {
	svc, err := h.service()
	if err != nil {
		return err
	}
	return svc.DeleteHistory(id)
}

// Reinsert places an entry's text in the focused app and returns the
// Insertion method.
func (h *History) Reinsert(id int64) (string, error) {
	text, err := h.Text(id)
	if err != nil {
		return "", err
	}
	if h.ins == nil {
		return "", errNoBus
	}
	if h.BeforeInsert != nil {
		h.BeforeInsert()
	}
	return h.ins.Insert(text)
}
