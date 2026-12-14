//go:build windows

package llmserver

import "golang.org/x/sys/windows"

// DetectGPU checks for NVIDIA CUDA driver (nvcuda.dll) and Vulkan ICD loader
// (vulkan-1.dll) on Windows.
func DetectGPU() GPU {
	var g GPU
	if err := windows.NewLazySystemDLL("nvcuda.dll").Load(); err == nil {
		g.NVIDIA = true
	}
	if err := windows.NewLazySystemDLL("vulkan-1.dll").Load(); err == nil {
		g.Vulkan = true
	}
	return g
}

