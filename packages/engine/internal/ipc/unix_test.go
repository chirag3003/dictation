package ipc_test

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/chirag3003/dictation/internal/dictation"
	"github.com/chirag3003/dictation/internal/history"
	"github.com/chirag3003/dictation/internal/ipc"
)

type fakeBackend struct {
	mu          sync.Mutex
	state       dictation.State
	paused      bool
	model       string
	latencies   []time.Duration
	lastInsert  bool
	started     int
	stopped     int
	cancelled   int
	hotkeyDown  int
	hotkeyUp    int
	stopErr     error
	startErr    error
	hotkeyErr   error
}

func (f *fakeBackend) Start(insert bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.startErr != nil {
		return f.startErr
	}
	f.started++
	f.lastInsert = insert
	f.state = dictation.Listening
	return nil
}

func (f *fakeBackend) Stop() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.stopErr != nil {
		return f.stopErr
	}
	f.stopped++
	f.state = dictation.Idle
	return nil
}

func (f *fakeBackend) Cancel() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cancelled++
	f.state = dictation.Idle
}

func (f *fakeBackend) HotkeyDown() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.hotkeyErr != nil {
		return f.hotkeyErr
	}
	f.hotkeyDown++
	return nil
}

func (f *fakeBackend) HotkeyUp() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.hotkeyErr != nil {
		return f.hotkeyErr
	}
	f.hotkeyUp++
	return nil
}

func (f *fakeBackend) State() dictation.State {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.state
}

func (f *fakeBackend) SetPaused(on bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.paused = on
	if on {
		f.state = dictation.Paused
	} else {
		f.state = dictation.Idle
	}
}

func (f *fakeBackend) Model() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.model
}

func (f *fakeBackend) RecentLatencies() []time.Duration {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]time.Duration, len(f.latencies))
	copy(out, f.latencies)
	return out
}

