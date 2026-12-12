package bridge

import (
	"context"
	"sync"
	"time"

	"github.com/chirag3003/dictation/internal/hub"
)

// micEvery is how often the sidecar reads the mic test's level and pushes
// it as a mic.level event (the Hub's meter moves at about 12 fps).
const micEvery = 80 * time.Millisecond

// ConfigAPI is hub.Settings's Get, Set and SetHotkey, the parts the
// Settings screen's General, History & privacy and Advanced pages use.
// Set returns what became of the change, as dictionary changes do.
type ConfigAPI interface {
	Get() (hub.Values, error)
	Set(key, value string) (hub.Result, error)
	SetHotkey(accel string) error
}

// MicAPI is hub.Setup's mic test: StartMicTest opens a microphone ("" for
// the default), MicLevel reads its latest level and StopMicTest closes it.
type MicAPI interface {
	StartMicTest(device string) error
	MicLevel() float64
	StopMicTest()
}

// settingSetParams is settings.set's params (`contract.ts`).
type settingSetParams struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// hotkeyParams is settings.setHotkey's params (`contract.ts`).
type hotkeyParams struct {
	Accel string `json:"accel"`
}

// micStartParams is settings.startMicTest's params (`contract.ts`).
type micStartParams struct {
	Device string `json:"device"`
}

// MicLevelEvent is the mic.level Hub event (`HubEvent` in contract.ts).
type MicLevelEvent struct {
	Type  string  `json:"type"`
	Level float64 `json:"level"`
}

// micTest runs the mic test's polling: while a test is on, it reads the
// level every interval and emits it. At most one test runs; Stop (also
// called when stdin closes) always releases the microphone.
type micTest struct {
	mic      MicAPI
	emit     func(any)
	interval time.Duration

	mu     sync.Mutex
	cancel context.CancelFunc
	done   chan struct{}
}

func (m *micTest) start(device string) error {
	m.stop()
	if err := m.mic.StartMicTest(device); err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	m.mu.Lock()
	m.cancel, m.done = cancel, done
	m.mu.Unlock()
	go func() {
		defer close(done)
		t := time.NewTicker(m.interval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				m.emit(MicLevelEvent{Type: "mic.level", Level: m.mic.MicLevel()})
			}
		}
	}()
	return nil
}

// stop ends the polling, waits for it, then closes the microphone, so no
// level is emitted after it returns.
func (m *micTest) stop() {
	m.mu.Lock()
	cancel, done := m.cancel, m.done
	m.cancel, m.done = nil, nil
	m.mu.Unlock()
	if cancel != nil {
		cancel()
		<-done
	}
	m.mic.StopMicTest()
}

// registerSettingsMethods registers the Settings screen's methods.
func registerSettingsMethods(r *Registry, h Hub, mt *micTest) {
	if h.Config != nil {
		DeclareVoid(r, "settings.get", true, func(context.Context) (hub.Values, error) {
			return h.Config.Get()
		})
		Declare(r, "settings.set", false, settingSetParams{Key: "sounds", Value: "true"},
			func(_ context.Context, p settingSetParams) (hub.Result, error) {
				return h.Config.Set(p.Key, p.Value)
			})
		Declare(r, "settings.setHotkey", false, hotkeyParams{Accel: "<Super>z"},
			func(_ context.Context, p hotkeyParams) (any, error) {
				return nil, h.Config.SetHotkey(p.Accel)
			})
	}
	if mt != nil {
		Declare(r, "settings.startMicTest", false, micStartParams{Device: ""},
			func(_ context.Context, p micStartParams) (any, error) {
				return nil, mt.start(p.Device)
			})
		DeclareVoid(r, "settings.micLevel", true, func(context.Context) (float64, error) {
			return mt.mic.MicLevel(), nil
		})
		DeclareVoid(r, "settings.stopMicTest", false, func(context.Context) (any, error) {
			mt.stop()
			return nil, nil
		})
	}
}
