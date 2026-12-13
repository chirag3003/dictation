//go:build windows

package llmserver

import (
	"os/exec"
	"testing"
	"time"
)

func TestWindowsJobObjectTerminatesChildOnClose(t *testing.T) {
	cmd := exec.Command("cmd.exe", "/C", "ping -n 30 127.0.0.1 >nul")
	prepareChildProc(cmd)
	if err := cmd.Start(); err != nil {
		t.Fatalf("start child: %v", err)
	}
	detach := attachChildProc(cmd)

	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	// Closing the Job Object handle must immediately terminate the child.
	detach()

	select {
	case <-done:
		// Child terminated as expected.
	case <-time.After(3 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatal("child process did not terminate when Job Object handle closed")
	}
}
