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
	"os"
	"path/filepath"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/chirag3003/dictation/internal/audio"
	"github.com/chirag3003/dictation/internal/dbusapi"
	"github.com/chirag3003/dictation/internal/hub"
	"github.com/chirag3003/dictation/internal/models"
	"github.com/chirag3003/dictation/internal/paths"
	"github.com/chirag3003/dictation/internal/style"
)

//go:embed frontend
var assets embed.FS

const (
	appID   = "io.github.chirag3003.Dictation.Hub"
	extUUID = "dictation@chirag3003.github.io"
)

// HubService is what the frontend calls, as main.HubService.<Method>.
type HubService struct {
	history  *hub.History
	settings *hub.Settings
	dict     *hub.Dictionary
	styles   *hub.Styles
	setup    *hub.Setup
	provs    *hub.Providers
	stages   *hub.Stages
	app      *application.App
	win      *application.WebviewWindow
}

// Settings returns the current settings.
func (s *HubService) Settings() (hub.Values, error) { return s.settings.Get() }

// Summary returns the hotkey and Cleanup mode, cheaply, for the sidebar
// and Home.
func (s *HubService) Summary() (hub.Summary, error) { return s.settings.Summary() }

// SetSetting changes one setting by its config key.
func (s *HubService) SetSetting(key, value string) (hub.Result, error) {
	return s.settings.Set(key, value)
}

// SetHotkey changes the extension's hotkey.
func (s *HubService) SetHotkey(accel string) error { return s.settings.SetHotkey(accel) }

// Models lists the speech models with download progress.
func (s *HubService) Models() ([]hub.Model, error) { return s.settings.Models() }

// DownloadModel starts downloading a speech model.
func (s *HubService) DownloadModel(id string) error { return s.settings.Download(id) }

// DeleteModel removes a downloaded speech model.
func (s *HubService) DeleteModel(id string) error { return s.settings.Delete(id) }

// UseModel selects a speech model.
func (s *HubService) UseModel(id string) error { return s.settings.Use(id) }

// CleanupModels lists the Cleanup LLMs with VRAM, speed and download state.
func (s *HubService) CleanupModels() ([]hub.CleanupModel, error) { return s.settings.CleanupModels() }

// DownloadCleanupModel starts downloading a Cleanup LLM.
func (s *HubService) DownloadCleanupModel(id string) error { return s.settings.DownloadCleanup(id) }

// DeleteCleanupModel removes a downloaded Cleanup LLM.
func (s *HubService) DeleteCleanupModel(id string) error { return s.settings.DeleteCleanup(id) }

// UseCleanupModel selects the Cleanup LLM.
func (s *HubService) UseCleanupModel(id string) error { return s.settings.UseCleanup(id) }

// SetupStatus reports whether first-run setup is done and the extension's state.
func (s *HubService) SetupStatus() hub.SetupStatus { return s.setup.Status() }

// FinishSetup records that first-run setup was completed.
func (s *HubService) FinishSetup() error { return s.setup.MarkDone() }

// EnableExtension turns the GNOME Shell extension on for this user.
func (s *HubService) EnableExtension() (hub.ExtStatus, error) { return s.setup.EnableExtension() }

// StartMicTest opens a microphone ("" for the default) for the level meter.
func (s *HubService) StartMicTest(device string) error { return s.setup.StartMicTest(device) }

// MicLevel is the mic test's current level.
func (s *HubService) MicLevel() float64 { return s.setup.MicLevel() }

// StopMicTest closes the mic test.
func (s *HubService) StopMicTest() { s.setup.StopMicTest() }

// Dictionary lists the Personal dictionary.
func (s *HubService) Dictionary() ([]hub.DictEntry, error) { return s.dict.List() }

// AddWord adds a Personal dictionary entry; boost 0 is the default.
func (s *HubService) AddWord(phrase string, boost float64) (hub.Result, error) {
	return s.dict.Add(phrase, boost)
}

// EditWord replaces the Personal dictionary entry old.
func (s *HubService) EditWord(old, phrase string, boost float64) (hub.Result, error) {
	return s.dict.Edit(old, phrase, boost)
}

// RemoveWord deletes a Personal dictionary entry.
func (s *HubService) RemoveWord(phrase string) (hub.Result, error) { return s.dict.Remove(phrase) }

// Styles lists the Styles in priority order.
func (s *HubService) Styles() (hub.StylesPage, error) { return s.styles.List() }

// SaveStyles replaces every Style, in the given order.
func (s *HubService) SaveStyles(ss []style.Style) (hub.Result, error) { return s.styles.Save(ss) }

// AddStyle adds an empty Style before Default and returns its id.
func (s *HubService) AddStyle(name string) (string, error) { return s.styles.Add(name) }

// DeleteStyle removes a Style the user added.
func (s *HubService) DeleteStyle(id string) (hub.Result, error) { return s.styles.Delete(id) }

// ResetStyle restores a built-in Style to its shipped version.
func (s *HubService) ResetStyle(id string) (hub.Result, error) { return s.styles.Reset(id) }

// TryStyle runs a typed Transcript through a Style.
func (s *HubService) TryStyle(st style.Style, transcript string) (hub.TryResult, error) {
	return s.styles.Try(st, transcript)
}

// ProvidersPage lists the Provider presets and the Providers set up.
func (s *HubService) ProvidersPage() (hub.ProvidersPage, error) { return s.provs.Page() }

