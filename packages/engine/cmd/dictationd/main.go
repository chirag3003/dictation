//go:build linux

// Command dictationd is the per-user background service: it keeps the speech
// model loaded, owns the mic and serves Dictations over D-Bus (ADR 0003).
package main

import (
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/chirag3003/dictation/internal/audio"
	"github.com/chirag3003/dictation/internal/config"
	"github.com/chirag3003/dictation/internal/dbusapi"
	"github.com/chirag3003/dictation/internal/desktop/evdev"
	"github.com/chirag3003/dictation/internal/desktop/portal"
	"github.com/chirag3003/dictation/internal/dictation"
	"github.com/chirag3003/dictation/internal/dictionary"
	"github.com/chirag3003/dictation/internal/format"
	"github.com/chirag3003/dictation/internal/history"
	"github.com/chirag3003/dictation/internal/keystore"
	"github.com/chirag3003/dictation/internal/llmserver"
	"github.com/chirag3003/dictation/internal/models"
	"github.com/chirag3003/dictation/internal/netstate"
	"github.com/chirag3003/dictation/internal/paths"
	"github.com/chirag3003/dictation/internal/procstat"
	"github.com/chirag3003/dictation/internal/provider"
	"github.com/chirag3003/dictation/internal/stt"
	"github.com/chirag3003/dictation/internal/style"
)

// ErrInsert is the Error code sent when Insertion fails, e.g. because the
// GNOME extension is not running.
const ErrInsert = "insert"

func main() {
	log.SetFlags(0) // journald adds timestamps
	if err := run(); err != nil {
		log.Fatalf("dictationd: %v", err)
	}
}

