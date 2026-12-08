//go:build gtk3

// Build with -tags gtk3 (see the Makefile): Wails v3 defaults to GTK4 and
// WebKitGTK 6.0, and the Hub targets GTK3 and WebKitGTK 4.1.

// Command dictation-hub is the Hub: the window for settings and Dictation
// history. It is a thin Wails v3 client of the background service over
// D-Bus (ADR 0003); the logic it needs lives in internal/hub.
package main

import (
	"embed"
	"io/fs"
	"log"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/chirag3003/dictation/internal/dbusapi"
	"github.com/chirag3003/dictation/internal/hub"
)

//go:embed frontend
var assets embed.FS

const appID = "io.github.chirag3003.Dictation.Hub"

// HubService is what the frontend calls, as main.HubService.<Method>.
type HubService struct {
	history *hub.History
	app     *application.App
}

// List returns the History page for query (blank lists the newest).
func (s *HubService) List(query string) (hub.Page, error) { return s.history.List(query) }

// Delete removes a History entry.
func (s *HubService) Delete(id int64) error { return s.history.Delete(id) }

// Reinsert places a History entry's text in the focused app.
func (s *HubService) Reinsert(id int64) (string, error) { return s.history.Reinsert(id) }

// Copy puts a History entry's text on the clipboard.
func (s *HubService) Copy(id int64) error {
	text, err := s.history.Text(id)
	if err != nil {
		return err
	}
	s.app.Clipboard.SetText(text)
	return nil
}

func main() {
	var svc hub.Service
	var ins hub.Inserter
	if conn, err := dbus.ConnectSessionBus(); err != nil {
		log.Printf("session bus: %v", err)
	} else {
		svc, ins = dbusapi.NewClient(conn), dbusapi.NewShell(conn)
	}
	web, err := fs.Sub(assets, "frontend")
	if err != nil {
		log.Fatal(err)
	}
	hs := &HubService{history: hub.NewHistory(svc, ins)}

	var win *application.WebviewWindow
	app := application.New(application.Options{
		Name:     "Dictation",
		Services: []application.Service{application.NewService(hs)},
		Assets:   application.AssetOptions{Handler: application.AssetFileServerFS(web)},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: appID,
			OnSecondInstanceLaunch: func(application.SecondInstanceData) {
				if win != nil {
					win.Show()
					win.Focus()
				}
			},
		},
	})
	hs.app = app
	win = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:  "Dictation",
		Width:  900,
		Height: 640,
	})
	// Re-insert: hide the Hub so focus returns to the app the user was
	// in, give the Shell a moment to move focus, then insert. The window
	// comes back on the next launch (single instance).
	hs.history.BeforeInsert = func() {
		win.Hide()
		time.Sleep(300 * time.Millisecond)
	}
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
