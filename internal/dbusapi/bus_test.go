package dbusapi_test

import (
	"bufio"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/chirag3003/dictation/internal/dictation"
)

// privateBus starts a throwaway session bus and returns its address.
func privateBus(t *testing.T) string {
	t.Helper()
	cmd := exec.Command("dbus-daemon", "--session", "--nofork", "--nopidfile", "--print-address=1")
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Skipf("dbus-daemon unavailable: %v", err)
	}
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	addr, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(addr)
}

func connect(t *testing.T, addr string) *dbus.Conn {
	t.Helper()
	conn, err := dbus.Connect(addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

// fakeBackend records the calls the D-Bus server makes.
type fakeBackend struct {
	mu    sync.Mutex
	calls []string // "start", "start-no-insert", "stop", "cancel", "down", "up"
	state dictation.State
}

func (b *fakeBackend) record(c string) {
	b.mu.Lock()
	b.calls = append(b.calls, c)
	b.mu.Unlock()
}
func (b *fakeBackend) Start(insert bool) error {
	if insert {
		b.record("start")
	} else {
		b.record("start-no-insert")
	}
	return nil
}
func (b *fakeBackend) Stop() error {
	b.record("stop")
	return dictation.ErrNotListening
}
func (b *fakeBackend) Cancel()                { b.record("cancel") }
func (b *fakeBackend) HotkeyDown() error      { b.record("down"); return nil }
func (b *fakeBackend) HotkeyUp() error        { b.record("up"); return dictation.ErrNotListening }
func (b *fakeBackend) State() dictation.State { return b.state }
func (b *fakeBackend) SetPaused(on bool) {
	if on {
		b.record("pause")
	} else {
		b.record("resume")
	}
}
func (b *fakeBackend) Model() string { return "fake-model" }
func (b *fakeBackend) RecentLatencies() []time.Duration {
	return []time.Duration{150 * time.Millisecond, 170 * time.Millisecond}
}

func (b *fakeBackend) callLog() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]string(nil), b.calls...)
}
