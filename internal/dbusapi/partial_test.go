package dbusapi_test

import (
	"errors"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/chirag3003/dictation/internal/dbusapi"
	"github.com/chirag3003/dictation/internal/dictation"
)

// watchSignal returns a channel of the service's signals named member.
func watchSignal(t *testing.T, addr, member string) chan *dbus.Signal {
	t.Helper()
	conn := connect(t, addr)
	if err := conn.AddMatchSignal(dbus.WithMatchInterface(dbusapi.Interface), dbus.WithMatchMember(member)); err != nil {
		t.Fatal(err)
	}
	ch := make(chan *dbus.Signal, 4)
	conn.Signal(ch)
	return ch
}

func waitSignal(t *testing.T, ch chan *dbus.Signal, what string) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(2 * time.Second):
		t.Fatalf("no %s signal", what)
	}
}

// A reload that fails part-way may have applied settings, so clients must
// still be told to re-read them.
func TestReloadConfigFailureStillEmitsConfigChanged(t *testing.T) {
	srv, c, addr := serveAt(t, &fakeBackend{state: dictation.Idle})
	ch := watchSignal(t, addr, "ConfigChanged")
	srv.SetConfigReloader(func() error { return errors.New("opening history failed") })
	if err := c.ReloadConfig(); err == nil {
		t.Fatal("ReloadConfig error not passed on")
	}
	waitSignal(t, ch, "ConfigChanged")
}

// switchedSwitcher switches, then fails to save the selection.
type switchedSwitcher struct{ fakeSwitcher }

func (f *switchedSwitcher) Models() []dictation.ModelInfo {
	return []dictation.ModelInfo{{ID: "a", Installed: true}, {ID: "b", Installed: true, Selected: true}}
}

func (f *switchedSwitcher) Use(string) error { return errors.New("saving the selection failed") }

func TestUseModelPersistFailureStillEmitsModelChanged(t *testing.T) {
	srv, c, addr := serveAt(t, &fakeBackend{state: dictation.Idle})
	ch := watchSignal(t, addr, "ModelChanged")
	srv.SetModels(&switchedSwitcher{})
	if err := c.UseModel("b"); err == nil {
		t.Fatal("UseModel error not passed on")
	}
	waitSignal(t, ch, "ModelChanged")
}
