package bridge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/chirag3003/dictation/internal/hub"
	"github.com/chirag3003/dictation/internal/style"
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
func (f fakeHub) MarkDone() error { return f.err }
func (f fakeHub) EnableExtension() (hub.ExtStatus, error) {
	return hub.ExtStatus{State: "enabled"}, f.err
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
	var lines []string
	for _, l := range serve(t, s, req) {
		if !strings.Contains(l, `"method":"`+EventMethod+`"`) { // pushed events are not answers
			lines = append(lines, l)
		}
	}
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

// fakeStyles is a StylesAPI whose Styles the test owns, so every Styles
// method can be driven through the protocol.
type fakeStyles struct {
	styles []style.Style
	last   []style.Style // what the last save replaced the list with
}

func (f *fakeStyles) List() (hub.StylesPage, error) {
	p := hub.StylesPage{Active: true, Styles: []hub.StyleView{}}
	for _, s := range f.styles {
		p.Styles = append(p.Styles, hub.StyleView{Style: s, Warnings: []string{}})
	}
	return p, nil
}

func (f *fakeStyles) Save(ss []style.Style) (hub.Result, error) {
	f.last, f.styles = ss, ss
	return hub.Result{Applied: true}, nil
}

func (f *fakeStyles) Add(name string) (string, error) {
	f.styles = append(f.styles, style.Style{ID: "custom-1", Name: name})
	return "custom-1", nil
}

func (f *fakeStyles) Delete(id string) (hub.Result, error) {
	return f.Save(append(f.styles[:0:0], filterStyles(f.styles, id)...))
}

func (f *fakeStyles) Reset(id string) (hub.Result, error) {
	return f.Save(f.styles)
}

func (f *fakeStyles) Try(style.Style, string) (hub.TryResult, error) {
	return hub.TryResult{Text: "Ship it on Friday.", Verdict: "accepted"}, nil
}

func filterStyles(ss []style.Style, drop string) []style.Style {
	var out []style.Style
	for _, s := range ss {
		if s.ID != drop {
			out = append(out, s)
		}
	}
	return out
}

func TestServeStylesMethods(t *testing.T) {
	fs := &fakeStyles{styles: []style.Style{{ID: style.DefaultID, Name: "Default", Formatting: true}}}
	s := testServer(Hub{Styles: fs, InstalledApps: func() []hub.InstalledApp {
		return []hub.InstalledApp{{ID: "thunderbird", Name: "Thunderbird", WMClass: "thunderbird"}}
	}})

	list := one(t, s, `{"jsonrpc":"2.0","id":1,"method":"styles.list"}`+"\n")
	if list.Error != nil {
		t.Fatalf("styles.list: %+v", list.Error)
	}
	if !bytes.Contains(list.Result, []byte(`"name":"Default"`)) {
		t.Errorf("styles.list = %s, want the Default Style", list.Result)
	}

	apps := one(t, s, `{"jsonrpc":"2.0","id":2,"method":"styles.installedApps"}`+"\n")
	if apps.Error != nil {
		t.Fatalf("styles.installedApps: %+v", apps.Error)
	}
	if !bytes.Contains(apps.Result, []byte(`"wmClass":"thunderbird"`)) {
		t.Errorf("styles.installedApps = %s, want Thunderbird", apps.Result)
	}

	save := one(t, s, `{"jsonrpc":"2.0","id":3,"method":"styles.save","params":{"styles":[{"id":"custom-2","name":"Notes","matches":[{"app":"notes","title":""}],"instructions":"","examples":[],"formatting":false,"mayRewrite":false,"shortParagraphs":false}]}}`+"\n")
	if save.Error != nil {
		t.Fatalf("styles.save: %+v", save.Error)
	}
	if !bytes.Contains(save.Result, []byte(`"applied":true`)) {
		t.Errorf("styles.save = %s, want applied", save.Result)
	}
	if len(fs.last) != 1 || fs.last[0].Name != "Notes" || fs.last[0].Matches[0].App != "notes" {
		t.Fatalf("saved %+v, want the one Notes Style", fs.last)
	}

	add := one(t, s, `{"jsonrpc":"2.0","id":4,"method":"styles.add","params":{"name":"Standup"}}`+"\n")
	if add.Error != nil {
		t.Fatalf("styles.add: %+v", add.Error)
	}
	if !bytes.Contains(add.Result, []byte(`"id":"custom-1"`)) {
		t.Errorf("styles.add = %s, want the new id", add.Result)
	}

	del := one(t, s, `{"jsonrpc":"2.0","id":5,"method":"styles.delete","params":{"id":"custom-2"}}`+"\n")
	if del.Error != nil {
		t.Fatalf("styles.delete: %+v", del.Error)
	}
	if len(fs.last) != 1 || fs.last[0].ID != "custom-1" {
		t.Errorf("after delete: %+v, want only the added Style left", fs.last)
	}

	reset := one(t, s, `{"jsonrpc":"2.0","id":6,"method":"styles.reset","params":{"id":"custom-1"}}`+"\n")
	if reset.Error != nil {
		t.Fatalf("styles.reset: %+v", reset.Error)
	}

	try := one(t, s, `{"jsonrpc":"2.0","id":7,"method":"styles.try","params":{"style":{"id":"default","name":"Default","formatting":true,"mayRewrite":false},"text":"um ship it"}}`+"\n")
	if try.Error != nil {
		t.Fatalf("styles.try: %+v", try.Error)
	}
	if !bytes.Contains(try.Result, []byte(`"verdict":"accepted"`)) {
		t.Errorf("styles.try = %s, want the verdict", try.Result)
	}
}

func TestServeStylesBadParams(t *testing.T) {
	s := testServer(Hub{Styles: &fakeStyles{}})
	for _, tc := range []struct{ name, req string }{
		{"unknown field", `{"jsonrpc":"2.0","id":1,"method":"styles.save","params":{"styles":[],"x":1}}`},
		{"style as a string", `{"jsonrpc":"2.0","id":1,"method":"styles.try","params":{"style":"default","text":"hi"}}`},
		{"id not a string", `{"jsonrpc":"2.0","id":1,"method":"styles.delete","params":{"id":7}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if resp := one(t, s, tc.req+"\n"); resp.Error == nil || resp.Error.Code != CodeParams {
				t.Errorf("error = %+v, want code %d", resp.Error, CodeParams)
			}
		})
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

// fakeDictionary is a DictionaryAPI recording the calls it is given.
type fakeDictionary struct {
	entries []hub.DictEntry
	calls   []string
	err     error
}

func (f *fakeDictionary) List() ([]hub.DictEntry, error) { return f.entries, f.err }

func (f *fakeDictionary) Add(phrase string, boost float64) (hub.Result, error) {
	f.calls = append(f.calls, fmt.Sprintf("add %s %g", phrase, boost))
	return hub.Result{Applied: true}, f.err
}

func (f *fakeDictionary) Edit(old, phrase string, boost float64) (hub.Result, error) {
	f.calls = append(f.calls, fmt.Sprintf("edit %s %s %g", old, phrase, boost))
	return hub.Result{Applied: true}, f.err
}

func (f *fakeDictionary) Remove(phrase string) (hub.Result, error) {
	f.calls = append(f.calls, "remove "+phrase)
	return hub.Result{Applied: true}, f.err
}

type fakeModels struct {
	fixedModels
	models []hub.Model
	err    error
}

func (f fakeModels) Models() ([]hub.Model, error) { return f.models, f.err }

func TestServeDictionaryMethods(t *testing.T) {
	d := &fakeDictionary{entries: []hub.DictEntry{{Phrase: "Kubernetes", Boost: 0}}}
	s := testServer(Hub{
		Dictionary: d,
		Models:     fakeModels{models: []hub.Model{{ID: "m1", Name: "Model One", Selected: true}}},
	})

	var entries []hub.DictEntry
	resp := one(t, s, `{"jsonrpc":"2.0","id":1,"method":"dictionary.list"}`+"\n")
	if resp.Error != nil {
		t.Fatalf("unexpected error: %+v", resp.Error)
	}
	if err := json.Unmarshal(resp.Result, &entries); err != nil {
		t.Fatalf("result not a []DictEntry: %v", err)
	}
	if len(entries) != 1 || entries[0].Phrase != "Kubernetes" {
		t.Errorf("entries = %+v, want just Kubernetes", entries)
	}

	for _, tc := range []struct{ req, want string }{
		{`{"jsonrpc":"2.0","id":2,"method":"dictionary.add","params":{"phrase":"Wails","boost":3}}`, "add Wails 3"},
		{`{"jsonrpc":"2.0","id":3,"method":"dictionary.edit","params":{"old":"Wails","phrase":"wails","boost":5}}`, "edit Wails wails 5"},
		{`{"jsonrpc":"2.0","id":4,"method":"dictionary.remove","params":{"phrase":"wails"}}`, "remove wails"},
	} {
		resp := one(t, s, tc.req+"\n")
		if resp.Error != nil {
			t.Fatalf("%s: unexpected error: %+v", tc.req, resp.Error)
		}
		var r hub.Result
		if err := json.Unmarshal(resp.Result, &r); err != nil {
			t.Fatalf("result not a Result: %v", err)
		}
		if !r.Applied {
			t.Errorf("%s: result = %+v, want applied", tc.req, r)
		}
		if got := d.calls[len(d.calls)-1]; got != tc.want {
			t.Errorf("call = %q, want %q", got, tc.want)
		}
	}

	var models []hub.Model
	resp = one(t, s, `{"jsonrpc":"2.0","id":5,"method":"models.list"}`+"\n")
	if resp.Error != nil {
		t.Fatalf("unexpected error: %+v", resp.Error)
	}
	if err := json.Unmarshal(resp.Result, &models); err != nil {
		t.Fatalf("result not a []Model: %v", err)
	}
	if len(models) != 1 || models[0].Name != "Model One" || !models[0].Selected {
		t.Errorf("models = %+v, want one selected Model One", models)
	}
}

func TestServeDictionaryHandlerError(t *testing.T) {
	s := testServer(Hub{Dictionary: &fakeDictionary{err: errors.New("dictionary.txt is broken")}})
	resp := one(t, s, `{"jsonrpc":"2.0","id":1,"method":"dictionary.list"}`+"\n")
	if resp.Error == nil || resp.Error.Code != CodeInternal {
		t.Fatalf("error = %+v, want code %d", resp.Error, CodeInternal)
	}
	if !strings.Contains(resp.Error.Message, "dictionary.txt is broken") {
		t.Errorf("message = %q, want the handler's error", resp.Error.Message)
	}
}

func TestServeDictionaryBadParams(t *testing.T) {
	s := testServer(Hub{Dictionary: &fakeDictionary{}})
	for _, req := range []string{
		`{"jsonrpc":"2.0","id":1,"method":"dictionary.add","params":{"phrase":"x","boost":"3"}}`,
		`{"jsonrpc":"2.0","id":1,"method":"dictionary.edit","params":{"old":"x","phrase":"y","boost":1,"note":"n"}}`,
		`{"jsonrpc":"2.0","id":1,"method":"dictionary.remove","params":{"phrase":"x","boost":0}}`,
	} {
		resp := one(t, s, req+"\n")
		if resp.Error == nil || resp.Error.Code != CodeParams {
			t.Errorf("%s: error = %+v, want code %d", req, resp.Error, CodeParams)
		}
	}
}
