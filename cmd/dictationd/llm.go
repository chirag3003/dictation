package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/chirag3003/dictation/internal/cleanup"
	"github.com/chirag3003/dictation/internal/cleanup/eval"
	"github.com/chirag3003/dictation/internal/cleanup/guard"
	"github.com/chirag3003/dictation/internal/config"
	"github.com/chirag3003/dictation/internal/dictation"
	"github.com/chirag3003/dictation/internal/llmserver"
	"github.com/chirag3003/dictation/internal/models"
	"github.com/chirag3003/dictation/internal/style"
)

// llmCleanup owns the llama-server child for the optional LLM pass of
// Cleanup while cleanup_llm is on (ADR 0005), and runs it with the Style
// of the App each Dictation starts in.
type llmCleanup struct {
	store   models.Store
	status  func(string)              // reports the state for the Hub; may be nil
	focused func() (style.App, error) // the focused App; may be nil
	chosen  func(name string)         // tells the Overlay the Style; may be nil

	mu     sync.Mutex
	key    string // model path, binary and idle policy of the running supervisor
	sup    *llmserver.Supervisor
	guard  *guard.Guard
	styles []style.Style

	cleaning atomic.Int32 // LLM passes in flight
}

// set applies the Cleanup settings, starting, switching or stopping the
// child as needed. l.mu is only held for field swaps, never across a model
// load, so clean (on the release path) is never kept waiting by it.
func (l *llmCleanup) set(c config.Config) {
	key, cfg, why := l.resolve(c)
	ok := why == ""
	l.mu.Lock()
	defer l.mu.Unlock()
	if ok && key == l.key {
		return
	}
	if l.sup != nil {
		l.sup.Stop() // does not wait for a load in progress
		l.sup, l.guard, l.key = nil, nil, ""
		log.Printf("LLM cleanup off")
	}
	if !ok {
		l.report(why)
		return
	}
	l.report("loading")
	sup := llmserver.New(cfg)
	l.sup, l.key = sup, key
	l.guard = &guard.Guard{Model: eval.ServerCompleter{URL: sup.Ensure}}
	go func() { // load now so the first Dictation does not wait for it
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		_, err := sup.Ensure(ctx)
		l.mu.Lock()
		current := l.sup == sup
		l.mu.Unlock()
		if err != nil {
			log.Printf("LLM cleanup: %v", err)
			if current {
				l.report("error: " + err.Error())
			}
		} else if current {
			l.report("running")
		}
	}()
	log.Printf("LLM cleanup on with %s", c.CleanupModel)
}

// resolve returns the supervisor key and config, or why the LLM pass
// cannot run: "" when off by config, else a status for the Hub.
func (l *llmCleanup) resolve(c config.Config) (string, llmserver.Config, string) {
	if !c.CleanupLLM {
		return "", llmserver.Config{}, "off"
	}
	m, ok := models.Lookup(c.CleanupModel)
	if !ok || m.Kind != models.KindCleanupLLM {
		log.Printf("LLM cleanup: unknown cleanup_model %q", c.CleanupModel)
		return "", llmserver.Config{}, fmt.Sprintf("unknown Cleanup model %q", c.CleanupModel)
	}
	if !l.store.Installed(m) {
		log.Printf("LLM cleanup: %s is not installed; run: dictation models pull %s", m.ID, m.ID)
		return "", llmserver.Config{}, m.ID + " is not downloaded"
	}
	dir := c.LlamaDir
	if dir == "" {
		if exe, err := os.Executable(); err == nil {
			dir = filepath.Dir(exe)
		}
	}
	b, err := llmserver.PickBackend(dir, llmserver.DetectGPU())
	if err != nil {
		log.Printf("LLM cleanup: %v", err)
		return "", llmserver.Config{}, "llama-server not installed"
	}
	args := append([]string{"-ngl", "99", "-c", "2048"}, llmserver.DeviceArgs(b)...)
	log.Printf("LLM cleanup: %s build %s %v", b.Name, b.Path, args)
	path := l.store.FilePath(m)
	return path + "\x00" + b.Path + "\x00" + fmt.Sprint(c.IdlePolicy()), llmserver.Config{
		Binary: b.Path, ModelPath: path, Args: args,
		Policy: c.IdlePolicy(),
	}, ""
}

