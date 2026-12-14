//go:build !linux && !windows

package llmserver

import "os/exec"

func prepareChildProc(*exec.Cmd)      {}
func attachChildProc(*exec.Cmd) func() { return func() {} }

