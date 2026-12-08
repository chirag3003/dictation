// Package llmserver supervises the localhost llama-server child process that
// serves the Cleanup LLM (ADR 0005).
//
// The child is started on first use, restarted if it crashes, and killed to
// unload the model, which is the only way to free the GPU's CUDA context.
// Residency follows ADR 0002: stay loaded on AC power, unload after an idle
// period on battery; both timeouts are configurable.
package llmserver

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"sync"
	"syscall"
	"time"
)

// Policy says how long the child may sit idle before it is killed to unload
// the model. Zero means stay resident.
type Policy struct {
	ACIdle      time.Duration
	BatteryIdle time.Duration
}

// DefaultPolicy is ADR 0002's default: resident on AC, unload after 10 idle
// minutes on battery.
var DefaultPolicy = Policy{ACIdle: 0, BatteryIdle: 10 * time.Minute}

// Config describes the child to run.
type Config struct {
	Binary    string   // llama-server executable (see PickBackend)
	ModelPath string   // GGUF file to load
	Args      []string // extra llama-server flags, e.g. -ngl 99 -c 2048
	Policy    Policy
	OnAC      func() bool // nil means OnACPower("/sys/class/power_supply")

	StartTimeout time.Duration // health wait per start; default 60s
	CheckEvery   time.Duration // idle check period; default 30s
	RestartDelay time.Duration // pause before restarting a crashed child; default 1s
}

// Supervisor owns at most one llama-server child.
//
// The mutex is never held across a model load: a load runs in its own
// goroutine as an attempt, Ensure waits for it (or its ctx), and Unload and
// Stop abort it without waiting.
type Supervisor struct {
	cfg Config

	mu       sync.Mutex
	cmd      *exec.Cmd
	url      string
	lastUse  time.Time
	closed   bool
	quit     chan struct{}
	starting *attempt // load in progress, or nil
}

// attempt is one load of the child.
type attempt struct {
	done  chan struct{} // closed when the load ends
	abort chan struct{} // closed by Unload to give up the load
	err   error         // set before done is closed
}

// New returns a Supervisor. Nothing is started until Ensure is called.
func New(cfg Config) *Supervisor {
	if cfg.OnAC == nil {
		cfg.OnAC = func() bool { return OnACPower("/sys/class/power_supply") }
	}
	if cfg.StartTimeout == 0 {
		cfg.StartTimeout = 60 * time.Second
	}
	if cfg.CheckEvery == 0 {
		cfg.CheckEvery = 30 * time.Second
	}
	if cfg.RestartDelay == 0 {
		cfg.RestartDelay = time.Second
	}
	s := &Supervisor{cfg: cfg, quit: make(chan struct{})}
	go s.idleLoop()
	return s
}

// Ensure returns the base URL of a healthy child, starting one if needed,
// and counts as a use for the idle timeout. It returns when ctx ends even
// if a load is still in progress; the load carries on for later callers.
func (s *Supervisor) Ensure(ctx context.Context) (string, error) {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return "", errors.New("llmserver: supervisor stopped")
	}
	s.lastUse = time.Now()
	if s.cmd != nil {
		url := s.url
		s.mu.Unlock()
		return url, nil
	}
	a := s.startLocked()
	s.mu.Unlock()

	select {
	case <-a.done:
	case <-ctx.Done():
		return "", ctx.Err()
	}
	if a.err != nil {
		return "", a.err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cmd == nil { // unloaded or crashed right after the load
		return "", errors.New("llmserver: llama-server went away")
	}
	return s.url, nil
}

// Running reports whether a child process is currently up.
func (s *Supervisor) Running() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cmd != nil
}

// Unload kills the child, or gives up a load, freeing its GPU memory. The
// next Ensure reloads.
func (s *Supervisor) Unload() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.killLocked()
}

// Stop kills the child and stops supervising. It does not wait for a load.
func (s *Supervisor) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	s.closed = true
	close(s.quit)
	s.killLocked()
}

func (s *Supervisor) killLocked() {
	if s.starting != nil {
		close(s.starting.abort)
		s.starting = nil
	}
	if s.cmd == nil {
		return
	}
	cmd := s.cmd
	s.cmd, s.url = nil, ""
	_ = cmd.Process.Kill()
}

// startLocked returns the load in progress, beginning one if there is none.
func (s *Supervisor) startLocked() *attempt {
	if s.starting != nil {
		return s.starting
	}
	a := &attempt{done: make(chan struct{}), abort: make(chan struct{})}
	s.starting = a
	go s.load(a)
	return a
}