func run() error {
	started := time.Now()
	testWAV := flag.String("test-wav", "", "for end-to-end tests: play this 16 kHz mono WAV instead of the mic")
	flag.Parse()
	cfg, err := config.Load(paths.ConfigFile())
	if err != nil {
		return err
	}
	m, ok := models.Lookup(cfg.Model)
	if !ok {
		return fmt.Errorf("unknown model %q in config", cfg.Model)
	}
	store := models.Store{Root: paths.ModelsDir()}
	hotwords := func() []stt.Hotword {
		es, err := dictionary.Load(paths.DictionaryFile())
		if err != nil {
			log.Printf("personal dictionary not applied: %v", err)
			return nil
		}
		if len(es) > 0 {
			log.Printf("applying %d personal dictionary entries", len(es))
		}
		return dictionary.Hotwords(es)
	}
	load := dictation.Loader(store, cfg.NumThreads, hotwords)
	cloudSpeech := cfg.Effective(provider.Speech).Mode == config.Cloud
	if !cloudSpeech && !dictation.Ready(store, m) {
		return fmt.Errorf("model %s is not installed; run: dictation models pull %s (non-streaming models also need %s)",
			m.ID, m.ID, models.SileroVAD.ID)
	}

	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return err
	}
	defer conn.Close()
	// Portals need the app id registered before any other portal call.
	if err := portal.Register(conn, portal.AppID); err != nil {
		log.Printf("portal registry: %v (fallback without the extension may not work)", err)
	}
	srv, err := dbusapi.NewServer(conn)
	if err != nil {
		return err
	}
	// Providers (ADR 0007): settings in the config file, keys only in the
	// keyring. Nothing reaches the network until the user adds one.
	keys := keystore.SecretService{Conn: conn}
	srv.SetProviders(&provider.Registry{
		Config: config.ProviderFile(paths.ConfigFile()),
		Keys:   keys,
		InUse: func(id string) string {
			c, err := config.Load(paths.ConfigFile())
			if err != nil {
				return ""
			}
			return c.StageUsing(id)
		},
	})
	srv.SetStageConfig(paths.ConfigFile())
	// The offline check of Cloud speech reads NetworkManager on the system
	// bus; without one, the system counts as online.
	sysBus, err := dbus.ConnectSystemBus()
	if err != nil {
		log.Printf("system bus: %v (the offline check for Cloud speech is off)", err)
		sysBus = nil
	} else {
		defer sysBus.Close()
	}
	speech := speechStage{keys: keys, network: netstate.NetworkManager{Conn: sysBus},
		hotwords: hotwords, status: srv.SetStageStatus}
	// Claim the name before loading, so a second instance exits at once and
	// clients get NotReady instead of auto-starting another one.
	if err := srv.RequestName(); err != nil {
		return err
	}

	// Load speech in the background while the Cleanup LLM starts below:
	// one is CPU work, the other mostly disk and GPU, so they overlap.
	type loaded struct {
		engine stt.Engine
		err    error
	}
	sttDone := make(chan loaded, 1)
	go func() {
		if cloudSpeech {
			// Cloud speech: the Local model is never loaded (ADR 0007).
			e, err := speech.cloudEngine(cfg)
			if err == nil {
				where := e.(stt.Remote).Where()
				log.Printf("speech in the Cloud with %s", where)
				speech.report("ready (" + where + ")")
				sttDone <- loaded{e, nil}
				return
			}
			log.Printf("Cloud speech unavailable, loading %s: %v", m.ID, err)
			speech.report("error: " + err.Error())
		}
		t0 := time.Now()
		e, err := load(m)
		if err == nil {
			logLoaded(m.ID, time.Since(t0))
		}
		sttDone <- loaded{e, err}
	}()

	shell := dbusapi.NewShell(conn)
	llm := &llmCleanup{
		store: store, keys: keys, status: srv.SetCleanupStatus, chosen: srv.StyleChosen,
		prober: &llmserver.Prober{File: paths.LlamaProbeFile()},
		focused: func() (style.App, error) {
			if !shell.Running() {
				return style.App{}, errors.New("extension not running")
			}
			a, err := shell.FocusedApp()
			return style.App{ID: a.ID, WMClass: a.WMClass, Title: a.Title}, err
		},
	}
	loadStyles := func(c config.Config) error {
		ss, err := style.Load(paths.StylesFile(), style.Legacy{Formatting: c.Formatting, Rewrites: c.CleanupRewrites})
		if err != nil {
			return err
		}
		llm.setStyles(ss)
		return nil
	}
	if err := loadStyles(cfg); err != nil {
		log.Printf("Styles not applied: %v", err)
	}
	llm.set(cfg)
	defer llm.stop()
	srv.SetStyleTrier(llm.try)

	ld := <-sttDone
	if ld.err != nil {
		return ld.err
	}
	engine := ld.engine

	// hist is nil while History is off; the config reloader may swap it.
	var histMu sync.Mutex
	var hist *history.Store
	histOn, histRetention := false, time.Duration(0)
	setHistory := func(on bool, retention time.Duration) error {
		histMu.Lock()
		defer histMu.Unlock()
		if on == histOn && retention == histRetention {
			return nil
		}
		var h *history.Store
		if on {
			var err error
			if h, err = history.Open(paths.HistoryFile(), retention); err != nil {
				return fmt.Errorf("opening history: %w", err)
			}
		}
		if hist != nil {
			hist.Close()
		}
		hist, histOn, histRetention = h, on, retention
		if h == nil {
			srv.SetHistory(nil) // a nil *Store would not read as off
		} else {
			srv.SetHistory(h)
		}
		return nil
	}
	if err := setHistory(cfg.History, cfg.HistoryRetention()); err != nil {
		return err
	}
	defer setHistory(false, 0)
	// targetApps holds the pending focused-app lookup started at Insertion,
	// by Dictation ID, until the Dictation is saved to History. The lookup
	// runs concurrently so it neither delays Insertion nor counts toward the
	// measured latency.
	var targetMu sync.Mutex
	targetApps := map[uint64]chan string{}

	events := srv.Events()
	emitFinished := events.Finished
	events.Finished = func(r dictation.Result) {
		targetMu.Lock()
		appCh := targetApps[r.ID]
		delete(targetApps, r.ID)
		targetMu.Unlock()
		if r.Text != "" {
			now := time.Now()
			save := func() {
				app := ""
				if appCh != nil {
					app = <-appCh
				}
				histMu.Lock()
				defer histMu.Unlock()
				if hist == nil {
					return
				}
				_, err := hist.Add(history.Entry{
					Time: now, Transcript: r.Transcript, Text: r.Text, Model: r.Model,
					Latency: r.Timings.ReleaseToText, InsertionMethod: r.InsertionMethod, TargetApp: app, Style: r.Style,
					SpeechCloud: r.SpeechCloud, CleanupCloud: r.CleanupCloud,
				})
				if err != nil {
					log.Printf("saving dictation %d to history: %v", r.ID, err)
				}
			}
			if appCh != nil {
				go save() // wait for the lookup off the Dictation path
			} else {
				save()
			}
		}
		t := r.Timings
		log.Printf("dictation %d: %d chars, audio %v, release-to-text %v (final decode %v, cleanup %v, insert %v via %q), %d buffers",
			r.ID, len(r.Text), r.Audio.Round(time.Millisecond),
			t.ReleaseToText.Round(100*time.Microsecond), t.FinalDecode.Round(100*time.Microsecond), t.Cleanup.Round(time.Microsecond),
			t.Insert.Round(100*time.Microsecond), r.InsertionMethod, len(t.ChunkDecodes))
		emitFinished(r)
	}
	emitError := events.Error
	events.Error = func(code, msg string) {
		log.Printf("error %s: %s", code, msg)
		emitError(code, msg)
	}

	var mic dictation.Mic = &audio.Mic{Device: cfg.Device}
	if *testWAV != "" {
		samples, rate, err := audio.ReadWAV(*testWAV)
		if err != nil {
			return err
		}
		if rate != stt.SampleRate {
			return fmt.Errorf("%s is %d Hz; need %d Hz", *testWAV, rate, stt.SampleRate)
		}
		mic = &audio.WAVMic{Samples: samples}
		log.Printf("test mode: playing %s instead of the mic", *testWAV)
	}

	emitState := events.StateChanged
	events.StateChanged = func(st dictation.State) {
		llm.setListening(st == dictation.Listening)
		emitState(st)
	}

	// Without the extension, Insertion falls back to the portals.
	fallback := &portal.Inserter{Conn: conn, Tokens: portal.TokenFile(paths.RemoteDesktopTokenFile())}
	defer fallback.Close()
	svc := dictation.NewService(engine, mic, dictation.ServiceOptions{
		Events:         events,
		TrailingAudio:  cfg.TrailingAudio(),
		WarmMic:        cfg.WarmMic(),
		TapThreshold:   cfg.TapThreshold(),
		PrepareCleanup: llm.prepare,
		CleanupCloud:   llm.cloudName,
		Finish: func(r dictation.Result) string {
			histMu.Lock()
			histOn := hist != nil
			histMu.Unlock()
			if histOn {
				ch := make(chan string, 1)
				targetMu.Lock()
				targetApps[r.ID] = ch
				targetMu.Unlock()
				go func() {
					app := ""
					if a, err := shell.FocusedApp(); err == nil {
						app = a.ID
						if app == "" {
							app = a.WMClass
						}
					}
					ch <- app
				}()
			}
			insert := shell.Insert
			running := shell.Running()
			if !running {
				insert = fallback.Insert
			}
			text, html := r.Text, ""
			if format.Formatted(text) {
				// Formatting: rich paste, except in terminals (one line).
				terminal := !running
				if running {
					a, err := shell.FocusedApp()
					terminal = err != nil || a.Terminal
				}
				text, html = format.ForInsertion(text, terminal)
			}
			if html != "" {
				insert = func(t string) (string, error) { return shell.InsertFormatted(t, html) }
			}
			method, err := insert(text)
			if err != nil {
				events.Error(ErrInsert, err.Error())
				return ""
			}
			return method
		},
	})
	// The Service may switch engines, so close whichever is loaded last.
	defer func() {
		svc.Close()
		svc.Engine().Close()
	}()
	switcher := &dictation.Switcher{
		Service: svc, Store: store,
		Load: func(m models.Model) (stt.Engine, error) {
			t0 := time.Now()
			e, err := load(m)
			if err == nil {
				logLoaded(m.ID, time.Since(t0))
			}
			return e, err
		},
		Persist:  func(id string) error { return config.SetModel(paths.ConfigFile(), id) },
		Hotwords: hotwords,
	}
	srv.SetModels(switcher)
	srv.SetSounds(cfg.Sounds)
	srv.SetLiveTextInApp(cfg.LiveTextInApp)
	rightCtrl := &rightCtrlMode{h: svc}
	rightCtrl.set(cfg.RightCtrl)
	defer rightCtrl.set(false)
	srv.Serve(svc, procstat.RSS)
	srv.SetConfigReloader(func() error {
		c, err := config.Load(paths.ConfigFile())
		if err != nil {
			return err
		}
		svc.SetSettings(dictation.Settings{
			TrailingAudio: c.TrailingAudio(), WarmMic: c.WarmMic(), TapThreshold: c.TapThreshold(),
		})
		srv.SetSounds(c.Sounds)
		srv.SetLiveTextInApp(c.LiveTextInApp)
		rightCtrl.set(c.RightCtrl)
		llm.set(c)
		if err := loadStyles(c); err != nil {
			return err
		}
		if err := setHistory(c.History, c.HistoryRetention()); err != nil {
			return err
		}
		if c.Device != cfg.Device || c.NumThreads != cfg.NumThreads {
			log.Printf("config reloaded; device and num_threads apply after a restart")
		} else {
			log.Printf("config reloaded")
		}
		// Last, so the other settings apply even when it fails: switching
		// back to a Local model that is not downloaded asks for it.
		if err := speech.apply(c, switcher); err != nil {
			log.Printf("speech stage: %v", err)
			return err
		}
		return nil
	})
	log.Printf("serving %s on the session bus, %v after start", dbusapi.BusName, time.Since(started).Round(time.Millisecond))

	// Without the extension the hotkey comes from the GlobalShortcuts portal.
	if !shell.Running() {
		gate := &portal.Gate{RepeatWindow: 100 * time.Millisecond}
		sc, err := portal.BindShortcuts(conn, "CTRL+ALT+d", gate, svc, func(err error) {
			log.Printf("portal hotkey: %v", err)
		})
		if err != nil {
			log.Printf("GNOME extension not running and portal shortcut unavailable: %v", err)
		} else {
			log.Printf("GNOME extension not running; hotkey from the GlobalShortcuts portal")
			defer sc.Close()
		}
	}

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	<-sig
	log.Print("shutting down")
	return nil
}

// logLoaded reports a speech model load and the memory left resident.
func logLoaded(id string, took time.Duration) {
	log.Printf("loaded %s in %v, RSS %.0f MB", id, took.Round(time.Millisecond), float64(procstat.RSS())/(1<<20))
}

// rightCtrlMode reads Right Ctrl from input devices while it is on, and
// stops reading them as soon as it is turned off.
type rightCtrlMode struct {
	h  evdev.Hotkey
	mu sync.Mutex
	w  *evdev.Watcher
}

func (m *rightCtrlMode) set(on bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	switch {
	case on && m.w == nil:
		w, err := evdev.Watch(m.h, func(err error) { log.Printf("right ctrl: %v", err) })
		if err != nil {
			log.Printf("right ctrl mode unavailable: %v", err)
			return
		}
		m.w = w
		log.Printf("right ctrl mode on")
	case !on && m.w != nil:
		m.w.Close()
		m.w = nil
		log.Printf("right ctrl mode off")
	}
}
