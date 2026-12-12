package bridge

import (
	"bytes"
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

// fakeHub is the Go Hub logic with canned answers.
type fakeHub struct {
	summary    hub.Summary
	page       hub.Page
	text       string
	transcript string
	err        error
}

func (f fakeHub) Summary() (hub.Summary, error) { return f.summary, f.err }
func (f fakeHub) List(string) (hub.Page, error) { return f.page, f.err }
func (f fakeHub) Delete(int64) error            { return f.err }
func (f fakeHub) Text(int64) (string, error)    { return f.text, f.err }
func (f fakeHub) Transcript(int64) (string, error) {
	return f.transcript, f.err
}
func (f fakeHub) Reinsert(int64) (string, error) { return "paste", f.err }
func (f fakeHub) Status() hub.SetupStatus {
	return hub.SetupStatus{Done: true, Extension: hub.ExtStatus{State: "enabled"}}
}

func testServer(h Hub) *Server {
	h.Version = "0.0.0-test"
	return New(h, io.Discard)
}

// serve feeds in to the server and returns every line written.
func serve(t *testing.T, s *Server, in string) []string {
	t.Helper()
	var out bytes.Buffer
	if err := s.Serve(context.Background(), strings.NewReader(in), &out); err != nil {
		t.Fatalf("Serve: %v", err)
	}
	lines := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
	if len(lines) == 1 && lines[0] == "" {
		return nil
	}
	return lines
}

// one decodes the single response of a one-request exchange.
func one(t *testing.T, s *Server, req string) response {
	t.Helper()
	lines := serve(t, s, req)
	if len(lines) != 1 {
		t.Fatalf("got %d response lines, want 1: %q", len(lines), lines)
	}
	var resp response
	if err := json.Unmarshal([]byte(lines[0]), &resp); err != nil {
		t.Fatalf("decoding response %q: %v", lines[0], err)
	}
	return resp
}

func TestServeDispatch(t *testing.T) {
	s := testServer(Hub{History: fakeHub{}, Settings: fakeHub{}, Setup: fakeHub{}})
	resp := one(t, s, `{"jsonrpc":"2.0","id":1,"method":"settings.summary"}`+"\n")
	if resp.Error != nil {
		t.Fatalf("unexpected error: %+v", resp.Error)
	}
	if string(resp.ID) != "1" {
		t.Errorf("id = %s, want 1", resp.ID)
	}
	var sum hub.Summary
	if err := json.Unmarshal(resp.Result, &sum); err != nil {
		t.Fatalf("result not a Summary: %v", err)
	}
	if (sum != hub.Summary{}) {
		t.Errorf("result = %+v, want the zero Summary", sum)
	}
}

func TestServePassesParams(t *testing.T) {
	f := fakeHub{page: hub.Page{State: hub.StateOK, Entries: []hub.Entry{{ID: 7}}}}
	s := testServer(Hub{History: f})
	resp := one(t, s, `{"jsonrpc":"2.0","id":"a","method":"history.list","params":{"query":"dom"}}`+"\n")
	if resp.Error != nil {
		t.Fatalf("unexpected error: %+v", resp.Error)
	}
	var page hub.Page
	if err := json.Unmarshal(resp.Result, &page); err != nil {
		t.Fatalf("result not a Page: %v", err)
	}
	if page.State != hub.StateOK || len(page.Entries) != 1 || page.Entries[0].ID != 7 {
		t.Errorf("result = %+v, want one entry with id 7", page)
	}
}

// TestServeHistoryEntryMethods calls the per-entry Home methods through
// the protocol: Copy and CopyTranscript return their text, Delete answers
// null and Reinsert returns the Insertion method.
func TestServeHistoryEntryMethods(t *testing.T) {
	f := fakeHub{text: "Ship it Friday.", transcript: "um ship it friday"}
	s := testServer(Hub{History: f})
	for _, tc := range []struct{ method, want string }{
		{"history.copy", `"Ship it Friday."`},
		{"history.copyTranscript", `"um ship it friday"`},
		{"history.delete", `null`},
		{"history.reinsert", `"paste"`},
	} {
		req := `{"jsonrpc":"2.0","id":1,"method":"` + tc.method + `","params":{"id":7}}` + "\n"
		resp := one(t, s, req)
		if resp.Error != nil {
			t.Fatalf("%s: unexpected error %+v", tc.method, resp.Error)
		}
		if string(resp.Result) != tc.want {
			t.Errorf("%s result = %s, want %s", tc.method, resp.Result, tc.want)
		}
	}
	// Every entry method takes an integer id, nothing else.
	if resp := one(t, s, `{"jsonrpc":"2.0","id":1,"method":"history.copy","params":{"query":"x"}}`+"\n"); resp.Error == nil || resp.Error.Code != CodeParams {
		t.Errorf("history.copy without id: error = %+v, want code %d", resp.Error, CodeParams)
	}
}

func TestServeAbsentParams(t *testing.T) {
	s := testServer(Hub{Settings: fakeHub{}})
	for _, req := range []string{
		`{"jsonrpc":"2.0","id":1,"method":"settings.summary"}`,
		`{"jsonrpc":"2.0","id":1,"method":"settings.summary","params":null}`,
		`{"jsonrpc":"2.0","id":1,"method":"settings.summary","params":{}}`,
	} {
		if resp := one(t, s, req+"\n"); resp.Error != nil {
			t.Errorf("%s: unexpected error %+v", req, resp.Error)
		}
	}
}

func TestServeErrors(t *testing.T) {
	s := testServer(Hub{History: fakeHub{}})
	for _, tc := range []struct {
		name string
		req  string
		code int
	}{
		{"parse", "this is not JSON\n", CodeParse},
		{"not a request", `{"jsonrpc":"1.0","id":1,"method":"history.list"}` + "\n", CodeRequest},
		{"no method", `{"jsonrpc":"2.0","id":1,"method":"no.such.method"}` + "\n", CodeMethod},
		{"bad params", `{"jsonrpc":"2.0","id":1,"method":"history.list","params":{"query":3}}` + "\n", CodeParams},
		{"unknown params field", `{"jsonrpc":"2.0","id":1,"method":"history.list","params":{"q":"x"}}` + "\n", CodeParams},
		{"params for a void method", `{"jsonrpc":"2.0","id":1,"method":"platform.info","params":{"x":1}}` + "\n", CodeParams},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resp := one(t, s, tc.req)
			if resp.Error == nil {
				t.Fatalf("no error in %s", resp.Result)
			}
			if resp.Error.Code != tc.code {
				t.Errorf("code = %d, want %d (%s)", resp.Error.Code, tc.code, resp.Error.Message)
			}
			if resp.Result != nil {
				t.Errorf("result alongside error: %s", resp.Result)
			}
		})
	}
}