// load starts the child and waits for it to be healthy, without s.mu.
func (s *Supervisor) load(a *attempt) {
	cmd, url, exited, err := s.spawn()
	if err == nil {
		err = s.waitHealthy(url, exited, a.abort)
		if err != nil {
			_ = cmd.Process.Kill()
		}
	}
	s.mu.Lock()
	if s.starting == a {
		s.starting = nil
	}
	if err == nil {
		select {
		case <-a.abort:
			err = errors.New("llmserver: load aborted")
		default:
			s.cmd, s.url = cmd, url
		}
		if err != nil {
			_ = cmd.Process.Kill()
		}
	}
	a.err = err
	close(a.done)
	s.mu.Unlock()
}

// spawn starts the child. It asks the kernel to SIGKILL the child when the
// service dies (Pdeathsig), so a crashed dictationd never leaks a model in
// GPU memory. Pdeathsig fires when the forking OS *thread* exits, not the
// process, and the Go runtime may retire idle threads at any time; so the
// fork happens on a goroutine locked to its thread that stays alive,
// waiting on the child, for the child's whole life. The thread is never
// unlocked, so the runtime discards it only once the child is gone.
func (s *Supervisor) spawn() (*exec.Cmd, string, chan struct{}, error) {
	port, err := freePort()
	if err != nil {
		return nil, "", nil, err
	}
	args := append([]string{"-m", s.cfg.ModelPath, "--host", "127.0.0.1", "--port", strconv.Itoa(port)}, s.cfg.Args...)
	cmd := exec.Command(s.cfg.Binary, args...)
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}

	started := make(chan error, 1)
	exited := make(chan struct{})
	go func() {
		runtime.LockOSThread() // never unlocked: see above
		if err := cmd.Start(); err != nil {
			started <- err
			return
		}
		started <- nil
		_ = cmd.Wait()
		close(exited)
		s.onExit(cmd)
	}()
	if err := <-started; err != nil {
		return nil, "", nil, fmt.Errorf("llmserver: start %s: %w", s.cfg.Binary, err)
	}
	return cmd, "http://127.0.0.1:" + strconv.Itoa(port), exited, nil
}

func (s *Supervisor) waitHealthy(url string, exited, abort <-chan struct{}) error {
	ctx, cancel := context.WithTimeout(context.Background(), s.cfg.StartTimeout)
	defer cancel()
	go func() {
		select {
		case <-abort:
			cancel()
		case <-s.quit:
			cancel()
		case <-ctx.Done():
		}
	}()
	for {
		if healthy(ctx, url) {
			return nil
		}
		select {
		case <-exited:
			return errors.New("llmserver: llama-server exited during startup")
		case <-ctx.Done():
			return fmt.Errorf("llmserver: llama-server not healthy: %w", ctx.Err())
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// onExit restarts a child that died on its own (not via Unload or Stop).
func (s *Supervisor) onExit(cmd *exec.Cmd) {
	s.mu.Lock()
	if s.cmd != cmd {
		s.mu.Unlock()
		return
	}
	s.cmd, s.url = nil, ""
	s.mu.Unlock()

	select {
	case <-s.quit:
		return
	case <-time.After(s.cfg.RestartDelay):
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.cmd != nil {
		return
	}
	a := s.startLocked()
	go func() {
		<-a.done
		if a.err != nil {
			fmt.Fprintln(os.Stderr, "llmserver: restart:", a.err)
		}
	}()
}

func (s *Supervisor) idleLoop() {
	t := time.NewTicker(s.cfg.CheckEvery)
	defer t.Stop()
	for {
		select {
		case <-s.quit:
			return
		case <-t.C:
		}
		s.mu.Lock()
		if s.cmd != nil {
			idle := s.cfg.Policy.BatteryIdle
			if s.cfg.OnAC() {
				idle = s.cfg.Policy.ACIdle
			}
			if idle > 0 && time.Since(s.lastUse) >= idle {
				s.killLocked()
			}
		}
		s.mu.Unlock()
	}
}

func healthy(ctx context.Context, url string) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url+"/health", nil)
	if err != nil {
		return false
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

func freePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}

// PID is the running child's process ID, or 0.
func (s *Supervisor) PID() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cmd == nil {
		return 0
	}
	return s.cmd.Process.Pid
}
