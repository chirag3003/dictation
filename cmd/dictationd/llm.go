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
	prober  *llmserver.Prober         // caches what each llama-server build offers

	mu     sync.Mutex
	key    string // model path, binary and idle policy of the running supervisor
	sup    *llmserver.Supervisor
	guard  *guard.Guard
	styles []style.Style

	cleaning  atomic.Int32  // LLM passes in flight
	listening atomic.Bool   // a Dictation is capturing speech
	started   atomic.Uint64 // counts Dictations, to end an earlier keep-awake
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
	pr := l.prober.Probe(b)
	// 4096 holds a Style's prefix, a few minutes of speech and its answer.
	args := append([]string{"-ngl", "99", "-c", "4096"}, llmserver.DeviceArgs(b, pr)...)
	args = append(args, llmserver.SpecArgs(pr)...)
	args = append(args, llmserver.ResidentArgs(pr.Help)...)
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

// keepAwakeEvery is how often the Style's prefix is re-sent while a
// Dictation is listening. A laptop GPU drops its clocks within seconds of
// idling: measured on an RTX 4060 Laptop, the release request's prompt
// took 60 ms when awake, 200 ms after 2 s idle and 1.3 s after 15 s, so
// a long Dictation released onto a sleeping GPU missed its deadline.
const keepAwakeEvery = time.Second

// setListening follows the service state: the keep-awake runs while a
// Dictation is listening.
func (l *llmCleanup) setListening(on bool) { l.listening.Store(on) }

// prepare is dictation.ServiceOptions.PrepareCleanup: when a Dictation
// starts it picks the Style from the focused App, tells the Overlay, and
// warms the Style's prompt prefix, then keeps re-warming it while the
// Dictation listens, so the GPU is awake and the prefix cached at
// release. It never blocks; nil while the LLM pass is off, when Styles
// are ignored.
func (l *llmCleanup) prepare() dictation.LLMCleanup {
	l.mu.Lock()
	g, sup, styles := l.guard, l.sup, l.styles
	l.mu.Unlock()
	if g == nil {
		return nil
	}
	gen := l.started.Add(1)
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
		if !sup.Running() {
			// Unloaded after idling on battery: load now, while the
			// speaker talks, not at release, which would miss the
			// deadline. Wakes do nothing until the child is up.
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
				defer cancel()
				if _, err := sup.Ensure(ctx); err != nil {
					log.Printf("LLM cleanup: %v", err)
				}
			}()
		}
		prefix := eval.PromptFor("", st.PromptOptions())
		tick := time.NewTicker(keepAwakeEvery)
		defer tick.Stop()
		for {
			// Skip while an earlier LLM pass is in flight: the GPU is
			// awake then, and batching with it can stall it on a shader
			// compile. The same prefix reuses its cached slot, so a
			// re-warm only evaluates a token or two.
			if l.cleaning.Load() == 0 {
				sup.WakeWith(prefix)
			}
			<-tick.C
			if !l.listening.Load() || l.started.Load() != gen {
				return // released, cancelled, or a newer Dictation keeps it awake
			}
		}
	}()
	return func(ctx context.Context, rules string) (string, string) {
		var st style.Style
		select {
		case st = <-ch:
		case <-ctx.Done():
			return rules, ""
		}
		ctx, cancel := sup.ExtendForLoad(ctx, maxLoadWait)
		defer cancel()
		return st.Layout(l.clean(ctx, g, rules, st)), st.Name
	}
}

// maxLoadWait bounds how much later than its deadline a Dictation's text
// may come while the Cleanup model is still loading. After an unload on
// battery the load starts when the Dictation does and takes about 2 s on
// an RTX 4060 Laptop, so a short Dictation would otherwise always get
// rules-only Cleanup.
const maxLoadWait = 2 * time.Second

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
	out = st.Layout(out)
	if err != nil {
		return out, v.String() + ": " + err.Error(), nil
	}
	return out, v.String(), nil
}

func (l *llmCleanup) stop() { l.set(config.Config{}) }
