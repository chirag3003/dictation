package llmserver

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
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
// back down CUDA, Vulkan, CPU when a build is missing. Builds are named
// llama-server-cuda, llama-server-vulkan and llama-server-cpu.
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
		p := filepath.Join(dir, "llama-server-"+name)
		if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() && fi.Mode()&0o111 != 0 {
			return Backend{Name: name, Path: p}, nil
		}
	}
	return Backend{}, fmt.Errorf("llmserver: no llama-server build in %s", dir)
}

// DetectGPU inspects the running system. NVIDIA is detected by its kernel
// driver; another discrete GPU by a DRM device reporting at least 4 GiB of
// dedicated VRAM (amdgpu's mem_info_vram_total), which excludes typical
// integrated GPUs.
func DetectGPU() GPU {
	var g GPU
	if _, err := os.Stat("/proc/driver/nvidia/version"); err == nil {
		g.NVIDIA = true
	}
	cards, _ := filepath.Glob("/sys/class/drm/card*/device/mem_info_vram_total")
	for _, c := range cards {
		n, err := strconv.ParseInt(strings.TrimSpace(readTrim(c)), 10, 64)
		if err == nil && n >= 4<<30 {
			g.Vulkan = true
		}
	}
	return g
}
