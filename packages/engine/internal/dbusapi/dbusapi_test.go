package dbusapi_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/chirag3003/dictation/internal/dbusapi"
	"github.com/chirag3003/dictation/internal/dictation"
)

func serve(t *testing.T, b *fakeBackend) (*dbusapi.Server, *dbusapi.Client) {
	t.Helper()
	srv, c, _ := serveAt(t, b)
	return srv, c
}

// serveAt is serve that also returns the bus address.
func serveAt(t *testing.T, b *fakeBackend) (*dbusapi.Server, *dbusapi.Client, string) {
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
	return srv, dbusapi.NewClient(connect(t, addr)), addr
}

func TestClientMethodsReachTheService(t *testing.T) {
	b := &fakeBackend{state: dictation.Listening}
	_, c := serve(t, b)

	if err := c.Start(dbusapi.ModeHold); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := c.Start(dbusapi.ModeListen); err != nil {
		t.Fatalf("Start listen: %v", err)
	}
	if err := c.Start("bogus"); err == nil {
		t.Fatal("Start with an unknown mode succeeded")
	}
	if err := c.Stop(); !errors.Is(err, dbusapi.ErrNotListening) {
		t.Fatalf("Stop = %v, want ErrNotListening passed through", err)
	}
	if err := c.Cancel(); err != nil {
		t.Fatalf("Cancel: %v", err)
	}
	if got := b.callLog(); !slices.Equal(got, []string{"start", "start-no-insert", "stop", "cancel"}) {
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
			got <- "finished:" + r.Text + ":" + r.Timings.ReleaseToText.String()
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
	ev.Finished(dictation.Result{ID: 1, Text: "hello world", Timings: dictation.Timings{ReleaseToText: 165 * time.Millisecond}})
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

func TestHotkeyEventsReachTheService(t *testing.T) {
	b := &fakeBackend{state: dictation.Idle}
	addr := privateBus(t)
	srv, _ := dbusapi.NewServer(connect(t, addr))
	srv.RequestName()
	srv.Serve(b, func() int64 { return 0 })
	shell := connect(t, addr) // the extension's side

	obj := shell.Object(dbusapi.BusName, dbusapi.Path)
	if err := obj.Call(dbusapi.Interface+".HotkeyDown", 0).Err; err != nil {
		t.Fatalf("HotkeyDown: %v", err)
	}
	if err := obj.Call(dbusapi.Interface+".HotkeyUp", 0).Err; err != nil {
		t.Fatalf("HotkeyUp: %v", err)
	}
	if got := b.callLog(); !slices.Equal(got, []string{"down", "up"}) {
		t.Fatalf("calls = %v, want [down up]", got)
	}
}

// fakeShell stands in for the GNOME extension's Shell1 object.
type fakeShell struct{ got chan string }

func (f fakeShell) GetFocusedApp() (string, string, bool, string, *dbus.Error) {
	return "org.gnome.Ptyxis", "org.gnome.Ptyxis", true, "claude ~/src", nil
}

func (f fakeShell) Insert(text string) (string, *dbus.Error) {
	f.got <- text
	return "commit", nil
}

func TestInsertCallsTheExtension(t *testing.T) {
	addr := privateBus(t)
	ext := connect(t, addr)
	fs := fakeShell{got: make(chan string, 1)}
	if err := ext.Export(fs, dbusapi.ShellPath, dbusapi.ShellInterface); err != nil {
		t.Fatal(err)
	}
	if _, err := ext.RequestName(dbusapi.ShellBusName, 0); err != nil {
		t.Fatal(err)
	}

	sh := dbusapi.NewShell(connect(t, addr))
	method, err := sh.Insert("hello world")
	if err != nil {
		t.Fatalf("Insert: %v", err)
	}
	if method != "commit" || <-fs.got != "hello world" {
		t.Fatalf("Insert returned %q", method)
	}
}

func (f fakeShell) InsertFormatted(text, html string) (string, *dbus.Error) {
	f.got <- text + "|" + html
	return "paste", nil
}

func TestInsertFormattedSendsPlainTextAndHTML(t *testing.T) {
	addr := privateBus(t)
	ext := connect(t, addr)
	fs := fakeShell{got: make(chan string, 1)}
	if err := ext.Export(fs, dbusapi.ShellPath, dbusapi.ShellInterface); err != nil {
		t.Fatal(err)
	}
	if _, err := ext.RequestName(dbusapi.ShellBusName, 0); err != nil {
		t.Fatal(err)
	}
	method, err := dbusapi.NewShell(connect(t, addr)).InsertFormatted("- a", "<ul><li>a</li></ul>")
	if err != nil || method != "paste" {
		t.Fatalf("InsertFormatted = %q, %v", method, err)
	}
	if got := <-fs.got; got != "- a|<ul><li>a</li></ul>" {
		t.Fatalf("extension got %q", got)
	}
}

func TestInsertWithoutTheExtensionFails(t *testing.T) {
	sh := dbusapi.NewShell(connect(t, privateBus(t)))
	if _, err := sh.Insert("hello"); err == nil {
		t.Fatal("Insert succeeded with no extension on the bus")
	}
}

func TestFocusedAppComesFromTheExtension(t *testing.T) {
	addr := privateBus(t)
	ext := connect(t, addr)
	if err := ext.Export(fakeShell{}, dbusapi.ShellPath, dbusapi.ShellInterface); err != nil {
		t.Fatal(err)
	}
	if _, err := ext.RequestName(dbusapi.ShellBusName, 0); err != nil {
		t.Fatal(err)
	}

	app, err := dbusapi.NewShell(connect(t, addr)).FocusedApp()
	if err != nil {
		t.Fatalf("FocusedApp: %v", err)
	}
	want := dbusapi.App{ID: "org.gnome.Ptyxis", WMClass: "org.gnome.Ptyxis", Terminal: true, Title: "claude ~/src"}
	if app != want {
		t.Fatalf("FocusedApp = %+v, want %+v", app, want)
	}
}

func TestPauseAndSoundsReachTheService(t *testing.T) {
	b := &fakeBackend{state: dictation.Idle}
	srv, c := serve(t, b)
	srv.SetSounds(true)

	if err := c.SetPaused(true); err != nil {
		t.Fatalf("SetPaused: %v", err)
	}
	if err := c.SetPaused(false); err != nil {
		t.Fatalf("SetPaused: %v", err)
	}
	if got := b.callLog(); !slices.Equal(got, []string{"pause", "resume"}) {
		t.Fatalf("calls = %v", got)
	}
	on, err := c.Sounds()
	if err != nil || !on {
		t.Fatalf("Sounds = %v, %v; want true", on, err)
	}
}

func TestLiveTextInAppReachesTheExtension(t *testing.T) {
	srv, c := serve(t, &fakeBackend{state: dictation.Idle})
	if on, err := c.LiveTextInApp(); err != nil || on {
		t.Fatalf("LiveTextInApp = %v, %v; want false", on, err)
	}
	srv.SetLiveTextInApp(true)
	if on, err := c.LiveTextInApp(); err != nil || !on {
		t.Fatalf("LiveTextInApp = %v, %v; want true", on, err)
	}
}

func TestCleanupStatusReachesTheClient(t *testing.T) {
	srv, c := serve(t, &fakeBackend{state: dictation.Idle})
	if st, err := c.CleanupStatus(); err != nil || st != "" {
		t.Fatalf("CleanupStatus = %q, %v; want empty", st, err)
	}
	srv.SetCleanupStatus("llama-server not installed")
	if st, err := c.CleanupStatus(); err != nil || st != "llama-server not installed" {
		t.Fatalf("CleanupStatus = %q, %v", st, err)
	}
}
