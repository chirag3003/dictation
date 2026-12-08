package dbusapi_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/chirag3003/dictation/internal/dbusapi"
	"github.com/chirag3003/dictation/internal/dictation"
)

func serve(t *testing.T, b *fakeBackend) (*dbusapi.Server, *dbusapi.Client) {
	t.Helper()
	addr := privateBus(t)
	srv, err := dbusapi.NewServer(connect(t, addr))
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	if err := srv.RequestName(); err != nil {
		t.Fatalf("RequestName: %v", err)
	}
	srv.Serve(b, func() int64 { return 900 << 20 })
	return srv, dbusapi.NewClient(connect(t, addr))
}

func TestClientMethodsReachTheService(t *testing.T) {
	b := &fakeBackend{state: dictation.Listening}
	_, c := serve(t, b)

	if err := c.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := c.Stop(); !errors.Is(err, dbusapi.ErrNotListening) {
		t.Fatalf("Stop = %v, want ErrNotListening passed through", err)
	}
	if err := c.Cancel(); err != nil {
		t.Fatalf("Cancel: %v", err)
	}
	if got := b.callLog(); !slices.Equal(got, []string{"start", "stop", "cancel"}) {
		t.Fatalf("calls = %v", got)
	}
	st, err := c.State()
	if err != nil || st != dictation.Listening {
		t.Fatalf("State = %v, %v; want listening", st, err)
	}
}

func TestStatsReportMemoryModelAndLatencies(t *testing.T) {
	_, c := serve(t, &fakeBackend{state: dictation.Idle})
	st, err := c.Stats()
	if err != nil {
		t.Fatalf("Stats: %v", err)
	}
	if st.RSS != 900<<20 || st.Model != "fake-model" {
		t.Fatalf("Stats = %+v", st)
	}
	if !slices.Equal(st.Latencies, []time.Duration{150 * time.Millisecond, 170 * time.Millisecond}) {
		t.Fatalf("Latencies = %v", st.Latencies)
	}
}

func TestServiceEventsArriveAsSignals(t *testing.T) {
	srv, c := serve(t, &fakeBackend{state: dictation.Idle})

	got := make(chan string, 16)
	stop, err := c.Subscribe(dictation.Events{
		StateChanged: func(s dictation.State) { got <- "state:" + string(s) },
		Level:        func(r float64) { got <- "level" },
		LiveText:     func(s string) { got <- "live:" + s },
		Finished: func(r dictation.Result) {
			got <- "finished:" + r.Transcript + ":" + r.Timings.ReleaseToText.String()
		},
		Error: func(code, msg string) { got <- "error:" + code + ":" + msg },
	})
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}
	defer stop()

	ev := srv.Events()
	ev.StateChanged(dictation.Listening)
	ev.Level(0.25)
	ev.LiveText("hello")
	ev.Finished(dictation.Result{ID: 1, Transcript: "hello world", Timings: dictation.Timings{ReleaseToText: 165 * time.Millisecond}})
	ev.Error("mic", "no device")

	want := []string{"state:listening", "level", "live:hello", "finished:hello world:165ms", "error:mic:no device"}
	for _, w := range want {
		select {
		case g := <-got:
			if g != w {
				t.Fatalf("got signal %q, want %q", g, w)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("timed out waiting for %q", w)
		}
	}
}

func TestCallsBeforeServeReportNotReady(t *testing.T) {
	addr := privateBus(t)
	srv, err := dbusapi.NewServer(connect(t, addr))
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.RequestName(); err != nil {
		t.Fatal(err)
	}
	c := dbusapi.NewClient(connect(t, addr))
	if _, err := c.State(); !errors.Is(err, dbusapi.ErrNotReady) {
		t.Fatalf("State before Serve = %v, want ErrNotReady", err)
	}
}

func TestSecondInstanceCannotClaimTheName(t *testing.T) {
	addr := privateBus(t)
	first, _ := dbusapi.NewServer(connect(t, addr))
	if err := first.RequestName(); err != nil {
		t.Fatal(err)
	}
	second, _ := dbusapi.NewServer(connect(t, addr))
	if err := second.RequestName(); err == nil {
		t.Fatal("second instance claimed the bus name")
	}
}