func TestServeHandlerError(t *testing.T) {
	s := testServer(Hub{Settings: fakeHub{err: errors.New("config.toml is broken")}})
	resp := one(t, s, `{"jsonrpc":"2.0","id":1,"method":"settings.summary"}`+"\n")
	if resp.Error == nil || resp.Error.Code != CodeInternal {
		t.Fatalf("error = %+v, want code %d", resp.Error, CodeInternal)
	}
	if !strings.Contains(resp.Error.Message, "config.toml is broken") {
		t.Errorf("message = %q, want the handler's error", resp.Error.Message)
	}
}

func TestServeNotificationsGetNoResponse(t *testing.T) {
	s := testServer(Hub{Settings: fakeHub{}, History: fakeHub{}})
	lines := serve(t, s,
		`{"jsonrpc":"2.0","method":"settings.summary"}`+"\n"+
			`{"jsonrpc":"2.0","method":"no.such.method"}`+"\n")
	if len(lines) != 0 {
		t.Fatalf("notification answered: %q", lines)
	}
}

func TestServeExitsOnEOF(t *testing.T) {
	s := testServer(Hub{Settings: fakeHub{}})
	done := make(chan error, 1)
	go func() {
		var out bytes.Buffer
		done <- s.Serve(context.Background(), strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"settings.summary"}`), &out)
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Serve on EOF: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Serve did not return when stdin closed")
	}
}

func TestServeCancel(t *testing.T) {
	s := testServer(Hub{Settings: fakeHub{}})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var out bytes.Buffer
	if err := s.Serve(ctx, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"settings.summary"}`+"\n"), &out); !errors.Is(err, context.Canceled) {
		t.Fatalf("Serve with a canceled context: %v, want context.Canceled", err)
	}
}

func TestEmitNotification(t *testing.T) {
	s := testServer(Hub{})
	var out bytes.Buffer
	s.mu.Lock()
	s.out = &out
	s.mu.Unlock()
	s.Emit(EngineStatus{Type: "engine.status", Connection: "connected"})
	var n notification
	if err := json.Unmarshal(bytes.TrimSpace(out.Bytes()), &n); err != nil {
		t.Fatalf("decoding notification %q: %v", out.String(), err)
	}
	if n.Method != EventMethod {
		t.Errorf("notification method = %q, want %q", n.Method, EventMethod)
	}
	if bytes.Contains(out.Bytes(), []byte(`"id"`)) {
		t.Errorf("notification carries an id: %s", out.String())
	}
	if !bytes.Contains(n.Params, []byte(`"connection":"connected"`)) {
		t.Errorf("params = %s, want the engine.status event", n.Params)
	}
}

func TestWatchState(t *testing.T) {
	h := &mutHub{page: hub.Page{State: hub.StateServiceDown}}
	s := testServer(Hub{History: h})
	out := &safeBuffer{}
	s.mu.Lock()
	s.out = out
	s.mu.Unlock()
	ctx, cancel := context.WithCancel(context.Background())
	go s.WatchState(ctx, 5*time.Millisecond)

	wait := func(want string) {
		t.Helper()
		for i := 0; i < 100; i++ {
			if strings.Contains(out.String(), want) {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatalf("no %q event in %s", want, out.String())
	}
	wait(`"connection":"service-down"`)
	time.Sleep(20 * time.Millisecond) // unchanged: no second event
	h.set(hub.Page{State: hub.StateOK})
	wait(`"connection":"connected"`)
	cancel()
	if got := strings.Count(out.String(), "engine.status"); got != 2 {
		t.Fatalf("emitted %d events, want 2 (a change and a recovery): %s", got, out.String())
	}
}

// mutHub is a HistoryAPI whose page the test changes.
type mutHub struct {
	mu   sync.Mutex
	page hub.Page
}

func (m *mutHub) List(string) (hub.Page, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.page, nil
}

func (m *mutHub) Delete(int64) error               { return nil }
func (m *mutHub) Text(int64) (string, error)       { return "", nil }
func (m *mutHub) Transcript(int64) (string, error) { return "", nil }
func (m *mutHub) Reinsert(int64) (string, error)   { return "", nil }

func (m *mutHub) set(p hub.Page) {
	m.mu.Lock()
	m.page = p
	m.mu.Unlock()
}

// safeBuffer is a bytes.Buffer safe to read while the watcher writes.
type safeBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *safeBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *safeBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}
