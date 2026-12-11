package dbusapi_test

import (
	"errors"
	"sync"
	"testing"

	"github.com/chirag3003/dictation/internal/dbusapi"
	"github.com/chirag3003/dictation/internal/dictation"
)

type fakeSwitcher struct {
	mu       sync.Mutex
	used     []string
	reloaded int
	err      error
}

func (f *fakeSwitcher) Reload() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reloaded++
	return f.err
}

func (f *fakeSwitcher) setErr(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.err = err
}

func (f *fakeSwitcher) counts() ([]string, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.used...), f.reloaded
}

func (f *fakeSwitcher) Models() []dictation.ModelInfo {
	return []dictation.ModelInfo{
		{ID: "a", Name: "A", Installed: true, Streaming: true, Selected: true},
		{ID: "b", Name: "B"},
	}
}

func (f *fakeSwitcher) Use(id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.used = append(f.used, id)
	return f.err
}

func TestModelMethods(t *testing.T) {
	srv, c := serve(t, &fakeBackend{state: dictation.Idle})
	sw := &fakeSwitcher{}
	srv.SetModels(sw)

	list, err := c.Models()
	if err != nil || len(list) != 2 || list[0] != sw.Models()[0] || list[1] != sw.Models()[1] {
		t.Fatalf("Models = %+v, %v", list, err)
	}
	if err := c.UseModel("b"); err != nil {
		t.Fatalf("UseModel: %v", err)
	}
	if used, _ := sw.counts(); len(used) != 1 || used[0] != "b" {
		t.Fatalf("used = %v", used)
	}
	sw.setErr(dictation.ErrBusy)
	if err := c.UseModel("b"); !errors.Is(err, dbusapi.ErrBusy) {
		t.Fatalf("UseModel while busy = %v, want ErrBusy", err)
	}
}

func TestReloadDictionary(t *testing.T) {
	srv, c := serve(t, &fakeBackend{state: dictation.Idle})
	sw := &fakeSwitcher{}
	srv.SetModels(sw)
	if err := c.ReloadDictionary(); err != nil {
		t.Fatalf("ReloadDictionary = %v", err)
	}
	if _, n := sw.counts(); n != 1 {
		t.Fatalf("reloaded %d", n)
	}
	sw.setErr(dictation.ErrBusy)
	if err := c.ReloadDictionary(); !errors.Is(err, dbusapi.ErrBusy) {
		t.Fatalf("ReloadDictionary while busy = %v, want ErrBusy", err)
	}
}