func shortTempSock(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "dipc-*")
	if err != nil {
		t.Fatalf("MkdirTemp: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return filepath.Join(dir, "d.sock")
}

func TestUnixCoreLifecycleAndEvents(t *testing.T) {
	sock := shortTempSock(t)
	srv, err := ipc.NewUnixServer(sock)
	if err != nil {
		t.Fatalf("NewUnixServer: %v", err)
	}
	defer srv.Close()

	cli, err := ipc.DialUnix(sock)
	if err != nil {
		t.Fatalf("DialUnix: %v", err)
	}
	defer cli.Close()

	// Before Serve, methods fail with ErrNotReady.
	if _, err := cli.State(); !errors.Is(err, ipc.ErrNotReady) {
		t.Fatalf("State before Serve = %v, want ErrNotReady", err)
	}

	b := &fakeBackend{
		state:     dictation.Idle,
		model:     "nemotron-0.6b",
		latencies: []time.Duration{120 * time.Millisecond, 250 * time.Millisecond},
	}
	srv.Serve(b, func() int64 { return 42 * 1024 * 1024 })
	srv.SetSounds(true)
	srv.SetLiveTextInApp(true)
	srv.SetCleanupStatus("ready")

	shutdownCh := make(chan struct{}, 1)
	srv.SetShutdown(func() {
		select {
		case shutdownCh <- struct{}{}:
		default:
		}
	})

	// Subscribe to events before triggering them.
	stateCh := make(chan dictation.State, 4)
	levelCh := make(chan float64, 4)
	liveCh := make(chan string, 4)
	finCh := make(chan dictation.Result, 4)
	errCh := make(chan [2]string, 4)
	styleCh := make(chan string, 4)
	cloudCh := make(chan [2]string, 4)

	unsub, err := cli.Subscribe(ipc.ServiceEvents{
		Events: dictation.Events{
			StateChanged: func(st dictation.State) { stateCh <- st },
			Level:        func(rms float64) { levelCh <- rms },
			LiveText:     func(text string) { liveCh <- text },
			Finished:     func(r dictation.Result) { finCh <- r },
			CloudChosen:  func(s, c string) { cloudCh <- [2]string{s, c} },
			Error:        func(code, msg string) { errCh <- [2]string{code, msg} },
		},
		StyleChosen: func(name string) { styleCh <- name },
	})
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}
	defer unsub()

	// Core RPC methods.
	if err := cli.Start(ipc.ModeHold); err != nil {
		t.Fatalf("Start(hold): %v", err)
	}
	if !b.lastInsert {
		t.Fatalf("expected insert=true for ModeHold")
	}
	st, err := cli.State()
	if err != nil || st != dictation.Listening {
		t.Fatalf("State = (%q, %v), want (%q, nil)", st, err, dictation.Listening)
	}
	if err := cli.Stop(); err != nil {
		t.Fatalf("Stop: %v", err)
	}

	b.stopErr = dictation.ErrNotListening
	if err := cli.Stop(); !errors.Is(err, ipc.ErrNotListening) {
		t.Fatalf("Stop when not listening = %v, want ErrNotListening", err)
	}
	b.stopErr = nil

	if err := cli.Cancel(); err != nil {
		t.Fatalf("Cancel: %v", err)
	}
	if err := cli.HotkeyDown(); err != nil {
		t.Fatalf("HotkeyDown: %v", err)
	}
	if err := cli.HotkeyUp(); err != nil {
		t.Fatalf("HotkeyUp: %v", err)
	}
	if err := cli.SetPaused(true); err != nil {
		t.Fatalf("SetPaused: %v", err)
	}
	if on, err := cli.Sounds(); err != nil || !on {
		t.Fatalf("Sounds = (%v, %v), want (true, nil)", on, err)
	}
	if on, err := cli.LiveTextInApp(); err != nil || !on {
		t.Fatalf("LiveTextInApp = (%v, %v), want (true, nil)", on, err)
	}
	if cs, err := cli.CleanupStatus(); err != nil || cs != "ready" {
		t.Fatalf("CleanupStatus = (%q, %v), want (ready, nil)", cs, err)
	}
	stats, err := cli.Stats()
	if err != nil {
		t.Fatalf("Stats: %v", err)
	}
	if stats.RSS != 42*1024*1024 || stats.Model != "nemotron-0.6b" || len(stats.Latencies) != 2 {
		t.Fatalf("unexpected Stats: %+v", stats)
	}

	// Server-push events.
	ev := srv.Events()
	ev.StateChanged(dictation.Listening)
	ev.Level(0.42)
	ev.LiveText("hello world")
	ev.CloudChosen("openai", "")
	srv.StyleChosen("email")
	ev.Error("mic", "no input")
	ev.Finished(dictation.Result{
		ID:              7,
		Text:            "Hello world.",
		InsertionMethod: "paste",
		Timings:         dictation.Timings{ReleaseToText: 180 * time.Millisecond},
	})

	select {
	case got := <-stateCh:
		if got != dictation.Listening {
			t.Fatalf("StateChanged = %q", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting for StateChanged")
	}
	select {
	case got := <-levelCh:
		if got != 0.42 {
			t.Fatalf("Level = %v", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting for Level")
	}
	select {
	case got := <-liveCh:
		if got != "hello world" {
			t.Fatalf("LiveText = %q", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting for LiveText")
	}
	select {
	case got := <-cloudCh:
		if got != [2]string{"openai", ""} {
			t.Fatalf("CloudChosen = %v", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting for CloudChosen")
	}
	select {
	case got := <-styleCh:
		if got != "email" {
			t.Fatalf("StyleChosen = %q", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting for StyleChosen")
	}
	select {
	case got := <-errCh:
		if got != [2]string{"mic", "no input"} {
			t.Fatalf("Error = %v", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting for Error")
	}
	select {
	case got := <-finCh:
		if got.ID != 7 || got.Text != "Hello world." || got.InsertionMethod != "paste" || got.Timings.ReleaseToText != 180*time.Millisecond {
			t.Fatalf("Finished = %+v", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting for Finished")
	}

	// Shutdown RPC.
	if err := cli.Shutdown(); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	select {
	case <-shutdownCh:
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting for Shutdown callback")
	}
}

type fakeHistory struct {
	mu      sync.Mutex
	entries map[int64]history.Entry
}

func (f *fakeHistory) List(limit int) ([]history.Entry, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]history.Entry, 0, len(f.entries))
	for _, e := range f.entries {
		out = append(out, e)
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out, nil
}

func (f *fakeHistory) Search(query string, limit int) ([]history.Entry, error) {
	return f.List(limit)
}

func (f *fakeHistory) Get(id int64) (history.Entry, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	e, ok := f.entries[id]
	if !ok {
		return history.Entry{}, history.ErrNotFound
	}
	return e, nil
}

func (f *fakeHistory) Delete(id int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.entries[id]; !ok {
		return history.ErrNotFound
	}
	delete(f.entries, id)
	return nil
}

type fakeSwitcher struct {
	mu      sync.Mutex
	models  []dictation.ModelInfo
	useErr  error
	reloads int
}

func (f *fakeSwitcher) Models() []dictation.ModelInfo {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]dictation.ModelInfo, len(f.models))
	copy(out, f.models)
	return out
}

func (f *fakeSwitcher) Use(id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.useErr != nil {
		return f.useErr
	}
	for i := range f.models {
		f.models[i].Selected = f.models[i].ID == id
	}
	return nil
}

func (f *fakeSwitcher) Reload() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.useErr != nil {
		return f.useErr
	}
	f.reloads++
	return nil
}

func TestUnixHistoryModelsConfigStylesAndErrors(t *testing.T) {
	sock := shortTempSock(t)
	srv, err := ipc.NewUnixServer(sock)
	if err != nil {
		t.Fatalf("NewUnixServer: %v", err)
	}
	defer srv.Close()

	b := &fakeBackend{state: dictation.Idle}
	srv.Serve(b, nil)

	cli, err := ipc.DialUnix(sock)
	if err != nil {
		t.Fatalf("DialUnix: %v", err)
	}
	defer cli.Close()

	// History off initially.
	if _, err := cli.History(10); !errors.Is(err, ipc.ErrHistoryOff) {
		t.Fatalf("History when off = %v, want ErrHistoryOff", err)
	}

	fh := &fakeHistory{entries: map[int64]history.Entry{
		1: {ID: 1, Time: time.UnixMilli(1700000000000), Text: "Hello", Model: "nemotron", Latency: 150 * time.Millisecond},
	}}
	srv.SetHistory(fh)

	es, err := cli.History(10)
	if err != nil || len(es) != 1 || es[0].Text != "Hello" {
		t.Fatalf("History = (%+v, %v)", es, err)
	}
	if _, err := cli.GetHistory(999); !errors.Is(err, history.ErrNotFound) {
		t.Fatalf("GetHistory(999) = %v, want ErrNotFound", err)
	}
	if err := cli.DeleteHistory(1); err != nil {
		t.Fatalf("DeleteHistory: %v", err)
	}

	// Models & ReloadDictionary.
	modelCh := make(chan string, 2)
	cfgCh := make(chan struct{}, 2)
	unsub, err := cli.Subscribe(ipc.ServiceEvents{
		ModelChanged:  func(id string) { modelCh <- id },
		ConfigChanged: func() { cfgCh <- struct{}{} },
	})
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}
	defer unsub()

	sw := &fakeSwitcher{models: []dictation.ModelInfo{
		{ID: "nemotron", Name: "Nemotron", Installed: true, Streaming: true, Selected: true},
		{ID: "parakeet", Name: "Parakeet", Installed: true, Streaming: false, Selected: false},
	}}
	srv.SetModels(sw)
	ms, err := cli.Models()
	if err != nil || len(ms) != 2 {
		t.Fatalf("Models = (%+v, %v)", ms, err)
	}
	if err := cli.UseModel("parakeet"); err != nil {
		t.Fatalf("UseModel: %v", err)
	}
	select {
	case id := <-modelCh:
		if id != "parakeet" {
			t.Fatalf("ModelChanged = %q", id)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting for ModelChanged")
	}

	sw.useErr = dictation.ErrBusy
	if err := cli.UseModel("nemotron"); !errors.Is(err, ipc.ErrBusy) {
		t.Fatalf("UseModel busy = %v, want ErrBusy", err)
	}
	if err := cli.ReloadDictionary(); !errors.Is(err, ipc.ErrBusy) {
		t.Fatalf("ReloadDictionary busy = %v, want ErrBusy", err)
	}

	// Config reload & TryStyle.
	srv.SetConfigReloader(func() error { return nil })
	if err := cli.ReloadConfig(); err != nil {
		t.Fatalf("ReloadConfig: %v", err)
	}
	select {
	case <-cfgCh:
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting for ConfigChanged")
	}

	srv.SetStyleTrier(func(styleJSON, transcript string) (string, string, error) {
		return "Cleaned: " + transcript, "pass", nil
	})
	txt, verdict, err := cli.TryStyle(`{"id":"email"}`, "um hello")
	if err != nil || txt != "Cleaned: um hello" || verdict != "pass" {
		t.Fatalf("TryStyle = (%q, %q, %v)", txt, verdict, err)
	}
}

func TestUnixSingleInstanceAndStaleSocket(t *testing.T) {
	sock := shortTempSock(t)

	// Dialing before server starts reports unavailable.
	if _, err := ipc.DialUnix(sock); !ipc.IsUnavailable(err) {
		t.Fatalf("DialUnix before start = %v, want IsUnavailable=true", err)
	}

	srv1, err := ipc.NewUnixServer(sock)
	if err != nil {
		t.Fatalf("NewUnixServer 1: %v", err)
	}
	// Second server on same live socket must fail.
	if _, err := ipc.NewUnixServer(sock); err == nil {
		t.Fatal("expected second NewUnixServer on live socket to fail")
	}
	_ = srv1.Close()

	// Stale file left behind should be cleaned up and replaced cleanly.
	if err := os.WriteFile(sock, []byte("stale"), 0o600); err != nil {
		t.Fatalf("write stale file: %v", err)
	}
	srv2, err := ipc.NewUnixServer(sock)
	if err != nil {
		t.Fatalf("NewUnixServer over stale file: %v", err)
	}
	_ = srv2.Close()
}
