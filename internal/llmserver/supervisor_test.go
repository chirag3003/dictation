package llmserver_test

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/chirag3003/dictation/internal/llmserver"
)

// The test binary doubles as a fake llama-server: with FAKE_LLAMA_SERVER=1
// it serves /health on the --port it is given and nothing else.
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
	_ = http.ListenAndServe("127.0.0.1:"+port, nil)
}

func newSup(t *testing.T, p llmserver.Policy, onAC bool) *llmserver.Supervisor {
	t.Helper()
	t.Setenv("FAKE_LLAMA_SERVER", "1")
	s := llmserver.New(llmserver.Config{
		Binary:       os.Args[0],
		ModelPath:    "/models/fake.gguf",
		Policy:       p,
		OnAC:         func() bool { return onAC },
		CheckEvery:   20 * time.Millisecond,
		RestartDelay: 10 * time.Millisecond,
	})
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
	if err := syscall.Kill(pid, syscall.SIGKILL); err != nil {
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
