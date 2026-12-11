// Package dbusapi exposes the background service on the session bus and
// provides a client for it.
//
// Service io.github.chirag3003.Dictation, object /io/github/chirag3003/Dictation,
// interface io.github.chirag3003.Dictation1.
package dbusapi

import (
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"

	"github.com/chirag3003/dictation/internal/dictation"
	"github.com/chirag3003/dictation/internal/provider"
)

const (
	BusName   = "io.github.chirag3003.Dictation"
	Path      = dbus.ObjectPath("/io/github/chirag3003/Dictation")
	Interface = "io.github.chirag3003.Dictation1"

	// Start modes.
	ModeHold   = "hold"   // Hold-to-talk: insert the text when done
	ModeListen = "listen" // only report the text (the CLI's listen)

	errNotListening = Interface + ".Error.NotListening"
	errFailed       = Interface + ".Error.Failed"
	errNotReady     = Interface + ".Error.NotReady"
)

// Backend is what the server exposes: in practice a *dictation.Service.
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

// Server exports a Backend on a bus connection.
type Server struct {
	conn *dbus.Conn

	mu            sync.RWMutex
	backend       Backend
	rss           func() int64
	history       HistoryStore // nil when History is off
	sounds        bool
	liveTextInApp bool
	cleanupStatus string
	models        ModelSwitcher // nil until set

	reloadConfig func() error       // nil until set
	tryStyle     StyleTrier         // nil until set
	providers    *provider.Registry // nil until set
	stageConfig  string             // config file for the stage methods; "" until set
	stageStatus  map[provider.Stage]string
}

// NewServer exports the interface on conn. Until Serve is called, method
// calls fail with NotReady.
func NewServer(conn *dbus.Conn) (*Server, error) {
	s := &Server{conn: conn}
	if err := conn.Export(methods{s}, Path, Interface); err != nil {
		return nil, err
	}
	node := &introspect.Node{
		Name: string(Path),
		Interfaces: []introspect.Interface{
			introspect.IntrospectData,
			{Name: Interface, Methods: introspect.Methods(methods{s}), Signals: signals},
		},
	}
	if err := conn.Export(introspect.NewIntrospectable(node), Path, "org.freedesktop.DBus.Introspectable"); err != nil {
		return nil, err
	}
	return s, nil
}

// RequestName claims the well-known bus name; it fails if another instance
// owns it.
func (s *Server) RequestName() error {
	reply, err := s.conn.RequestName(BusName, dbus.NameFlagDoNotQueue)
	if err != nil {
		return err
	}
	if reply != dbus.RequestNameReplyPrimaryOwner {
		return fmt.Errorf("%s is already owned by another process", BusName)
	}
	return nil
}

// Serve starts answering method calls with b. rss reports resident memory.
func (s *Server) Serve(b Backend, rss func() int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rss = rss
	s.backend = b
}

// SetSounds tells the extension whether to play the start and stop sounds.
func (s *Server) SetSounds(on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sounds = on
}

// SetLiveTextInApp tells the extension whether to show Live text inside
// the focused field (experimental).
func (s *Server) SetLiveTextInApp(on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.liveTextInApp = on
}

// SetCleanupStatus records the state of the Cleanup LLM, such as running,
// loading or why it is not available; "" while Cleanup with an LLM is off.
func (s *Server) SetCleanupStatus(st string) {
	s.mu.Lock()
	s.cleanupStatus = st
	s.mu.Unlock()
	s.SetStageStatus(provider.Cleanup, st)
}

func (s *Server) emit(name string, args ...any) {
	_ = s.conn.Emit(Path, Interface+"."+name, args...)
}

// Events emit each service event as a signal.
func (s *Server) Events() dictation.Events {
	return dictation.Events{
		StateChanged: func(st dictation.State) { s.emit("StateChanged", string(st)) },
		Level:        func(rms float64) { s.emit("Level", rms) },
		LiveText:     func(text string) { s.emit("LiveText", text) },
		Finished: func(r dictation.Result) {
			s.emit("DictationFinished", r.ID, r.Text, r.InsertionMethod,
				uint32(r.Timings.ReleaseToText/time.Millisecond))
		},
		CloudChosen: func(speech, cleanup string) { s.emit("CloudChosen", speech, cleanup) },
		Error:       func(code, msg string) { s.emit("Error", code, msg) },
	}
}

var signals = []introspect.Signal{
	{Name: "StateChanged", Args: []introspect.Arg{{Name: "state", Type: "s"}}},
	{Name: "Level", Args: []introspect.Arg{{Name: "rms", Type: "d"}}},
	{Name: "LiveText", Args: []introspect.Arg{{Name: "text", Type: "s"}}},
	{Name: "DictationFinished", Args: []introspect.Arg{
		{Name: "id", Type: "t"}, {Name: "text", Type: "s"},
		{Name: "insertionMethod", Type: "s"}, {Name: "latencyMs", Type: "u"},
	}},
	{Name: "Error", Args: []introspect.Arg{{Name: "code", Type: "s"}, {Name: "message", Type: "s"}}},
	{Name: "ModelChanged", Args: []introspect.Arg{{Name: "id", Type: "s"}}},
	{Name: "ConfigChanged"},
	{Name: "StyleChosen", Args: []introspect.Arg{{Name: "name", Type: "s"}}},
	{Name: "CloudChosen", Args: []introspect.Arg{{Name: "speech", Type: "s"}, {Name: "cleanup", Type: "s"}}},
	{Name: "ProvidersChanged"},
}

