//go:build linux

package llmserver

import (
	"os/exec"
	"syscall"
)

func prepareChildProc(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
}

func attachChildProc(*exec.Cmd) func() { return func() {} }

