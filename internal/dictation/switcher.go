package dictation

import (
	"errors"
	"fmt"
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
	} else if w.Service.Model() != id {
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

// cloud reports whether the Service runs Cloud speech.
func (w *Switcher) cloud() bool {
	_, ok := w.Service.Engine().(stt.Remote)
	return ok
}

// UseCloud switches the Service to the Cloud speech engine e and frees the
// engine it had, Local or Cloud (ADR 0007: no Local model is kept as a
// fallback). On failure, e is closed. It fails with ErrBusy while a
// Dictation is in progress.
func (w *Switcher) UseCloud(e stt.Engine) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	old, err := w.Service.SetEngine(e)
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
// for the download, and Cloud speech stays. Nothing happens when the
// Service already runs Local speech.
func (w *Switcher) UseLocal(id string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.cloud() {
		return nil
	}
	m, ok := models.Lookup(id)
	if !ok || m.Kind == models.KindVAD {
		return fmt.Errorf("unknown speech model %q", id)
	}
	if !Ready(w.Store, m) {
		return fmt.Errorf("the speech model %s is not downloaded; download it on the Models page, or run: dictation models pull %s", m.Name, id)
	}
	return w.swap(m)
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
