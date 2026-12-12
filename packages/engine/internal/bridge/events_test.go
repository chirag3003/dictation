package bridge

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/chirag3003/dictation/internal/hub"
)

// notifications returns the event lines Serve wrote, without the responses.
func eventTypes(out string) []string {
	var got []string
	for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
		if strings.Contains(l, `"method":"`+EventMethod+`"`) {
			got = append(got, l)
		}
	}
	return got
}

func TestMutationsEmitChangedEvents(t *testing.T) {
	cfg := &recordConfig{fixedConfig: fixedConfig{values: hub.Values{Devices: []string{}}}}
	s := testServer(Hub{History: fakeHub{}, Config: cfg})
	cases := []struct{ req, event string }{
		{`{"jsonrpc":"2.0","id":1,"method":"history.delete","params":{"id":1}}`, "history.changed"},
		{`{"jsonrpc":"2.0","id":2,"method":"history.reinsert","params":{"id":1}}`, "history.changed"},
		{`{"jsonrpc":"2.0","id":3,"method":"settings.set","params":{"key":"sounds","value":"true"}}`, "settings.changed"},
		{`{"jsonrpc":"2.0","id":4,"method":"settings.setHotkey","params":{"accel":"<Super>z"}}`, "settings.changed"},
	}
	for _, c := range cases {
		var out safeBuffer
		if err := s.Serve(context.Background(), strings.NewReader(c.req+"\n"), &out); err != nil {
			t.Fatal(err)
		}
		ev := eventTypes(out.String())
		if len(ev) != 1 || !strings.Contains(ev[0], `"type":"`+c.event+`"`) {
			t.Errorf("%s: events = %q, want one %s", c.req, ev, c.event)
		}
	}
}

func TestFailedMutationEmitsNothing(t *testing.T) {
	cfg := &recordConfig{fixedConfig: fixedConfig{values: hub.Values{Devices: []string{}}}, setEr: errors.New("no")}
	s := testServer(Hub{History: fakeHub{err: errors.New("gone")}, Config: cfg})
	var out safeBuffer
	in := `{"jsonrpc":"2.0","id":1,"method":"history.delete","params":{"id":1}}` + "\n" +
		`{"jsonrpc":"2.0","id":2,"method":"settings.set","params":{"key":"x","value":"1"}}` + "\n"
	if err := s.Serve(context.Background(), strings.NewReader(in), &out); err != nil {
		t.Fatal(err)
	}
	if ev := eventTypes(out.String()); len(ev) != 0 {
		t.Errorf("failed calls emitted %q", ev)
	}
}

// TestWatchStateEmitsHistoryChanged: the first probe is a baseline, a
// later change to the history pushes history.changed once.
func TestWatchStateEmitsHistoryChanged(t *testing.T) {
	h := &mutHub{page: hub.Page{State: hub.StateOK, Entries: []hub.Entry{{ID: 1}}}}
	s := testServer(Hub{History: h})
	out := &safeBuffer{}
	s.mu.Lock()
	s.out = out
	s.mu.Unlock()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go s.WatchState(ctx, 5*time.Millisecond)
	wait := func(want string) {
		t.Helper()
		for i := 0; i < 200; i++ {
			if strings.Contains(out.String(), want) {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatalf("no %q in %s", want, out.String())
	}
	wait("engine.status")
	time.Sleep(30 * time.Millisecond)
	if strings.Contains(out.String(), "history.changed") {
		t.Fatalf("baseline probe emitted history.changed: %s", out.String())
	}
	h.set(hub.Page{State: hub.StateOK, Entries: []hub.Entry{{ID: 2}, {ID: 1}}})
	wait("history.changed")
	time.Sleep(30 * time.Millisecond)
	if n := strings.Count(out.String(), "history.changed"); n != 1 {
		t.Errorf("history.changed emitted %d times, want 1", n)
	}
}