func (l *llmCleanup) report(st string) {
	if st == "off" {
		st = ""
	}
	if l.status != nil {
		l.status(st)
	}
}

// setStyles replaces the Styles; Dictations already started keep theirs.
func (l *llmCleanup) setStyles(ss []style.Style) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.styles = ss
}

// prepare is dictation.ServiceOptions.PrepareCleanup: when a Dictation
// starts it picks the Style from the focused App, tells the Overlay, and
// warms the Style's prompt prefix so the GPU is awake and the prefix
// cached by release. It never blocks; nil while the LLM pass is off, when
// Styles are ignored.
func (l *llmCleanup) prepare() dictation.LLMCleanup {
	l.mu.Lock()
	g, sup, styles := l.guard, l.sup, l.styles
	l.mu.Unlock()
	if g == nil {
		return nil
	}
	ch := make(chan style.Style, 1)
	go func() {
		var app style.App
		if l.focused != nil {
			if a, err := l.focused(); err == nil {
				app = a
			}
		}
		st := style.Pick(styles, app)
		ch <- st
		if l.chosen != nil {
			name := ""
			if st.ID != style.DefaultID {
				name = st.Name
			}
			l.chosen(name)
		}
		// Skip while an earlier LLM pass is in flight: the GPU is awake
		// then, and batching with it can stall it on a shader compile.
		if l.cleaning.Load() == 0 {
			sup.WakeWith(eval.PromptFor("", st.PromptOptions()))
		}
	}()
	return func(ctx context.Context, rules string) (string, string) {
		var st style.Style
		select {
		case st = <-ch:
		case <-ctx.Done():
			return rules, ""
		}
		return l.clean(ctx, g, rules, st), st.Name
	}
}

// clean runs the LLM pass with st and logs the guard's verdict.
func (l *llmCleanup) clean(ctx context.Context, g *guard.Guard, rules string, st style.Style) string {
	l.cleaning.Add(1)
	defer l.cleaning.Add(-1)
	t0 := time.Now()
	out, v, err := g.CleanWith(ctx, rules, st.PromptOptions())
	took := time.Since(t0).Round(time.Millisecond)
	switch {
	case v == guard.Accepted:
		log.Printf("LLM cleanup (%s) accepted in %v", st.Name, took)
	case err != nil:
		log.Printf("LLM cleanup (%s) fell back to rules in %v: %v: %v", st.Name, took, v, err)
	default:
		log.Printf("LLM cleanup (%s) fell back to rules in %v: %v", st.Name, took, v)
	}
	return out
}

// try is the Hub's "Try it": it runs a typed Transcript through a Style,
// given as JSON, and returns the text and the guard's verdict.
func (l *llmCleanup) try(styleJSON, transcript string) (string, string, error) {
	var st style.Style
	if err := json.Unmarshal([]byte(styleJSON), &st); err != nil {
		return "", "", fmt.Errorf("bad Style: %w", err)
	}
	l.mu.Lock()
	g := l.guard
	l.mu.Unlock()
	if g == nil {
		return "", "", errors.New("Styles need Cleanup with an LLM; turn it on in Settings")
	}
	rules := cleanup.Rules(transcript)
	if rules == "" {
		return "", "", nil
	}
	// Longer than a Dictation's deadline: the model may still be loading.
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	out, v, err := g.CleanWith(ctx, rules, st.PromptOptions())
	if err != nil {
		return out, v.String() + ": " + err.Error(), nil
	}
	return out, v.String(), nil
}

func (l *llmCleanup) stop() { l.set(config.Config{}) }
