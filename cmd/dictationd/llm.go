package main

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"sync"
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
	store models.Store

	mu    sync.Mutex
	key   string // model path + binary of the running supervisor
	sup   *llmserver.Supervisor
	guard *guard.Guard
}

// set applies the Cleanup settings, starting, switching or stopping the
// child as needed.
func (l *llmCleanup) set(c config.Config) {
	l.mu.Lock()
	defer l.mu.Unlock()
	key, cfg, ok := l.resolve(c)
	if ok && key == l.key {
		if l.guard.Formatting != c.Formatting { // no need to restart the child
			l.guard = &guard.Guard{Model: l.guard.Model, Formatting: c.Formatting}
			log.Printf("Formatting %v", c.Formatting)
		}
		return
	}
	if l.sup != nil {
		l.sup.Stop()
		l.sup, l.guard, l.key = nil, nil, ""
		log.Printf("LLM cleanup off")
	}
	if !ok {
		return
	}
	sup := llmserver.New(cfg)
	l.sup, l.key = sup, key
	l.guard = &guard.Guard{Model: eval.ServerCompleter{URL: sup.Ensure}, Formatting: c.Formatting}
	go func() { // load now so the first Dictation does not wait for it
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		if _, err := sup.Ensure(ctx); err != nil {
			log.Printf("LLM cleanup: %v", err)
		}
	}()
	log.Printf("LLM cleanup on with %s", c.CleanupModel)
}

func (l *llmCleanup) resolve(c config.Config) (string, llmserver.Config, bool) {
	if !c.CleanupLLM {
		return "", llmserver.Config{}, false
	}
	m, ok := models.Lookup(c.CleanupModel)
	if !ok || m.Kind != models.KindCleanupLLM {
		log.Printf("LLM cleanup: unknown cleanup_model %q", c.CleanupModel)
		return "", llmserver.Config{}, false
	}
	if !l.store.Installed(m) {
		log.Printf("LLM cleanup: %s is not installed; run: dictation models pull %s", m.ID, m.ID)
		return "", llmserver.Config{}, false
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
		return "", llmserver.Config{}, false
	}
	path := l.store.FilePath(m)
	return path + "\x00" + b.Path, llmserver.Config{
		Binary: b.Path, ModelPath: path, Args: []string{"-ngl", "99", "-c", "2048"},
	}, true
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
	t0 := time.Now()
	out, v := g.Clean(ctx, rules)
	log.Printf("LLM cleanup %v in %v", v, time.Since(t0).Round(time.Millisecond))
	return out
}

func (l *llmCleanup) stop() { l.set(config.Config{}) }
