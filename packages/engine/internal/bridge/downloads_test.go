package bridge

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/chirag3003/dictation/internal/hub"
)

// scriptedModels reports a scripted download state per call, then the last
// one for good; the actions record what was asked of them.
type scriptedModels struct {
	fixedModels
	mu    sync.Mutex
	steps [][2]interface{} // per poll: speech model, cleanup model
	calls []string
	fail  error
}

func (m *scriptedModels) step() [2]interface{} {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.steps[0]
	if len(m.steps) > 1 {
		m.steps = m.steps[1:]
	}
	return s
}

func (m *scriptedModels) Models() ([]hub.Model, error) {
	if s := m.step()[0]; s != nil {
		return []hub.Model{s.(hub.Model)}, nil
	}
	return nil, nil
}

func (m *scriptedModels) CleanupModels() ([]hub.CleanupModel, error) { return nil, nil }

func (m *scriptedModels) Download(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls = append(m.calls, "download "+id)
	return m.fail
}

func (m *scriptedModels) DeleteCleanup(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls = append(m.calls, "cleanupDelete "+id)
	return m.fail
}

// TestModelActions: the actions reach the Hub logic with the model id,
// answer null, and a refusal comes back as an error carrying its message.
func TestModelActions(t *testing.T) {
	m := &scriptedModels{steps: [][2]interface{}{{nil, nil}}}
	s := testServer(Hub{Models: m})
	for _, method := range []string{"models.download", "models.cleanupDelete"} {
		resp := one(t, s, `{"jsonrpc":"2.0","id":1,"method":"`+method+`","params":{"id":"x"}}`+"\n")
		if resp.Error != nil || string(resp.Result) != "null" {
			t.Errorf("%s = %+v / %s, want null", method, resp.Error, resp.Result)
		}
	}
	if got := strings.Join(m.calls, ","); got != "download x,cleanupDelete x" {
		t.Errorf("calls = %q", got)
	}
	m.fail = errors.New("this is the model in use; select another one first")
	resp := one(t, s, `{"jsonrpc":"2.0","id":1,"method":"models.cleanupDelete","params":{"id":"x"}}`+"\n")
	if resp.Error == nil || resp.Error.Message != m.fail.Error() {
		t.Errorf("error = %+v, want %q", resp.Error, m.fail)
	}
}

// TestWatchDownloads: progress is pushed while a download runs, once more
// when it finishes with its total, and a failure carries the error.
func TestWatchDownloads(t *testing.T) {
	run := func(steps ...hub.Model) string {
		var ss [][2]interface{}
		for _, st := range steps {
			ss = append(ss, [2]interface{}{st, nil})
		}
		var out syncBuffer
		s := New(Hub{Models: &scriptedModels{steps: ss}}, &bytes.Buffer{})
		s.out = &out
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() { s.WatchDownloads(ctx, time.Millisecond); close(done) }()
		deadline := time.After(2 * time.Second)
		for !strings.Contains(out.String(), `"id"`) || strings.Count(out.String(), "\n") < len(steps) {
			select {
			case <-deadline:
				t.Fatalf("timed out; got %q", out.String())
			case <-time.After(time.Millisecond):
			}
		}
		cancel()
		<-done
		return out.String()
	}

	got := run(
		hub.Model{ID: "m", Downloading: true, Done: 10, Total: 100},
		hub.Model{ID: "m", Downloading: true, Done: 60, Total: 100},
		hub.Model{ID: "m", Done: 60, Total: 100},
	)
	lines := strings.Split(strings.TrimSpace(got), "\n")
	if len(lines) < 3 || !strings.Contains(lines[0], `"done":10,"total":100`) ||
		!strings.Contains(lines[2], `"done":100,"total":100`) || strings.Contains(got, `"error"`) {
		t.Errorf("progress lines = %q", got)
	}

	got = run(hub.Model{ID: "m", Done: 5, Total: 100, Error: "download failed: 404"})
	if !strings.Contains(got, `"error":"download failed: 404"`) {
		t.Errorf("failure line = %q", got)
	}
	if n := strings.Count(got, "\n"); n != 1 {
		t.Errorf("a failure is reported once, got %d lines", n)
	}
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}
