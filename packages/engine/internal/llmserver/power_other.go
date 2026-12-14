//go:build !linux && !windows

package llmserver

func SystemOnACPower() bool { return true }

