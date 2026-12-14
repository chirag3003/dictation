//go:build windows

// Command dictation-hub-bridge is the Hub's sidecar on Windows (ADR 0008,
// ADR 0009, ADR 0010). It connects to dictationd over the per-user Unix domain
// socket, serves the Hub JSON-RPC 2.0 API over stdin/stdout, handles tray
// control calls, and streams live Dictation events to Tauri for the Overlay
// and system tray.
package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/chirag3003/dictation/internal/audio"
	"github.com/chirag3003/dictation/internal/bridge"
	"github.com/chirag3003/dictation/internal/config"
	windesktop "github.com/chirag3003/dictation/internal/desktop/windows"
	"github.com/chirag3003/dictation/internal/dictation"
	"github.com/chirag3003/dictation/internal/history"
	"github.com/chirag3003/dictation/internal/hub"
	"github.com/chirag3003/dictation/internal/ipc"
	"github.com/chirag3003/dictation/internal/models"
	"github.com/chirag3003/dictation/internal/paths"
	"github.com/chirag3003/dictation/internal/provider"
)

var version = "dev"

const (
	stateEvery    = 2 * time.Second
	downloadEvery = 700 * time.Millisecond
)

// lazyClient transparently connects and reconnects to dictationd over AF_UNIX,
// so the bridge survives dictationd restarts and starts cleanly before
// dictationd has finished binding its socket.
type lazyClient struct {
	sock string

	mu     sync.Mutex
	client *ipc.UnixClient
	onConn func(*ipc.UnixClient)
}

func (l *lazyClient) get() (*ipc.UnixClient, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.client != nil {
		return l.client, nil
	}
	c, err := ipc.DialUnix(l.sock)
	if err != nil {
		return nil, err
	}
	l.client = c
	if l.onConn != nil {
		l.onConn(c)
	}
	return c, nil
}

func (l *lazyClient) reset(c *ipc.UnixClient) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.client == c {
		_ = c.Close()
		l.client = nil
	}
}

func (l *lazyClient) close() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.client != nil {
		_ = l.client.Close()
		l.client = nil
	}
}

func callWithReconnect[T any](l *lazyClient, fn func(*ipc.UnixClient) (T, error)) (T, error) {
	var zero T
	c, err := l.get()
	if err != nil {
		return zero, err
	}
	res, err := fn(c)
	if err != nil && ipc.IsUnavailable(err) {
		l.reset(c)
	}
	return res, err
}

func callErrWithReconnect(l *lazyClient, fn func(*ipc.UnixClient) error) error {
	c, err := l.get()
	if err != nil {
		return err
	}
	err = fn(c)
	if err != nil && ipc.IsUnavailable(err) {
		l.reset(c)
	}
	return err
}

// Implement hub.Service, ConfigService, DictionaryService, StyleService,
// ProviderService, StageService, and bridge.ServiceControlAPI.

