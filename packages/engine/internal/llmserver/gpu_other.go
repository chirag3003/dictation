//go:build !linux && !windows

package llmserver

func DetectGPU() GPU { return GPU{} }

