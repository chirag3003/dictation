//go:build windows

// Command dictationd is the per-user background service on Windows (ADR 0003,
// ADR 0009, ADR 0010): it owns the microphone, loaded Speech and Cleanup
// models, global WH_KEYBOARD_LL hotkey, focused App detection, and Insertion,
// serving clients over a Unix domain socket with JSON-RPC 2.0.
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/chirag3003/dictation/internal/audio"
	"github.com/chirag3003/dictation/internal/config"
	windesktop "github.com/chirag3003/dictation/internal/desktop/windows"
	"github.com/chirag3003/dictation/internal/dictation"
	"github.com/chirag3003/dictation/internal/dictionary"
	"github.com/chirag3003/dictation/internal/format"
	"github.com/chirag3003/dictation/internal/history"
	"github.com/chirag3003/dictation/internal/ipc"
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

const ErrInsert = "insert"

func main() {
	log.SetPrefix("dictationd: ")
	log.SetFlags(log.LstdFlags)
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
		return dictionary.Hotwords(es)
	}
	load := dictation.Loader(store, cfg.NumThreads, hotwords)
	cloudSpeech := cfg.Effective(provider.Speech).Mode == config.Cloud

	// Bind the per-user Unix domain socket first so duplicate instances exit
	// immediately and clients see ErrNotReady while models load.
	srv, err := ipc.NewUnixServer(paths.SocketFile())
	if err != nil {
		return err
	}
	defer srv.Close()

	keys := keystore.NewCredentialManager()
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

	speech := speechStage{
		keys: keys, network: netstate.Windows{},
		hotwords: hotwords, status: srv.SetStageStatus,
	}

	type loaded struct {
		engine stt.Engine
		err    error
	}
	sttDone := make(chan loaded, 1)
	go func() {
		if cloudSpeech {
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
		if !dictation.Ready(store, m) {
			sttDone <- loaded{nil, fmt.Errorf("model %s is not installed", m.ID)}
			return
		}
		t0 := time.Now()
		e, err := load(m)
		if err == nil {
			logLoaded(m.ID, time.Since(t0))
		}
		sttDone <- loaded{e, err}
	}()

	llm := &llmCleanup{
		store: store, keys: keys, status: srv.SetCleanupStatus, chosen: srv.StyleChosen,
		prober: &llmserver.Prober{File: paths.LlamaProbeFile()},
		focused: func() (style.App, error) {
			f := windesktop.FocusedApp()
			if !f.HasFocus {
				return style.App{}, fmt.Errorf("no focused window")
			}
			return f.StyleApp(), nil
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
			srv.SetHistory(nil)
		} else {
			srv.SetHistory(h)
		}
		return nil
	}
	if err := setHistory(cfg.History, cfg.HistoryRetention()); err != nil {
		return err
	}
	defer setHistory(false, 0)

	var targetMu sync.Mutex
	targetApps := map[uint64]chan string{}

	var soundsOn atomic.Bool
	soundsOn.Store(cfg.Sounds)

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
				go save()
			} else {
				save()
			}
		}
		emitFinished(r)
	}
	emitError := events.Error
	events.Error = func(code, msg string) {
		log.Printf("error %s: %s", code, msg)
		emitError(code, msg)
	}

	var prevState dictation.State
	emitState := events.StateChanged
	events.StateChanged = func(st dictation.State) {
		llm.setListening(st == dictation.Listening)
		if soundsOn.Load() {
			if st == dictation.Listening && prevState != dictation.Listening {
				audio.PlayCue(true)
			} else if prevState == dictation.Listening && st != dictation.Listening {
				audio.PlayCue(false)
			}
		}
		prevState = st
		emitState(st)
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

	inserter := windesktop.NewInserter(func(msg string) {
		events.Error("info", msg)
	})

	svc := dictation.NewService(engine, mic, dictation.ServiceOptions{
		Events:         events,
		TrailingAudio:  cfg.TrailingAudio(),
		WarmMic:        cfg.WarmMic(),
		TapThreshold:   cfg.TapThreshold(),
		PrepareCleanup: llm.prepare,
		CleanupCloud:   llm.cloudName,
		Finish: func(r dictation.Result) string {
			focus := windesktop.FocusedApp()
			histMu.Lock()
			histOn := hist != nil
			histMu.Unlock()
			if histOn {
				ch := make(chan string, 1)
				ch <- focus.AppID
				targetMu.Lock()
				targetApps[r.ID] = ch
				targetMu.Unlock()
			}
			text, html := r.Text, ""
			if format.Formatted(text) {
				text, html = format.ForInsertion(text, focus.IsTerminal)
			}
			var (
				method string
				err    error
			)
			if html != "" {
				method, err = inserter.InsertFormatted(text, html)
			} else {
				method, err = inserter.Insert(text)
			}
			if err != nil {
				events.Error(ErrInsert, err.Error())
				return ""
			}
			return method
		},
	})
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

	hook, err := windesktop.StartHotkeyHook(cfg.Hotkey, windesktop.HotkeyCallbacks{
		OnDown:      func() { _ = svc.HotkeyDown() },
		OnUp:        func() { _ = svc.HotkeyUp() },
		OnCancel:    func() { svc.Cancel() },
		IsListening: func() bool { return svc.State() == dictation.Listening },
	})
	if err != nil {
		log.Printf("global hotkey hook failed: %v", err)
	} else {
		defer hook.Close()
	}

	quit := make(chan struct{})
	var quitOnce sync.Once
	requestQuit := func() { quitOnce.Do(func() { close(quit) }) }
	srv.SetShutdown(requestQuit)

	srv.Serve(svc, procstat.RSS)
	srv.SetConfigReloader(func() error {
		c, err := config.Load(paths.ConfigFile())
		if err != nil {
			return err
		}
		svc.SetSettings(dictation.Settings{
			TrailingAudio: c.TrailingAudio(), WarmMic: c.WarmMic(), TapThreshold: c.TapThreshold(),
		})
		soundsOn.Store(c.Sounds)
		srv.SetSounds(c.Sounds)
		srv.SetLiveTextInApp(c.LiveTextInApp)
		if hook != nil {
			if err := hook.SetHotkey(c.Hotkey); err != nil {
				log.Printf("hotkey reload failed: %v", err)
			}
		}
		llm.set(c)
		if err := loadStyles(c); err != nil {
			return err
		}
		if err := setHistory(c.History, c.HistoryRetention()); err != nil {
			return err
		}
		if err := speech.apply(c, switcher); err != nil {
			return err
		}
		return nil
	})

	log.Printf("ready on %s in %v (model %s)", paths.SocketFile(), time.Since(started).Round(time.Millisecond), engine.Name())

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	select {
	case <-sig:
	case <-quit:
	}
	return nil
}

func logLoaded(id string, d time.Duration) {
	log.Printf("loaded %s in %v (RSS %d MiB)", id, d.Round(time.Millisecond), procstat.RSS()>>20)
}
