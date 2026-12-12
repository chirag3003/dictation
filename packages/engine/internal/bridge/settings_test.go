package bridge

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/chirag3003/dictation/internal/hub"
)

// fakeMic is a microphone test that records whether it is open.
type fakeMic struct {
	mu      sync.Mutex
	level   float64
	open    bool
	device  string
	starts  int
	startEr error
}

func (m *fakeMic) StartMicTest(device string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.startEr != nil {
		return m.startEr
	}
	m.open, m.device = true, device
	m.starts++
	return nil
}
func (m *fakeMic) MicLevel() float64 { m.mu.Lock(); defer m.mu.Unlock(); return m.level }
func (m *fakeMic) StopMicTest()      { m.mu.Lock(); m.open = false; m.mu.Unlock() }
func (m *fakeMic) isOpen() bool      { m.mu.Lock(); defer m.mu.Unlock(); return m.open }

// recordConfig records what Settings was asked to change.
type recordConfig struct {
	fixedConfig
	mu    sync.Mutex
	sets  [][2]string
	hot   string
	setEr error
}

func (r *recordConfig) Set(k, v string) (hub.Result, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.setEr != nil {
		return hub.Result{}, r.setEr
	}
	r.sets = append(r.sets, [2]string{k, v})
	return hub.Result{Applied: false, Note: "Saved; it applies when the service starts"}, nil
}
func (r *recordConfig) SetHotkey(a string) error { r.hot = a; return nil }

func TestSettingsMethods(t *testing.T) {
	cfg := &recordConfig{fixedConfig: fixedConfig{values: hub.Values{Devices: []string{}, Hotkey: "<Super>z"}}}
	s := testServer(Hub{Config: cfg, Mic: &fakeMic{}})

	if r := one(t, s, `{"jsonrpc":"2.0","id":1,"method":"settings.get"}`); r.Error != nil || !strings.Contains(string(r.Result), `"hotkey":"\u003cSuper\u003ez"`) {
		t.Fatalf("settings.get = %s, %v", r.Result, r.Error)
	}
	r := one(t, s, `{"jsonrpc":"2.0","id":2,"method":"settings.set","params":{"key":"sounds","value":"false"}}`)
	if r.Error != nil || !strings.Contains(string(r.Result), `"note":"Saved; it applies when the service starts"`) {
		t.Fatalf("settings.set = %s, %v", r.Result, r.Error)
	}
	if len(cfg.sets) != 1 || cfg.sets[0] != [2]string{"sounds", "false"} {
		t.Errorf("Set called with %v", cfg.sets)
	}
	if r := one(t, s, `{"jsonrpc":"2.0","id":3,"method":"settings.setHotkey","params":{"accel":"<Control>F9"}}`); r.Error != nil || string(r.Result) != "null" {
		t.Fatalf("settings.setHotkey = %s, %v", r.Result, r.Error)
	}
	if cfg.hot != "<Control>F9" {
		t.Errorf("hotkey = %q", cfg.hot)
	}
	cfg.setEr = errors.New(`setting "x" cannot be changed here`)
	if r := one(t, s, `{"jsonrpc":"2.0","id":4,"method":"settings.set","params":{"key":"x","value":"1"}}`); r.Error == nil || r.Error.Code != CodeInternal {
		t.Errorf("a refused setting should be an engine error, got %+v", r)
	}
	if r := one(t, s, `{"jsonrpc":"2.0","id":5,"method":"settings.set","params":{"key":"x"}`+`,"extra":1}`); r.Error == nil {
		t.Error("unknown fields should be refused")
	}
}

// readEvents collects mic.level levels the server writes to pr.
func readEvents(pr io.Reader, levels chan<- float64) {
	sc := bufio.NewScanner(pr)
	for sc.Scan() {
		var n struct {
			Params MicLevelEvent `json:"params"`
		}
		if json.Unmarshal(sc.Bytes(), &n) == nil && n.Params.Type == "mic.level" {
			levels <- n.Params.Level
		}
	}
}

func TestMicTestLifecycle(t *testing.T) {
	mic := &fakeMic{level: 0.25}
	s := testServer(Hub{Mic: mic})
	s.mic.interval = 5 * time.Millisecond

	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	levels := make(chan float64, 1024)
	go readEvents(outR, levels)
	served := make(chan error, 1)
	go func() { served <- s.Serve(context.Background(), inR, outW) }()

	io.WriteString(inW, `{"jsonrpc":"2.0","id":1,"method":"settings.startMicTest","params":{"device":"USB Microphone"}}`+"\n")
	select {
	case l := <-levels:
		if l != 0.25 {
			t.Errorf("level = %v", l)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no mic.level event")
	}
	if !mic.isOpen() || mic.device != "USB Microphone" {
		t.Fatalf("mic open=%v device=%q", mic.isOpen(), mic.device)
	}

	// Stopping the test closes the mic and ends the events.
	io.WriteString(inW, `{"jsonrpc":"2.0","id":2,"method":"settings.stopMicTest"}`+"\n")
	waitFor(t, func() bool { return !mic.isOpen() })
	time.Sleep(30 * time.Millisecond)
	drain(levels)
	time.Sleep(40 * time.Millisecond)
	if len(levels) != 0 {
		t.Error("levels kept coming after the test stopped")
	}

	// A crashed Hub: stdin closes while a test runs. The sidecar leaves
	// the microphone closed.
	io.WriteString(inW, `{"jsonrpc":"2.0","id":3,"method":"settings.startMicTest","params":{"device":""}}`+"\n")
	waitFor(t, mic.isOpen)
	inW.Close()
	if err := <-served; err != nil {
		t.Fatalf("Serve: %v", err)
	}
	if mic.isOpen() {
		t.Error("the microphone is still open after stdin closed")
	}
	time.Sleep(30 * time.Millisecond) // let the reader pass on what was already written
	drain(levels)
	time.Sleep(40 * time.Millisecond)
	if len(levels) != 0 {
		t.Error("levels kept coming after stdin closed")
	}
	outW.Close()
}

func TestMicTestStartFailureLeavesNothingRunning(t *testing.T) {
	mic := &fakeMic{startEr: errors.New("no such device")}
	s := testServer(Hub{Mic: mic})
	r := one(t, s, `{"jsonrpc":"2.0","id":1,"method":"settings.startMicTest","params":{"device":"x"}}`)
	if r.Error == nil || !strings.Contains(r.Error.Message, "no such device") {
		t.Fatalf("got %+v", r)
	}
	if mic.isOpen() {
		t.Error("mic open after a failed start")
	}
}

func drain(c chan float64) {
	for {
		select {
		case <-c:
		default:
			return
		}
	}
}

func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	for i := 0; i < 200; i++ {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("condition not reached")
}
