package dictation_test

import (
	"errors"
	"os"
	"testing"

	"github.com/chirag3003/dictation/internal/dictation"
	"github.com/chirag3003/dictation/internal/models"
	"github.com/chirag3003/dictation/internal/stt"
)

type closingEngine struct {
	fakeEngine
	closed bool
}

func (e *closingEngine) Close() { e.closed = true }

func newSwitcher(t *testing.T, installed ...models.Model) (*dictation.Switcher, *dictation.Service, *closingEngine, *[]string) {
	t.Helper()
	store := models.Store{Root: t.TempDir()}
	for _, m := range installed {
		dir := store.Path(m)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if m.File != "" {
			os.WriteFile(store.FilePath(m), nil, 0o644)
		}
	}
	first := &closingEngine{fakeEngine: fakeEngine{name: models.NemotronEN.ID}}
	svc := dictation.NewService(first, &fakeMic{}, dictation.ServiceOptions{Events: newRecorder().events()})
	t.Cleanup(svc.Close)
	var persisted []string
	sw := &dictation.Switcher{
		Service: svc,
		Store:   store,
		Load: func(m models.Model) (stt.Engine, error) {
			return &closingEngine{fakeEngine: fakeEngine{name: m.ID}}, nil
		},
		Persist: func(id string) error { persisted = append(persisted, id); return nil },
	}
	return sw, svc, first, &persisted
}

func moonshine(t *testing.T) models.Model {
	t.Helper()
	for _, m := range models.SpeechModels() {
		if m.Kind == stt.KindMoonshine {
			return m
		}
	}
	t.Fatal("no Moonshine model in the catalogue")
	return models.Model{}
}

func TestSwitcherLoadsSwapsClosesAndPersists(t *testing.T) {
	m := moonshine(t)
	sw, svc, first, persisted := newSwitcher(t, m, models.SileroVAD)

	if err := sw.Use(m.ID); err != nil {
		t.Fatalf("Use: %v", err)
	}
	if svc.Model() != m.ID {
		t.Fatalf("Model = %q, want %q", svc.Model(), m.ID)
	}
	if !first.closed {
		t.Fatal("previous engine not closed")
	}
	if len(*persisted) != 1 || (*persisted)[0] != m.ID {
		t.Fatalf("persisted = %v", *persisted)
	}
	var sel []string
	for _, info := range sw.Models() {
		if info.Selected {
			sel = append(sel, info.ID)
		}
		if info.ID == m.ID && (!info.Installed || info.Streaming) {
			t.Fatalf("info = %+v", info)
		}
	}
	if len(sel) != 1 || sel[0] != m.ID {
		t.Fatalf("selected = %v", sel)
	}
}

func TestSwitcherRefusesModelsThatAreNotInstalled(t *testing.T) {
	m := moonshine(t)
	sw, svc, _, _ := newSwitcher(t, m) // no VAD
	if err := sw.Use(m.ID); err == nil {
		t.Fatal("Use without the VAD installed succeeded")
	}
	if err := sw.Use("parakeet-tdt-0.6b-v2-int8"); err == nil {
		t.Fatal("Use of a model that is not installed succeeded")
	}
	if err := sw.Use("nope"); err == nil {
		t.Fatal("Use of an unknown model succeeded")
	}
	if err := sw.Use(models.SileroVAD.ID); err == nil {
		t.Fatal("Use of the VAD as a speech model succeeded")
	}
	if svc.Model() != models.NemotronEN.ID {
		t.Fatalf("Model changed to %q", svc.Model())
	}
}

func TestSwitcherClosesTheNewEngineWhenBusy(t *testing.T) {
	m := moonshine(t)
	sw, svc, first, persisted := newSwitcher(t, m, models.SileroVAD)
	var loaded *closingEngine
	sw.Load = func(m models.Model) (stt.Engine, error) {
		loaded = &closingEngine{fakeEngine: fakeEngine{name: m.ID}}
		return loaded, nil
	}
	if err := svc.Start(false); err != nil {
		t.Fatal(err)
	}
	if err := sw.Use(m.ID); !errors.Is(err, dictation.ErrBusy) {
		t.Fatalf("Use while listening = %v, want ErrBusy", err)
	}
	if !loaded.closed || first.closed || len(*persisted) != 0 {
		t.Fatalf("new closed=%v old closed=%v persisted=%v", loaded.closed, first.closed, *persisted)
	}
}

func TestSwitcherReloadReloadsCurrentModel(t *testing.T) {
	sw, svc, first, persisted := newSwitcher(t, models.NemotronEN)
	loads := 0
	load := sw.Load
	sw.Load = func(m models.Model) (stt.Engine, error) { loads++; return load(m) }
	if err := sw.Reload(); err != nil {
		t.Fatalf("Reload: %v", err)
	}
	if loads != 1 || !first.closed || svc.Engine() == stt.Engine(first) || svc.Model() != models.NemotronEN.ID {
		t.Fatalf("loads=%d closed=%v model=%s", loads, first.closed, svc.Model())
	}
	if len(*persisted) != 0 {
		t.Fatalf("persisted %v", *persisted)
	}
}

type hotwordEngine struct {
	closingEngine
	set [][]stt.Hotword
	err error
}

func (e *hotwordEngine) SetHotwords(hws []stt.Hotword) error {
	e.set = append(e.set, hws)
	return e.err
}

func TestSwitcherReloadSetsHotwordsInPlace(t *testing.T) {
	sw, svc, _, _ := newSwitcher(t, models.NemotronEN)
	eng := &hotwordEngine{closingEngine: closingEngine{fakeEngine: fakeEngine{name: models.NemotronEN.ID}}}
	if _, err := svc.SetEngine(eng); err != nil {
		t.Fatal(err)
	}
	dict := []stt.Hotword{{Phrase: "Sakshi"}}
	sw.Hotwords = func() []stt.Hotword { return dict }
	sw.Load = func(models.Model) (stt.Engine, error) { t.Fatal("Reload loaded the model"); return nil, nil }

	// Even mid-Dictation: the one in progress keeps its hotwords.
	if err := svc.Start(false); err != nil {
		t.Fatal(err)
	}
	defer svc.Cancel()
	if err := sw.Reload(); err != nil {
		t.Fatalf("Reload: %v", err)
	}
	if len(eng.set) != 1 || eng.set[0][0].Phrase != "Sakshi" || eng.closed || svc.Engine() != stt.Engine(eng) {
		t.Fatalf("set=%v closed=%v", eng.set, eng.closed)
	}
}

func TestSwitcherReloadLoadsWhenHotwordsNeedIt(t *testing.T) {
	sw, svc, _, _ := newSwitcher(t, models.NemotronEN)
	eng := &hotwordEngine{closingEngine: closingEngine{fakeEngine: fakeEngine{name: models.NemotronEN.ID}}, err: stt.ErrReloadNeeded}
	if _, err := svc.SetEngine(eng); err != nil {
		t.Fatal(err)
	}
	sw.Hotwords = func() []stt.Hotword { return []stt.Hotword{{Phrase: "Sakshi"}} }
	if err := sw.Reload(); err != nil {
		t.Fatalf("Reload: %v", err)
	}
	if !eng.closed || svc.Engine() == stt.Engine(eng) {
		t.Fatalf("closed=%v; want the model reloaded and swapped", eng.closed)
	}
}
