package llmserver

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

// Backend is one packaged llama-server build (ADR 0005).
type Backend struct {
	Name string // "cuda", "vulkan" or "cpu"
	Path string
}

// GPU is what the machine offers the Cleanup LLM. Integrated GPUs that
// share system RAM do not count (ADR 0002).
type GPU struct {
	NVIDIA bool // NVIDIA driver loaded: use the CUDA build
	Vulkan bool // another discrete GPU: use the Vulkan build
}

// PickBackend chooses the best llama-server build in dir for gpu, falling
// back down CUDA, Vulkan, CPU when a build is missing.
func PickBackend(dir string, gpu GPU) (Backend, error) {
	var order []string
	if gpu.NVIDIA {
		order = append(order, "cuda")
	}
	if gpu.Vulkan || gpu.NVIDIA {
		order = append(order, "vulkan")
	}
	order = append(order, "cpu")
	for _, name := range order {
		if p, ok := findBackendBinary(dir, name); ok {
			return Backend{Name: name, Path: p}, nil
		}
	}
	return Backend{}, fmt.Errorf("llmserver: no llama-server build in %s", dir)
}

func findBackendBinary(dir, name string) (string, bool) {
	if runtime.GOOS == "windows" {
		candidates := []string{
			filepath.Join(dir, "llama-server-"+name, "llama-server.exe"),
			filepath.Join(dir, "llama-server-"+name+".exe"),
			filepath.Join(dir, "llama-server-"+name),
		}
		for _, p := range candidates {
			if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() {
				return p, true
			}
		}
		return "", false
	}
	p := filepath.Join(dir, "llama-server-"+name)
	if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() && fi.Mode()&0o111 != 0 {
		return p, true
	}
	return "", false
}
