package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/chirag3003/dictation/internal/cleanup"
	"github.com/chirag3003/dictation/internal/cleanup/cloud"
	"github.com/chirag3003/dictation/internal/cleanup/eval"
	"github.com/chirag3003/dictation/internal/cleanup/guard"
	"github.com/chirag3003/dictation/internal/config"
	"github.com/chirag3003/dictation/internal/dictation"
	"github.com/chirag3003/dictation/internal/keystore"
	"github.com/chirag3003/dictation/internal/llmserver"
	"github.com/chirag3003/dictation/internal/models"
	"github.com/chirag3003/dictation/internal/paths"
	"github.com/chirag3003/dictation/internal/provider"
	"github.com/chirag3003/dictation/internal/style"
)

// llmCleanup owns the llama-server child for the optional LLM pass of
// Cleanup while cleanup_llm is on (ADR 0005), and runs it with the Style
// of the App each Dictation starts in. While the Cleanup stage is Cloud
// (ADR 0007) it runs no child and sends no keep-awake: the pass goes to
// the Provider instead.
type llmCleanup struct {
	store   models.Store
	status  func(string)              // reports the state for the Hub; may be nil
	focused func() (style.App, error) // the focused App; may be nil
	chosen  func(name string)         // tells the Overlay the Style; may be nil
	prober  *llmserver.Prober         // caches what each llama-server build offers
	keys    keystore.Store            // Provider keys, for Cloud Cleanup

	mu     sync.Mutex
	key    string // model path, binary and idle policy of the running supervisor
	sup    *llmserver.Supervisor
	guard  *guard.Guard
	cloud  string // "Provider · model" while Cleanup is Cloud, else ""
	styles []style.Style
	cpu    bool // the child is the CPU build: no GPU clocks to keep up

	cleaning  atomic.Int32  // LLM passes in flight
	listening atomic.Bool   // a Dictation is capturing speech
	started   atomic.Uint64 // counts Dictations, to end an earlier keep-awake
}

