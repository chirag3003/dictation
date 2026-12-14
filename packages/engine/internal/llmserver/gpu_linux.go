//go:build linux

package llmserver

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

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

