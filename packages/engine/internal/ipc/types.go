// Package ipc defines the platform-agnostic background service API and
// implements the non-Linux JSON-RPC 2.0 over Unix domain socket transport
// (ADR 0009).
package ipc

import (
	"errors"
	"io"
	"net"
	"os"
	"time"

	"github.com/chirag3003/dictation/internal/config"
	"github.com/chirag3003/dictation/internal/dictation"
	"github.com/chirag3003/dictation/internal/history"
	"github.com/chirag3003/dictation/internal/provider"
)

const (
	// Start modes.
	ModeHold   = "hold"   // Hold-to-talk: insert the text when done
	ModeListen = "listen" // only report the text (the CLI's listen)
)

// Sentinel errors returned by service clients across all transports.
var (
	ErrNotListening  = dictation.ErrNotListening
	ErrNotReady      = errors.New("service is still loading")
	ErrHistoryOff    = errors.New("history is off")
	ErrBusy          = dictation.ErrBusy
	ErrNoKeyring     = errors.New("no keyring")
	ErrProviderInUse = provider.ErrInUse
	ErrNeedsConsent  = errors.New("needs consent")
	ErrServiceDown   = errors.New("background service is not running")
)

// IsUnavailable reports whether err indicates the background service is not
// reachable (not running, socket missing, or connection closed).
func IsUnavailable(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, ErrServiceDown) || errors.Is(err, os.ErrNotExist) || errors.Is(err, io.EOF) || errors.Is(err, net.ErrClosed) {
		return true
	}
	var netErr *net.OpError
	return errors.As(err, &netErr)
}

// Backend is what the service exposes: in practice a *dictation.Service.
type Backend interface {
	Start(insert bool) error
	Stop() error
	Cancel()
	HotkeyDown() error
	HotkeyUp() error
	State() dictation.State
	SetPaused(on bool)
	Model() string
	RecentLatencies() []time.Duration
}

// HistoryStore is the History the server exposes: in practice a *history.Store.
type HistoryStore interface {
	List(limit int) ([]history.Entry, error)
	Search(query string, limit int) ([]history.Entry, error)
	Get(id int64) (history.Entry, error)
	Delete(id int64) error
}

// ModelSwitcher lists and switches Speech models: in practice a *dictation.Switcher.
type ModelSwitcher interface {
	Models() []dictation.ModelInfo
	Use(id string) error
	Reload() error
}

// StyleTrier runs a typed Transcript through a Style, given as the JSON of
// a style.Style, and returns the final text and the guard's verdict.
type StyleTrier func(styleJSON, transcript string) (text, verdict string, err error)

// Stats describe the running background service.
type Stats struct {
	RSS       int64           // resident memory in bytes
	Model     string          // active Speech model ID
	Latencies []time.Duration // recent release-to-text, oldest first
}

// StageInfo is a stage as the service reports it.
type StageInfo struct {
	Stage     config.Stage
	Consented []string // Provider IDs the user agreed to send to
	Status    string
}

// ServiceEvents extends dictation.Events with the additional service-level
// notifications used by the Hub, Overlay and system tray.
type ServiceEvents struct {
	dictation.Events
	ModelChanged     func(id string)
	ConfigChanged    func()
	StyleChosen      func(name string)
	ProvidersChanged func()
}

// wrapped keeps the service's message while matching a sentinel error.
type wrapped struct {
	msg string
	err error
}

func (w *wrapped) Error() string { return w.msg }
func (w *wrapped) Unwrap() error { return w.err }