// set applies the Cleanup settings, starting, switching or stopping the
// child as needed. l.mu is only held for field swaps, never across a model
// load, so clean (on the release path) is never kept waiting by it.
func (l *llmCleanup) set(c config.Config) {
	if c.CleanupLLM && c.Effective(provider.Cleanup).Mode == config.Cloud {
		l.setCloud(c)
		return
	}
	key, cfg, why := l.resolve(c)
	ok := why == ""
	l.mu.Lock()
	defer l.mu.Unlock()
	if ok && key == l.key && l.sup != nil {
		return
	}
	l.stopLocked()
	if !ok {
		l.report(why)
		return
	}
	l.report("loading")
	sup := llmserver.New(cfg)
	l.sup, l.key = sup, key
	l.cpu = strings.Contains(cfg.Binary, "llama-server-cpu")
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

// stopLocked stops the child, if any, and drops the LLM pass.
func (l *llmCleanup) stopLocked() {
	if l.sup != nil {
		l.sup.Stop() // does not wait for a load in progress
		log.Printf("LLM cleanup off")
	}
	l.sup, l.guard, l.key, l.cloud = nil, nil, "", ""
}

// setCloud switches the LLM pass to the Cleanup stage's Provider, stopping
// the llama-server child. A Dictation already started keeps its pass.
func (l *llmCleanup) setCloud(c config.Config) {
	s := c.Effective(provider.Cleanup)
	var p provider.Provider
	for _, x := range c.Providers {
		if x.ID == s.Provider {
			p = x
		}
	}
	var key string
	var err error
	if l.keys == nil {
		err = keystore.ErrUnavailable
	} else {
		key, err = l.keys.Read(p.ID)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.stopLocked()
	if err != nil {
		log.Printf("Cloud cleanup: no key for %s: %v", p.Name, err)
		l.report("error: no key for " + p.Name + "; replace it on Settings → Providers")
		return
	}
	l.guard = &guard.Guard{Model: cloud.Completer{Provider: p, Key: key, Model: s.Model}}
	l.cloud = p.Name + " · " + s.Model
	l.report("ready (" + l.cloud + ")")
	log.Printf("LLM cleanup on in the Cloud with %s", l.cloud)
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
		if runtime.GOOS == "windows" {
			dir = paths.LlamaDir()
		} else if exe, err := os.Executable(); err == nil {
			dir = filepath.Dir(exe)
		}
	}
	gpu := llmserver.DetectGPU()
	b, err := llmserver.PickBackend(dir, gpu)
	if err != nil && runtime.GOOS == "windows" && c.LlamaDir == "" {
		// On Windows, download the GPU-matched llama.cpp runtime on demand.
		if spec, serr := llmserver.SelectRuntimeSpec(llmserver.WindowsRuntimeSpecs(), gpu); serr == nil {
			go func(cfgCopy config.Config, targetDir string, rtSpec llmserver.RuntimeSpec) {
				l.report("downloading llama-server (" + rtSpec.Backend + ")")
				ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
				defer cancel()
				if _, derr := llmserver.DownloadRuntime(ctx, targetDir, rtSpec, nil, func(done, total int64) {
					if total > 0 {
						pct := done * 100 / total
						l.report(fmt.Sprintf("downloading llama-server (%d%%)", pct))
					}
				}); derr != nil {
					log.Printf("LLM cleanup: downloading runtime failed: %v", derr)
					l.report("error: " + derr.Error())
					return
				}
				l.set(cfgCopy)
			}(c, dir, spec)
			return "", llmserver.Config{}, "downloading llama-server"
		}
	}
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

// cloudName is "Provider · model" while Cleanup is Cloud, else "".
func (l *llmCleanup) cloudName() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.cloud
}

// prepare is dictation.ServiceOptions.PrepareCleanup: when a Dictation
// starts it picks the Style from the focused App, tells the Overlay, and
// warms the Style's prompt prefix, then keeps re-warming it while the
// Dictation listens, so the GPU is awake and the prefix cached at
// release. It never blocks; nil while the LLM pass is off, when Styles
// are ignored.
func (l *llmCleanup) prepare() (dictation.LLMCleanup, dictation.Deadline) {
	l.mu.Lock()
	g, sup, styles, cloudName, cpu := l.guard, l.sup, l.styles, l.cloud, l.cpu
	l.mu.Unlock()
	if g == nil {
		return nil, nil
	}
	if cloudName != "" {
		return l.prepareCloud(g, styles, cloudName), dictation.CloudCleanupDeadlineFor
	}
	gen := l.started.Add(1)
	ch := make(chan style.Style, 1)
	go func() {
		st := l.pickStyle(styles)
		ch <- st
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
		if cpu {
			// The CPU build has no clocks to keep up: warm the prefix once,
			// rather than take cores from speech every second.
			sup.WakeWith(prefix)
			return
		}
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
	return func(ctx context.Context, rules string) (string, string, bool) {
		var st style.Style
		select {
		case st = <-ch:
		case <-ctx.Done():
			return rules, "", false
		}
		ctx, cancel := sup.ExtendForLoad(ctx, maxLoadWait)
		defer cancel()
		out, used, _ := l.clean(ctx, g, rules, st)
		return st.Layout(out), st.Name, used
	}, nil
}

// pickStyle picks the Style from the focused App and tells the Overlay.
func (l *llmCleanup) pickStyle(styles []style.Style) style.Style {
	var app style.App
	if l.focused != nil {
		if a, err := l.focused(); err == nil {
			app = a
		}
	}
	st := style.Pick(styles, app)
	if l.chosen != nil {
		name := ""
		if st.ID != style.DefaultID {
			name = st.Name
		}
		l.chosen(name)
	}
	return st
}

// prepareCloud is prepare for Cloud Cleanup: it picks the Style but
// sends nothing until release, since each request is paid for. A failure
// shows in the Hub's status until the next success.
func (l *llmCleanup) prepareCloud(g *guard.Guard, styles []style.Style, name string) dictation.LLMCleanup {
	ch := make(chan style.Style, 1)
	go func() { ch <- l.pickStyle(styles) }()
	if w, ok := g.Model.(interface{ Warm(context.Context) }); ok {
		// Open the connection while the user speaks, so release does not
		// pay DNS, TCP and TLS. The warm-up is a free request.
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			w.Warm(ctx)
		}()
	}
	return func(ctx context.Context, rules string) (string, string, bool) {
		var st style.Style
		select {
		case st = <-ch:
		case <-ctx.Done():
			return rules, "", false
		}
		out, used, err := l.clean(ctx, g, rules, st)
		l.mu.Lock()
		current := l.guard == g
		l.mu.Unlock()
		if current {
			if errors.Is(err, context.DeadlineExceeded) {
				l.report("error: " + name + " did not answer in time")
			} else if err != nil {
				l.report("error: " + err.Error())
			} else {
				l.report("ready (" + name + ")")
			}
		}
		return st.Layout(out), st.Name, used
	}
}

// maxLoadWait bounds how much later than its deadline a Dictation's text
// may come while the Cleanup model is still loading. After an unload on
// battery the load starts when the Dictation does and takes about 2 s on
// an RTX 4060 Laptop, so a short Dictation would otherwise always get
// rules-only Cleanup.
const maxLoadWait = 2 * time.Second

// clean runs the LLM pass with st and logs the guard's verdict. err is
// why it failed (Verdict Failed), nil when the model answered; used is
// whether out is the model's text (Accepted) rather than rules.
func (l *llmCleanup) clean(ctx context.Context, g *guard.Guard, rules string, st style.Style) (out string, used bool, err error) {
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
	return out, v == guard.Accepted, err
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
