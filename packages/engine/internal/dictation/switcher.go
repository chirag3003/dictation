package dictation

import (
	"errors"
	"fmt"
	"log"
	"sync"

	"github.com/chirag3003/dictation/internal/models"
	"github.com/chirag3003/dictation/internal/procstat"
	"github.com/chirag3003/dictation/internal/stt"
)

// ModelInfo describes one selectable speech model.
type ModelInfo struct {
	ID        string
	Name      string
	Installed bool // the model (and, if it needs one, the VAD) is pulled
	Streaming bool // decodes as audio arrives; otherwise VAD-segmented
	Selected  bool // the model the service has loaded
}

// Switcher changes the Service's speech model without restarting it.
type Switcher struct {
	Service *Service
	Store   models.Store
	// Load loads a catalogue model, e.g. with stt.Load.
	Load func(models.Model) (stt.Engine, error)
	// Persist saves the selection, e.g. with config.SetModel; may be nil.
	Persist func(id string) error
	// Hotwords reads the Personal dictionary for Reload; nil means always
	// reload the model.
	Hotwords func() []stt.Hotword

	mu sync.Mutex // one switch at a time
	// pending is the Cloud engine or Local model id to switch to once the
	// current Dictation ends; nil for none.
	pending *pendingSwitch
}

type pendingSwitch struct {
	cloud stt.Engine // else local
	local string
}

// ErrSwitchPending is returned by UseCloud and UseLocal during a
// Dictation: the switch applies when it ends, from the next Dictation.
var ErrSwitchPending = errors.New("a Dictation is in progress; the switch applies from the next one")

// setPending replaces the pending switch with p (nil for none), closing a
// replaced Cloud engine, and has it applied once the Service is idle.
// Called with w.mu held.
func (w *Switcher) setPending(p *pendingSwitch) {
	if w.pending != nil && w.pending.cloud != nil && (p == nil || w.pending.cloud != p.cloud) {
		w.pending.cloud.Close()
	}
	w.pending = p
	if p != nil {
		w.Service.OnIdle(w.applyPending)
	}
}

func (w *Switcher) applyPending() {
	w.mu.Lock()
	defer w.mu.Unlock()
	p := w.pending
	if p == nil {
		return
	}
	w.pending = nil
	var err error
	if p.cloud != nil {
		err = w.useCloud(p.cloud)
	} else {
		err = w.useLocal(p.local)
	}
	if err != nil && !errors.Is(err, ErrSwitchPending) {
		log.Printf("pending speech switch: %v", err)
	}
}

// Ready reports whether m and everything it needs are installed.
func Ready(store models.Store, m models.Model) bool {
	if !store.Installed(m) {
		return false
	}
	return stt.Streaming(m.Kind) || store.Installed(models.SileroVAD)
}

// Models lists the selectable speech models.
func (w *Switcher) Models() []ModelInfo {
	cur := w.Service.Model()
	var out []ModelInfo
	for _, m := range models.SpeechModels() {
		out = append(out, ModelInfo{
			ID: m.ID, Name: m.Name, Installed: Ready(w.Store, m),
			Streaming: stt.Streaming(m.Kind), Selected: m.ID == cur,
		})
	}
	return out
}

// Use loads the model with this ID, switches the Service to it, frees the
// previous model and persists the selection. It fails with ErrBusy while a
// Dictation is in progress.
func (w *Switcher) Use(id string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	m, ok := models.Lookup(id)
	if !ok || m.Kind == models.KindVAD {
		return fmt.Errorf("unknown speech model %q", id)
	}
	if !w.Store.Installed(m) {
		return fmt.Errorf("model %s is not installed; run: dictation models pull %s", id, id)
	}
	if !Ready(w.Store, m) {
		return fmt.Errorf("model %s needs the VAD; run: dictation models pull %s", id, models.SileroVAD.ID)
	}
	if w.cloud() {
		// Speech runs in the Cloud: only remember the Local choice.
	} else if w.Service.Model() != id || w.missing() {
		if err := w.swap(m); err != nil {
			return err
		}
	}
	if w.Persist != nil {
		if err := w.Persist(id); err != nil {
			return errors.Join(errors.New("switched, but saving the selection failed"), err)
		}
	}
	return nil
}

// missing reports whether the Service waits for a Local model download.
func (w *Switcher) missing() bool {
	_, ok := w.Service.Engine().(*missingEngine)
	return ok
}

// missingEngine stands in for a Local speech model that is not
// downloaded: it refuses every Dictation, asking for the download.
type missingEngine struct{ m models.Model }

func (e *missingEngine) Name() string { return e.m.ID }
func (e *missingEngine) Close()       {}
func (e *missingEngine) CheckStart() error {
	return fmt.Errorf("the speech model %s is %w; download it on the Models page, or run: dictation models pull %s", e.m.Name, ErrNeedsDownload, e.m.ID)
}

// ErrNeedsDownload marks UseLocal's error, and every refused Dictation's,
// while the Local speech model is not downloaded.
var ErrNeedsDownload = errors.New("not downloaded")

