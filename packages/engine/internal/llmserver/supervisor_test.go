package llmserver_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/chirag3003/dictation/internal/llmserver"
)

// The test binary doubles as a fake llama-server: with FAKE_LLAMA_SERVER=1
// it serves /health and /v1/chat/completions on the --port it is given.
// Chat completions take FAKE_LLAMA_CHAT_DELAY, answer with
// FAKE_LLAMA_CHAT_STATUS (default 200), and are appended to the file
// FAKE_LLAMA_CHAT_LOG once answered, one request body per line. With
// FAKE_LLAMA_CHAT_CRASH_ONCE set to a path that does not exist yet, the
// first chat completion of any child creates it and crashes that child.
func TestMain(m *testing.M) {
	if os.Getenv("FAKE_LLAMA_SERVER") == "1" {
		fakeServer()
		return
	}
	os.Exit(m.Run())
}

func fakeServer() {
	port := ""
	for i, a := range os.Args {
		if a == "--port" && i+1 < len(os.Args) {
			port = os.Args[i+1]
		}
	}
	if d, err := time.ParseDuration(os.Getenv("FAKE_LLAMA_DELAY")); err == nil {
		time.Sleep(d) // a slow model load
	}
	http.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"status":"ok"}`)
	})
	var logMu sync.Mutex
	http.HandleFunc("/v1/chat/completions", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if p := os.Getenv("FAKE_LLAMA_CHAT_CRASH_ONCE"); p != "" {
			if f, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL, 0o644); err == nil {
				f.Close()
				crashHoldingConn(w)
			}
		}
		if d, err := time.ParseDuration(os.Getenv("FAKE_LLAMA_CHAT_DELAY")); err == nil {
			time.Sleep(d)
		}
		if path := os.Getenv("FAKE_LLAMA_CHAT_LOG"); path != "" {
			logMu.Lock()
			f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
			if err == nil {
				f.Write(append(body, '\n'))
				f.Close()
			}
			logMu.Unlock()
		}
		if code, err := strconv.Atoi(os.Getenv("FAKE_LLAMA_CHAT_STATUS")); err == nil {
			w.WriteHeader(code)
			return
		}
		fmt.Fprint(w, `{"choices":[{"message":{"content":"Hi"}}]}`)
	})
	_ = http.ListenAndServe("127.0.0.1:"+port, nil)
}

// crashHoldingConn exits the fake server mid-request while a grandchild
// keeps the connection open, so the client notices only at its timeout,
// well after the supervisor has seen the child exit.
func crashHoldingConn(w http.ResponseWriter) {
	conn, _, err := w.(http.Hijacker).Hijack()
	if err == nil {
		if f, err := conn.(*net.TCPConn).File(); err == nil {
			hold := exec.Command("sleep", "5")
			hold.ExtraFiles = []*os.File{f}
			_ = hold.Start()
		}
	}
	os.Exit(1)
}

// chatRequest is a chat completion as the fake server received it.
type chatRequest struct {
	Messages []struct {
		Role, Content string
	}
	MaxTokens          *int           `json:"max_tokens"`
	Temperature        *float64       `json:"temperature"`
	ChatTemplateKwargs map[string]any `json:"chat_template_kwargs"`
}

// chatLog makes the fake server record its chat completions and returns a
// func that reads those answered so far.
func chatLog(t *testing.T) func() []chatRequest {
	t.Helper()
	path := filepath.Join(t.TempDir(), "chat.log")
	t.Setenv("FAKE_LLAMA_CHAT_LOG", path)
	return func() []chatRequest {
		t.Helper()
		b, err := os.ReadFile(path)
		if os.IsNotExist(err) {
			return nil
		} else if err != nil {
			t.Fatal(err)
		}
		var out []chatRequest
		for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
			var r chatRequest
			if err := json.Unmarshal([]byte(line), &r); err != nil {
				t.Fatalf("bad request %q: %v", line, err)
			}
			out = append(out, r)
		}
		return out
	}
}

// isThrowaway reports whether r is a minimal one-token request that does
// not think, as warm-ups and wakes are.
func isThrowaway(r chatRequest) bool {
	return len(r.Messages) > 0 && r.MaxTokens != nil && *r.MaxTokens == 1 &&
		r.Temperature != nil && *r.Temperature == 0 &&
		r.ChatTemplateKwargs["enable_thinking"] == false
}

func newSup(t *testing.T, p llmserver.Policy, onAC bool) *llmserver.Supervisor {
	t.Helper()
	return newSupWith(t, func(c *llmserver.Config) { c.Policy, c.OnAC = p, func() bool { return onAC } })
}

// newSupWith runs the fake server with the config adjusted by edit.
func newSupWith(t *testing.T, edit func(*llmserver.Config)) *llmserver.Supervisor {
	t.Helper()
	t.Setenv("FAKE_LLAMA_SERVER", "1")
	cfg := llmserver.Config{
		Binary:       os.Args[0],
		ModelPath:    "/models/fake.gguf",
		Policy:       llmserver.DefaultPolicy,
		OnAC:         func() bool { return true },
		CheckEvery:   20 * time.Millisecond,
		RestartDelay: 10 * time.Millisecond,
	}
	if edit != nil {
		edit(&cfg)
	}
	s := llmserver.New(cfg)
	t.Cleanup(s.Stop)
	return s
}

func healthy(url string) bool {
	resp, err := http.Get(url + "/health")
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == 200
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestEnsureStartsChildAndServesOnLocalhost(t *testing.T) {
	s := newSup(t, llmserver.DefaultPolicy, true)
	url, err := s.Ensure(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(url, "http://127.0.0.1:") || !healthy(url) {
		t.Fatalf("url %q not serving", url)
	}
	url2, err := s.Ensure(context.Background())
	if err != nil || url2 != url {
		t.Fatalf("second Ensure = %q, %v; want same child %q", url2, err, url)
	}
}

func TestUnloadKillsChildAndNextEnsureReloads(t *testing.T) {
	s := newSup(t, llmserver.DefaultPolicy, true)
	url, err := s.Ensure(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	s.Unload()
	waitFor(t, "child to die", func() bool { return !healthy(url) })
	if s.Running() {
		t.Fatal("Running after Unload")
	}
	if url, err = s.Ensure(context.Background()); err != nil || !healthy(url) {
		t.Fatalf("reload: %q, %v", url, err)
	}
}

func TestRestartsChildAfterCrash(t *testing.T) {
	s := newSup(t, llmserver.DefaultPolicy, true)
	if _, err := s.Ensure(context.Background()); err != nil {
		t.Fatal(err)
	}
	pid := s.PID()
	proc, err := os.FindProcess(pid)
	if err != nil {
		t.Fatal(err)
	}
	if err := proc.Kill(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "restarted child", func() bool { p := s.PID(); return p != 0 && p != pid })
	url, err := s.Ensure(context.Background())
	if err != nil || !healthy(url) {
		t.Fatalf("after restart: %q, %v", url, err)
	}
}

func TestIdlePolicyUnloadsOnBatteryOnly(t *testing.T) {
	p := llmserver.Policy{ACIdle: 0, BatteryIdle: 100 * time.Millisecond}
	ac := newSup(t, p, true)
	bat := newSup(t, p, false)
	for _, s := range []*llmserver.Supervisor{ac, bat} {
		if _, err := s.Ensure(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	waitFor(t, "battery unload", func() bool { return !bat.Running() })
	if !ac.Running() {
		t.Fatal("unloaded on AC with ACIdle=0")
	}
}

func TestStartFailsWhenBinaryMissing(t *testing.T) {
	s := llmserver.New(llmserver.Config{Binary: "/nonexistent/llama-server", ModelPath: "x"})
	defer s.Stop()
	if _, err := s.Ensure(context.Background()); err == nil {
		t.Fatal("want error")
	}
}

// slowSup's child takes far longer than the test to become healthy.
func slowSup(t *testing.T) *llmserver.Supervisor {
	t.Helper()
	t.Setenv("FAKE_LLAMA_DELAY", "30s")
	return newSup(t, llmserver.DefaultPolicy, true)
}

func TestEnsureReturnsWhenContextEndsDuringLoad(t *testing.T) {
	s := slowSup(t)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	t0 := time.Now()
	if _, err := s.Ensure(ctx); err == nil {
		t.Fatal("want error")
	}
	if d := time.Since(t0); d > time.Second {
		t.Fatalf("Ensure took %v after its context ended", d)
	}
}

func TestStopDoesNotWaitForLoad(t *testing.T) {
	s := slowSup(t)
	go func() { _, _ = s.Ensure(context.Background()) }()
	time.Sleep(100 * time.Millisecond) // load in progress
	done := make(chan struct{})
	go func() { s.Stop(); close(done) }()
	select {
	case <-done:
	case <-time.After(500 * time.Millisecond):
		t.Fatal("Stop blocked behind a model load")
	}
}

func TestEnsureWarmsUpAFreshChildBeforeReturning(t *testing.T) {
	chats := chatLog(t)
	t.Setenv("FAKE_LLAMA_CHAT_DELAY", "200ms") // shader compile on first use
	s := newSup(t, llmserver.DefaultPolicy, true)
	if _, err := s.Ensure(context.Background()); err != nil {
		t.Fatal(err)
	}
	reqs := chats()
	if len(reqs) != 1 || !isThrowaway(reqs[0]) {
		t.Fatalf("answered requests at ready = %+v; want one finished one-token warm-up", reqs)
	}
	if _, err := s.Ensure(context.Background()); err != nil {
		t.Fatal(err)
	}
	if n := len(chats()); n != 1 {
		t.Fatalf("%d requests after a second Ensure; only a fresh child is warmed up", n)
	}
}

func TestFailedWarmUpStillServes(t *testing.T) {
	t.Setenv("FAKE_LLAMA_CHAT_STATUS", "500")
	s := newSup(t, llmserver.DefaultPolicy, true)
	url, err := s.Ensure(context.Background())
	if err != nil || !healthy(url) {
		t.Fatalf("Ensure = %q, %v; a failed warm-up must not fail the load", url, err)
	}
}

func TestWarmUpIsBoundedByItsTimeout(t *testing.T) {
	t.Setenv("FAKE_LLAMA_CHAT_DELAY", "30s") // a hung warm-up
	s := newSupWith(t, func(c *llmserver.Config) { c.WarmupTimeout = 200 * time.Millisecond })
	t0 := time.Now()
	url, err := s.Ensure(context.Background())
	if err != nil || !healthy(url) {
		t.Fatalf("Ensure = %q, %v", url, err)
	}
	if d := time.Since(t0); d > 2*time.Second {
		t.Fatalf("Ensure took %v behind a hung warm-up", d)
	}
}

func TestChildDyingDuringWarmUpIsNotReportedReady(t *testing.T) {
	t.Setenv("FAKE_LLAMA_CHAT_CRASH_ONCE", filepath.Join(t.TempDir(), "crashed"))
	s := newSupWith(t, func(c *llmserver.Config) { c.WarmupTimeout = 300 * time.Millisecond })
	if url, err := s.Ensure(context.Background()); err == nil {
		t.Fatalf("Ensure = %q for a child that died during its warm-up", url)
	}
	url, err := s.Ensure(context.Background()) // the next use loads afresh
	if err != nil || !healthy(url) {
		t.Fatalf("reload: %q, %v", url, err)
	}
}

func TestWakeNeverStartsAChild(t *testing.T) {
	chats := chatLog(t)
	s := newSup(t, llmserver.DefaultPolicy, true)
	s.Wake()
	time.Sleep(200 * time.Millisecond) // long enough for a load to start
	if s.Running() || s.PID() != 0 || len(chats()) != 0 {
		t.Fatal("Wake started a child")
	}
}

func TestWakePokesARunningChildOnceAtATimeWithoutBlocking(t *testing.T) {
	chats := chatLog(t)
	t.Setenv("FAKE_LLAMA_CHAT_DELAY", "300ms") // a GPU waking from idle
	s := newSup(t, llmserver.DefaultPolicy, true)
	if _, err := s.Ensure(context.Background()); err != nil {
		t.Fatal(err)
	}
	warmups := len(chats())

	t0 := time.Now()
	for range 5 { // presses while the first wake is still in flight
		s.Wake()
	}
	if d := time.Since(t0); d > 50*time.Millisecond {
		t.Fatalf("Wake blocked for %v", d)
	}
	waitFor(t, "the wake request", func() bool { return len(chats()) > warmups })
	time.Sleep(400 * time.Millisecond) // any piled-up wakes would land by now
	reqs := chats()[warmups:]
	if len(reqs) != 1 || !isThrowaway(reqs[0]) {
		t.Fatalf("wake requests = %+v; want one one-token request", reqs)
	}

	s.Wake() // the first has finished: the next press wakes again
	waitFor(t, "a second wake", func() bool { return len(chats()) == warmups+2 })
}

func TestExtendForLoadWaitsForALoadInProgressUpToMax(t *testing.T) {
	s := slowSup(t)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	orig, _ := ctx.Deadline()

	same, done := s.ExtendForLoad(ctx, time.Second)
	done()
	if d, _ := same.Deadline(); !d.Equal(orig) {
		t.Fatalf("no load: deadline moved by %v", d.Sub(orig))
	}

	go s.Ensure(context.Background()) // a load that takes 30 s
	for {
		if _, loading := s.LoadETA(); loading {
			break
		}
		time.Sleep(time.Millisecond)
	}
	ext, done := s.ExtendForLoad(ctx, time.Second)
	defer done()
	d, _ := ext.Deadline()
	if got := d.Sub(orig); got != time.Second {
		t.Fatalf("deadline moved by %v, want the 1 s cap", got)
	}
	cancel() // the caller's cancel no longer ends the extended wait early
	if ext.Err() != nil {
		t.Fatalf("extended ctx ended with its parent: %v", ext.Err())
	}
}
