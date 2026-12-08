package llmserver_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/chirag3003/dictation/internal/llmserver"
)

func TestPickBackendPrefersCUDAThenVulkanThenCPU(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"llama-server-cuda", "llama-server-vulkan", "llama-server-cpu"} {
		os.WriteFile(filepath.Join(dir, n), []byte("#!/bin/sh\n"), 0o755)
	}
	cases := []struct {
		gpu  llmserver.GPU
		want string
	}{
		{llmserver.GPU{NVIDIA: true, Vulkan: true}, "llama-server-cuda"},
		{llmserver.GPU{Vulkan: true}, "llama-server-vulkan"},
		{llmserver.GPU{}, "llama-server-cpu"},
	}
	for _, c := range cases {
		b, err := llmserver.PickBackend(dir, c.gpu)
		if err != nil || filepath.Base(b.Path) != c.want {
			t.Errorf("%+v: got %+v, %v; want %s", c.gpu, b, err, c.want)
		}
	}
	os.Remove(filepath.Join(dir, "llama-server-cuda"))
	if b, _ := llmserver.PickBackend(dir, llmserver.GPU{NVIDIA: true, Vulkan: true}); b.Name != "vulkan" {
		t.Errorf("missing CUDA build should fall back to Vulkan, got %+v", b)
	}
	if _, err := llmserver.PickBackend(t.TempDir(), llmserver.GPU{}); err == nil {
		t.Error("no builds: want error")
	}
}