// methods holds only the exported D-Bus methods, so Server's own methods
// are not put on the bus.
type methods struct{ s *Server }

func (m methods) backend() (Backend, *dbus.Error) {
	m.s.mu.RLock()
	defer m.s.mu.RUnlock()
	if m.s.backend == nil {
		return nil, dbus.NewError(errNotReady, []any{"service is still loading"})
	}
	return m.s.backend, nil
}

func toDBus(err error) *dbus.Error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, dictation.ErrNotListening):
		return dbus.NewError(errNotListening, []any{err.Error()})
	default:
		return dbus.NewError(errFailed, []any{err.Error()})
	}
}

// Start begins a Dictation. In ModeHold the text is inserted into the
// focused app when it finishes; in ModeListen it is only reported.
func (m methods) Start(mode string) *dbus.Error {
	b, derr := m.backend()
	if derr != nil {
		return derr
	}
	switch mode {
	case ModeHold:
		return toDBus(b.Start(true))
	case ModeListen:
		return toDBus(b.Start(false))
	}
	return dbus.NewError(errFailed, []any{fmt.Sprintf("unknown mode %q", mode)})
}

// HotkeyDown is a hotkey press forwarded by the extension. The service
// decides between Hands-free and Hold-to-talk, so every hotkey source
// shares the logic.
func (m methods) HotkeyDown() *dbus.Error {
	b, derr := m.backend()
	if derr != nil {
		return derr
	}
	return hotkeyErr(b.HotkeyDown())
}

// HotkeyUp is a hotkey release forwarded by the extension.
func (m methods) HotkeyUp() *dbus.Error {
	b, derr := m.backend()
	if derr != nil {
		return derr
	}
	return hotkeyErr(b.HotkeyUp())
}

// hotkeyErr drops NotListening: a press or release finding nothing to stop
// (e.g. Cancel came first) is not an error for the extension.
func hotkeyErr(err error) *dbus.Error {
	if errors.Is(err, dictation.ErrNotListening) {
		return nil
	}
	return toDBus(err)
}

func (m methods) Stop() *dbus.Error {
	b, derr := m.backend()
	if derr != nil {
		return derr
	}
	return toDBus(b.Stop())
}

func (m methods) Cancel() *dbus.Error {
	b, derr := m.backend()
	if derr != nil {
		return derr
	}
	b.Cancel()
	return nil
}

// SetPaused pauses or resumes Dictation; while paused the hotkey is
// ignored.
func (m methods) SetPaused(on bool) *dbus.Error {
	b, derr := m.backend()
	if derr != nil {
		return derr
	}
	b.SetPaused(on)
	return nil
}

// GetSounds reports whether the start and stop sounds are on.
func (m methods) GetSounds() (bool, *dbus.Error) {
	if _, derr := m.backend(); derr != nil {
		return false, derr
	}
	m.s.mu.RLock()
	defer m.s.mu.RUnlock()
	return m.s.sounds, nil
}

// GetLiveTextInApp reports whether Live text is shown inside the focused
// field (experimental).
func (m methods) GetLiveTextInApp() (bool, *dbus.Error) {
	if _, derr := m.backend(); derr != nil {
		return false, derr
	}
	m.s.mu.RLock()
	defer m.s.mu.RUnlock()
	return m.s.liveTextInApp, nil
}

// GetCleanupStatus reports the state of the Cleanup LLM ("" while off).
func (m methods) GetCleanupStatus() (string, *dbus.Error) {
	if _, derr := m.backend(); derr != nil {
		return "", derr
	}
	m.s.mu.RLock()
	defer m.s.mu.RUnlock()
	return m.s.cleanupStatus, nil
}

func (m methods) GetState() (string, *dbus.Error) {
	b, derr := m.backend()
	if derr != nil {
		return "", derr
	}
	return string(b.State()), nil
}

// GetStats returns resident memory in bytes, the loaded model and recent
// release-to-text latencies in milliseconds, oldest first.
func (m methods) GetStats() (rss uint64, model string, latenciesMs []uint32, _ *dbus.Error) {
	b, derr := m.backend()
	if derr != nil {
		return 0, "", nil, derr
	}
	for _, l := range b.RecentLatencies() {
		latenciesMs = append(latenciesMs, uint32(l/time.Millisecond))
	}
	if latenciesMs == nil {
		latenciesMs = []uint32{}
	}
	m.s.mu.RLock()
	rssFn := m.s.rss
	m.s.mu.RUnlock()
	return uint64(rssFn()), b.Model(), latenciesMs, nil
}