// AddProvider sets up a Provider and saves its key in the keyring.
func (s *HubService) AddProvider(preset, name, baseURL, key string) (hub.KeyResult, error) {
	return s.provs.Add(preset, name, baseURL, key)
}

// ReplaceProviderKey saves a new key for a Provider.
func (s *HubService) ReplaceProviderKey(id, key string) (hub.KeyResult, error) {
	return s.provs.ReplaceKey(id, key)
}

// TestProvider checks a Provider's key.
func (s *HubService) TestProvider(id string) (hub.KeyResult, error) { return s.provs.Test(id) }

// RemoveProvider deletes a Provider and its key.
func (s *HubService) RemoveProvider(id string) error { return s.provs.Remove(id) }

// ProviderModels lists a Provider's models for a stage.
func (s *HubService) ProviderModels(id, stage string) ([]string, error) {
	return s.provs.Models(id, stage)
}

// StagePage returns a stage's ("speech" or "cleanup") Local/Cloud switch.
func (s *HubService) StagePage(stage string) (hub.StagePage, error) { return s.stages.Page(stage) }

// SetStage switches a stage between Local and Cloud.
func (s *HubService) SetStage(stage, mode, provider, model string) (hub.Result, error) {
	return s.stages.Set(stage, mode, provider, model)
}

// GiveStageConsent records consent to send a stage's data to a Provider.
func (s *HubService) GiveStageConsent(stage, provider string) error {
	return s.stages.Consent(stage, provider)
}

// InstalledApps lists the desktop apps, for the Style match picker.
func (s *HubService) InstalledApps() []hub.InstalledApp { return hub.InstalledApps() }

// List returns the History page for query (blank lists the newest).
func (s *HubService) List(query string) (hub.Page, error) { return s.history.List(query) }

// Delete removes a History entry.
func (s *HubService) Delete(id int64) error { return s.history.Delete(id) }

// Reinsert places a History entry's text in the focused app. The window
// was hidden to hand focus back, so on success the Hub quits rather than
// keep WebKit (about 200 MB) resident until its next launch; on failure
// it shows itself again with the error.
func (s *HubService) Reinsert(id int64) (string, error) {
	method, err := s.history.Reinsert(id)
	if err != nil {
		if s.win != nil {
			s.win.Show()
		}
		return "", err
	}
	go func() {
		time.Sleep(100 * time.Millisecond) // let the reply reach the page
		s.app.Quit()
	}()
	return method, nil
}

// Copy puts a History entry's final text on the clipboard.
func (s *HubService) Copy(id int64) error { return s.copy(s.history.Text(id)) }

// CopyTranscript puts a History entry's raw Transcript on the clipboard.
func (s *HubService) CopyTranscript(id int64) error { return s.copy(s.history.Transcript(id)) }

func (s *HubService) copy(text string, err error) error {
	if err != nil {
		return err
	}
	s.app.Clipboard.SetText(text)
	return nil
}

func main() {
	var svc hub.Service
	var cfgSvc hub.ConfigService
	var dictSvc hub.DictionaryService
	var styleSvc hub.StyleService
	var ins hub.Inserter
	var provSvc hub.ProviderService
	var stageSvc hub.StageService
	var ext hub.Extensions
	if conn, err := dbus.ConnectSessionBus(); err != nil {
		log.Printf("session bus: %v", err)
	} else {
		c := dbusapi.NewClient(conn)
		svc, cfgSvc, dictSvc, styleSvc, provSvc, stageSvc, ins = c, c, c, c, c, c, dbusapi.NewShell(conn)
		ext = hub.ShellExtensions{Conn: conn}
	}
	web, err := fs.Sub(assets, "frontend")
	if err != nil {
		log.Fatal(err)
	}
	var hotkey hub.Hotkey
	if dir := extensionSchemas(); dir != "" {
		hotkey = hub.ExtensionHotkey{SchemaDir: dir}
	}
	hs := &HubService{
		history: hub.NewHistory(svc, ins),
		settings: hub.NewSettings(paths.ConfigFile(), cfgSvc, models.Store{Root: paths.ModelsDir()},
			hotkey, audio.CaptureDevices),
		dict:   hub.NewDictionary(paths.DictionaryFile(), dictSvc),
		provs:  hub.NewProviders(provSvc),
		stages: hub.NewStages(stageSvc),
		styles: hub.NewStyles(paths.StylesFile(), paths.ConfigFile(), styleSvc),
		setup: hub.NewSetup(paths.SetupDoneFile(), ext, extUUID,
			func() bool { return extensionSchemas() != "" },
			func(device string) hub.MicSource { return &audio.Mic{Device: device} }),
	}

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
		Title:     "Dictation",
		Width:     1100,
		Height:    740,
		MinWidth:  760,
		MinHeight: 520,
		Frameless: true, // ADR 0006: the page draws its own title bar
	})
	hs.win = win
	// Re-insert: hide the Hub so focus returns to the app the user was
	// in, give the Shell a moment to move focus, then insert (and quit;
	// see Reinsert).
	hs.history.BeforeInsert = func() {
		win.Hide()
		time.Sleep(300 * time.Millisecond)
	}
	defer hs.setup.StopMicTest()
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}

// extensionSchemas finds the compiled schemas of the installed extension,
// the user's copy first; "" when it is not installed.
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

// SetupPlan says which models first-run setup still has to download.
func (s *HubService) SetupPlan() (hub.SetupPlan, error) { return s.stages.SetupPlan() }
