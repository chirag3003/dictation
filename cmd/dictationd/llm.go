package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/chirag3003/dictation/internal/cleanup/eval"
	"github.com/chirag3003/dictation/internal/cleanup/guard"
	"github.com/chirag3003/dictation/internal/config"
	"github.com/chirag3003/dictation/internal/llmserver"
	"github.com/chirag3003/dictation/internal/models"
)

// llmCleanup owns the llama-server child for the optional LLM pass of
// Cleanup while cleanup_llm is on (ADR 0005).
type llmCleanup struct {
	store  models.Store
	status func(string) // reports the state for the Hub; may be nil

	mu    sync.Mutex
	key   string // model path, binary and idle policy of the running supervisor
	sup   *llmserver.Supervisor
	guard *guard.Guard

	cleaning atomic.Int32 // LLM passes in flight
}

// set applies the Cleanup settings, starting, switching or stopping the
// child as needed. l.mu is only held for field swaps, never across a model
// load, so clean (on the release path) is never kept waiting by it.
func (l *llmCleanup) set(c config.Config) {
	formatting, rewrites := c.EffectiveFormatting(), c.CleanupRewrites
	key, cfg, why := l.resolve(c)
	ok := why == ""
	l.mu.Lock()
	defer l.mu.Unlock()
	if ok && key == l.key {
		if l.guard.Formatting != formatting || l.guard.Rewrites != rewrites { // no need to restart the child
			l.guard = &guard.Guard{Model: l.guard.Model, Formatting: formatting, Rewrites: rewrites}
			log.Printf("Formatting %v, rewrites %v", formatting, rewrites)
		}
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
	l.guard = &guard.Guard{Model: eval.ServerCompleter{URL: sup.Ensure}, Formatting: formatting, Rewrites: rewrites}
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
	log.Printf("LLM cleanup on with %s (formatting %v, rewrites %v)", c.CleanupModel, formatting, rewrites)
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

// clean is dictation.Options.LLMCleanup: it returns rules unchanged while
// the LLM pass is off.
func (l *llmCleanup) clean(ctx context.Context, rules string) string {
	l.mu.Lock()
	g := l.guard
	l.mu.Unlock()
	if g == nil {
		return rules
	}
	l.cleaning.Add(1)
	defer l.cleaning.Add(-1)
	t0 := time.Now()
	out, v, err := g.Clean(ctx, rules)
	took := time.Since(t0).Round(time.Millisecond)
	switch {
	case v == guard.Accepted:
		log.Printf("LLM cleanup accepted in %v", took)
	case err != nil:
		log.Printf("LLM cleanup fell back to rules in %v: %v: %v", took, v, err)
	default:
		log.Printf("LLM cleanup fell back to rules in %v: %v", took, v)
	}
	return out
}

// wake readies the LLM pass when a Dictation starts, so the GPU is awake by
// release. It does nothing while the LLM pass is off, never starts or
// loads the child, and never blocks. It skips while an earlier Dictation's
// LLM pass is in flight: the GPU is awake then, and batching the wake with
// that request can stall it on a one-off shader compile.
func (l *llmCleanup) wake() {
	if l.cleaning.Load() > 0 {
		return
	}
	l.mu.Lock()
	sup := l.sup
	l.mu.Unlock()
	if sup != nil {
		sup.Wake()
	}
}

func (l *llmCleanup) stop() { l.set(config.Config{}) }