func (l *lazyClient) History(limit int) ([]history.Entry, error) {
	return callWithReconnect(l, func(c *ipc.UnixClient) ([]history.Entry, error) { return c.History(limit) })
}
func (l *lazyClient) SearchHistory(q string, limit int) ([]history.Entry, error) {
	return callWithReconnect(l, func(c *ipc.UnixClient) ([]history.Entry, error) { return c.SearchHistory(q, limit) })
}
func (l *lazyClient) GetHistory(id int64) (history.Entry, error) {
	return callWithReconnect(l, func(c *ipc.UnixClient) (history.Entry, error) { return c.GetHistory(id) })
}
func (l *lazyClient) DeleteHistory(id int64) error {
	return callErrWithReconnect(l, func(c *ipc.UnixClient) error { return c.DeleteHistory(id) })
}
func (l *lazyClient) ReloadConfig() error {
	return callErrWithReconnect(l, func(c *ipc.UnixClient) error { return c.ReloadConfig() })
}
func (l *lazyClient) Models() ([]dictation.ModelInfo, error) {
	return callWithReconnect(l, func(c *ipc.UnixClient) ([]dictation.ModelInfo, error) { return c.Models() })
}
func (l *lazyClient) UseModel(id string) error {
	return callErrWithReconnect(l, func(c *ipc.UnixClient) error { return c.UseModel(id) })
}
func (l *lazyClient) CleanupStatus() (string, error) {
	return callWithReconnect(l, func(c *ipc.UnixClient) (string, error) { return c.CleanupStatus() })
}
func (l *lazyClient) ReloadDictionary() error {
	return callErrWithReconnect(l, func(c *ipc.UnixClient) error { return c.ReloadDictionary() })
}
func (l *lazyClient) TryStyle(styleJSON, transcript string) (string, string, error) {
	c, err := l.get()
	if err != nil {
		return "", "", err
	}
	t, v, err := c.TryStyle(styleJSON, transcript)
	if err != nil && ipc.IsUnavailable(err) {
		l.reset(c)
	}
	return t, v, err
}
func (l *lazyClient) Providers() ([]provider.Provider, error) {
	return callWithReconnect(l, func(c *ipc.UnixClient) ([]provider.Provider, error) { return c.Providers() })
}
func (l *lazyClient) ProviderPresets() ([]provider.Preset, error) {
	return callWithReconnect(l, func(c *ipc.UnixClient) ([]provider.Preset, error) { return c.ProviderPresets() })
}
func (l *lazyClient) AddProvider(preset provider.PresetID, name, baseURL, key string) (string, string, error) {
	c, err := l.get()
	if err != nil {
		return "", "", err
	}
	id, chk, err := c.AddProvider(preset, name, baseURL, key)
	if err != nil && ipc.IsUnavailable(err) {
		l.reset(c)
	}
	return id, chk, err
}
func (l *lazyClient) ReplaceProviderKey(id, key string) (string, error) {
	return callWithReconnect(l, func(c *ipc.UnixClient) (string, error) { return c.ReplaceProviderKey(id, key) })
}
func (l *lazyClient) RemoveProvider(id string) error {
	return callErrWithReconnect(l, func(c *ipc.UnixClient) error { return c.RemoveProvider(id) })
}
func (l *lazyClient) TestProvider(id string) (string, error) {
	return callWithReconnect(l, func(c *ipc.UnixClient) (string, error) { return c.TestProvider(id) })
}
func (l *lazyClient) ProviderModels(id string, st provider.Stage) ([]string, error) {
	return callWithReconnect(l, func(c *ipc.UnixClient) ([]string, error) { return c.ProviderModels(id, st) })
}
func (l *lazyClient) Stage(st provider.Stage) (ipc.StageInfo, error) {
	return callWithReconnect(l, func(c *ipc.UnixClient) (ipc.StageInfo, error) { return c.Stage(st) })
}
func (l *lazyClient) SetStage(st provider.Stage, s config.Stage) error {
	return callErrWithReconnect(l, func(c *ipc.UnixClient) error { return c.SetStage(st, s) })
}
func (l *lazyClient) GiveConsent(st provider.Stage, providerID string) error {
	return callErrWithReconnect(l, func(c *ipc.UnixClient) error { return c.GiveConsent(st, providerID) })
}
func (l *lazyClient) SetPaused(on bool) error {
	return callErrWithReconnect(l, func(c *ipc.UnixClient) error { return c.SetPaused(on) })
}
func (l *lazyClient) Shutdown() error {
	return callErrWithReconnect(l, func(c *ipc.UnixClient) error { return c.Shutdown() })
}

func main() {
	log.SetPrefix("dictation-hub-bridge: ")
	log.SetFlags(log.LstdFlags)
	log.SetOutput(os.Stderr)

	cli := &lazyClient{sock: paths.SocketFile()}
	defer cli.close()

	ins := windesktop.NewInserter(nil)
	hotkey := hub.ConfigHotkey{Path: paths.ConfigFile(), Service: cli}

	setup := hub.NewSetup(paths.SetupDoneFile(), nil, "",
		func() bool { return false },
		func(device string) hub.MicSource { return &audio.Mic{Device: device} })
	defer setup.StopMicTest()

	settings := hub.NewSettings(paths.ConfigFile(), cli, models.Store{Root: paths.ModelsDir()},
		hotkey, audio.CaptureDevices)

	winCaps := &bridge.Capabilities{
		HotkeyConfig:        true,
		FocusedAppDetection: true,
		FormattedInsertion:  true,
		InsertAgain:         true,
		GnomeExtension:      false,
		RightCtrl:           false,
		InstalledApps:       false,
		ServiceStartHint:    false,
	}

	srv := bridge.New(bridge.Hub{
		History:        hub.NewHistory(cli, ins),
		Settings:       settings,
		Config:         settings,
		Mic:            setup,
		Setup:          setup,
		Dictionary:     hub.NewDictionary(paths.DictionaryFile(), cli),
		Models:         settings,
		Styles:         hub.NewStyles(paths.StylesFile(), paths.ConfigFile(), cli),
		Providers:      hub.NewProviders(cli),
		Stages:         hub.NewStages(cli),
		InstalledApps:  func() []hub.InstalledApp { return []hub.InstalledApp{} },
		Capabilities:   winCaps,
		ServiceControl: cli,
		Version:        version,
	}, os.Stderr)

	cli.onConn = func(c *ipc.UnixClient) {
		if _, err := c.Subscribe(srv.OverlayEvents()); err != nil {
			log.Printf("subscribe overlay events: %v", err)
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Kick an initial connection attempt so live Overlay/Tray events flow
	// immediately even before the Hub window is opened.
	go func() {
		ticker := time.NewTicker(stateEvery)
		defer ticker.Stop()
		for {
			_, _ = cli.get()
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
	go srv.WatchState(ctx, stateEvery)
	go srv.WatchDownloads(ctx, downloadEvery)

	if err := srv.Serve(ctx, os.Stdin, os.Stdout); err != nil {
		log.Fatal(err)
	}
}