func (e *missingEngine) NewStream() stt.Stream { return missingStream{e.CheckStart()} }

type missingStream struct{ err error }

func (missingStream) Accept([]float32)                  {}
func (missingStream) LiveText() string                  { return "" }
func (s missingStream) Finish() (stt.Transcript, error) { return "", s.err }
func (missingStream) Close()                            {}

// cloud reports whether the Service runs Cloud speech.
func (w *Switcher) cloud() bool {
	_, ok := w.Service.Engine().(stt.Remote)
	return ok
}

// UseCloud switches the Service to the Cloud speech engine e and frees the
// engine it had, Local or Cloud (ADR 0007: no Local model is kept as a
// fallback). During a Dictation it returns ErrSwitchPending and switches
// once the Dictation ends. On failure, e is closed.
func (w *Switcher) UseCloud(e stt.Engine) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.setPending(nil)
	return w.useCloud(e)
}

func (w *Switcher) useCloud(e stt.Engine) error {
	old, err := w.Service.SetEngine(e)
	if errors.Is(err, ErrBusy) {
		w.setPending(&pendingSwitch{cloud: e})
		return ErrSwitchPending
	}
	if err != nil {
		e.Close()
		return err
	}
	old.Close()
	procstat.TrimHeap()
	return nil
}

// UseLocal switches the Service back from Cloud speech to the Local model
// id, loading it again. A model that is not downloaded is an error asking
// for the download; Cloud speech stops anyway and Dictations are refused
// until UseLocal (or Use) runs again with the model downloaded. Nothing happens when the
// Service already runs Local speech. During a Dictation it returns
// ErrSwitchPending and switches once the Dictation ends.
func (w *Switcher) UseLocal(id string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.setPending(nil)
	return w.useLocal(id)
}

func (w *Switcher) useLocal(id string) error {
	if !w.cloud() && !w.missing() {
		return nil
	}
	m, ok := models.Lookup(id)
	if !ok || m.Kind == models.KindVAD {
		return fmt.Errorf("unknown speech model %q", id)
	}
	var err error
	if !Ready(w.Store, m) {
		// Never keep sending audio to the Cloud while config says Local:
		// Dictations are refused until the model is downloaded.
		missing := &missingEngine{m: m}
		old, serr := w.Service.SetEngine(missing)
		if errors.Is(serr, ErrBusy) {
			w.setPending(&pendingSwitch{local: id})
			return ErrSwitchPending
		}
		if serr == nil {
			old.Close()
			procstat.TrimHeap()
		}
		return errors.Join(missing.CheckStart(), serr)
	}
	err = w.swap(m)
	if errors.Is(err, ErrBusy) {
		w.setPending(&pendingSwitch{local: id})
		return ErrSwitchPending
	}
	return err
}

// Reload applies a changed Personal dictionary without a restart. An
// engine that can take new hotwords in place (stt.HotwordSetter) gets them
// for the Dictations that start next; otherwise the current model is
// loaded again and swapped in, which briefly holds two copies of it and
// fails with ErrBusy while a Dictation is in progress.
func (w *Switcher) Reload() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if hs, ok := w.Service.Engine().(stt.HotwordSetter); ok && w.Hotwords != nil {
		err := hs.SetHotwords(w.Hotwords())
		if !errors.Is(err, stt.ErrReloadNeeded) {
			return err
		}
	}
	id := w.Service.Model()
	m, ok := models.Lookup(id)
	if !ok {
		return fmt.Errorf("unknown speech model %q", id)
	}
	return w.swap(m)
}

// swap loads m, switches the Service to it and frees the previous engine.
func (w *Switcher) swap(m models.Model) error {
	e, err := w.Load(m)
	if err != nil {
		return err
	}
	old, err := w.Service.SetEngine(e)
	if err != nil {
		e.Close()
		return err
	}
	old.Close()
	procstat.TrimHeap()
	return nil
}

// Loader returns a Switcher.Load that loads catalogue models from store
// with stt.Load, finding the VAD for non-streaming models. hotwords, if not
// nil, is called on every load for the Personal dictionary.
func Loader(store models.Store, numThreads int, hotwords func() []stt.Hotword) func(models.Model) (stt.Engine, error) {
	return func(m models.Model) (stt.Engine, error) {
		if !Ready(store, m) {
			return nil, fmt.Errorf("model %s is not installed; run: dictation models pull %s (and %s for non-streaming models)",
				m.ID, m.ID, models.SileroVAD.ID)
		}
		var hws []stt.Hotword
		if hotwords != nil {
			hws = hotwords()
		}
		e, err := stt.Load(stt.LoadConfig{
			Hotwords: hws,
			Kind:     m.Kind, Name: m.ID, Dir: store.Path(m),
			VADModel: store.FilePath(models.SileroVAD), NumThreads: numThreads,
		})
		// onnxruntime frees its load-time copies into glibc's arenas,
		// where they stay resident: about 200 MB for Nemotron.
		procstat.TrimHeap()
		return e, err
	}
}
