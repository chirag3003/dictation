//go:build linux

// Command dictation-hub-bridge is the Hub's sidecar (ADR 0008): it wraps
// the Go Hub logic in internal/hub and the background service's D-Bus
// API, and speaks JSON-RPC 2.0 on stdin/stdout, one message per line,
// with logs on stderr. Rust (apps/desktop/src-tauri) spawns it next to the
// Tauri Hub. There is no Wails or GTK here: the sidecar must run wherever
// the Hub runs.
//
// The sidecar exits cleanly when its stdin closes, so a crashed Hub never
// leaves anything open (ADR 0008).
package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/chirag3003/dictation/internal/audio"
	"github.com/chirag3003/dictation/internal/bridge"
	"github.com/chirag3003/dictation/internal/dbusapi"
	"github.com/chirag3003/dictation/internal/hub"
	"github.com/chirag3003/dictation/internal/models"
	"github.com/chirag3003/dictation/internal/paths"
)

// version is what platform.info reports; set at build time with
// -ldflags "-X main.version=...".
var version = "dev"

const (
	extUUID = "dictation@chirag3003.github.io"
	// stateEvery is how often the sidecar re-checks whether Dictation's
	// background service is there, so the status card recovers by itself.
	stateEvery = 2 * time.Second
	// downloadEvery is how often download progress is polled and pushed
	// as models.progress, as the Wails Hub polls it.
	downloadEvery = 700 * time.Millisecond
)

func main() {
	log.SetPrefix("dictation-hub-bridge: ")
	log.SetFlags(log.LstdFlags)
	log.SetOutput(os.Stderr)

	// Without a session bus every method reports what it would report
	// with Dictation stopped, exactly as the Wails Hub does.
	var svc hub.Service
	var cfg hub.ConfigService
	var dictSvc hub.DictionaryService
	var styleSvc hub.StyleService
	var provSvc hub.ProviderService
	var stageSvc hub.StageService
	var ins hub.Inserter
	var ext hub.Extensions
	if conn, err := dbus.ConnectSessionBus(); err != nil {
		log.Printf("session bus: %v", err)
	} else {
		c := dbusapi.NewClient(conn)
		svc, cfg, dictSvc, styleSvc, provSvc, stageSvc, ins, ext = c, c, c, c, c, c, dbusapi.NewShell(conn), hub.ShellExtensions{Conn: conn}
		defer conn.Close()
	}
	var hotkey hub.Hotkey
	if dir := extensionSchemas(); dir != "" {
		hotkey = hub.ExtensionHotkey{SchemaDir: dir}
	}
	setup := hub.NewSetup(paths.SetupDoneFile(), ext, extUUID,
		func() bool { return extensionSchemas() != "" },
		func(device string) hub.MicSource { return &audio.Mic{Device: device} })
	defer setup.StopMicTest() // stdin closing must release the microphone (ADR 0008)

	settings := hub.NewSettings(paths.ConfigFile(), cfg, models.Store{Root: paths.ModelsDir()},
		hotkey, audio.CaptureDevices)
	srv := bridge.New(bridge.Hub{
		History:       hub.NewHistory(svc, ins),
		Settings:      settings,
		Config:        settings,
		Mic:           setup,
		Setup:         setup,
		Dictionary:    hub.NewDictionary(paths.DictionaryFile(), dictSvc),
		Models:        settings, // Speech and Cleanup models
		Styles:        hub.NewStyles(paths.StylesFile(), paths.ConfigFile(), styleSvc),
		Providers:     hub.NewProviders(provSvc),
		Stages:        hub.NewStages(stageSvc),
		InstalledApps: hub.InstalledApps,
		Version:       version,
	}, os.Stderr)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go srv.WatchState(ctx, stateEvery)
	go srv.WatchDownloads(ctx, downloadEvery)

	// Serve returns nil when the Hub closes its stdin: clean exit.
	if err := srv.Serve(ctx, os.Stdin, os.Stdout); err != nil {
		log.Fatal(err)
	}
}

// extensionSchemas finds the compiled schemas of the installed GNOME
// Shell extension, the user's copy first; "" when it is not installed.
// The same lookup the Wails Hub does.
func extensionSchemas() string {
	dirs := []string{}
	if d, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(d, ".local/share/gnome-shell/extensions", extUUID, "schemas"))
	}
	dirs = append(dirs, filepath.Join("/usr/share/gnome-shell/extensions", extUUID, "schemas"))
	for _, d := range dirs {
		if _, err := os.Stat(filepath.Join(d, "gschemas.compiled")); err == nil {
			return d
		}
	}
	return ""
}
