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
type Supervisor struct {
	cfg Config

	mu      sync.Mutex
	cmd     *exec.Cmd
	url     string
	lastUse time.Time
	closed  bool
	quit    chan struct{}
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
// and counts as a use for the idle timeout.
func (s *Supervisor) Ensure(ctx context.Context) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return "", errors.New("llmserver: supervisor stopped")
	}
	s.lastUse = time.Now()
	if s.cmd != nil {
		return s.url, nil
	}
	if err := s.startLocked(ctx); err != nil {
		return "", err
	}
	return s.url, nil
}

// Running reports whether a child process is currently up.
func (s *Supervisor) Running() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cmd != nil
}

// Unload kills the child, freeing its GPU memory. The next Ensure reloads.
func (s *Supervisor) Unload() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.killLocked()
}

// Stop kills the child and stops supervising.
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
	if s.cmd == nil {
		return
	}
	cmd := s.cmd
	s.cmd, s.url = nil, ""
	_ = cmd.Process.Kill()
}

func (s *Supervisor) startLocked(ctx context.Context) error {
	port, err := freePort()
	if err != nil {
		return err
	}
	args := append([]string{"-m", s.cfg.ModelPath, "--host", "127.0.0.1", "--port", strconv.Itoa(port)}, s.cfg.Args...)
	cmd := exec.Command(s.cfg.Binary, args...)
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
	// Never outlive the service.
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("llmserver: start %s: %w", s.cfg.Binary, err)
	}
	exited := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(exited)
		s.onExit(cmd)
	}()

	url := "http://127.0.0.1:" + strconv.Itoa(port)
	ctx, cancel := context.WithTimeout(ctx, s.cfg.StartTimeout)
	defer cancel()
	for {
		if healthy(ctx, url) {
			s.cmd, s.url = cmd, url
			return nil
		}
		select {
		case <-exited:
			return errors.New("llmserver: llama-server exited during startup")
		case <-ctx.Done():
			_ = cmd.Process.Kill()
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
	if err := s.startLocked(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, "llmserver: restart:", err)
	}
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
