package llmserver_test

import (
	"testing"

	"github.com/chirag3003/dictation/internal/llmserver"
)

func TestDiscreteVulkanDevice(t *testing.T) {
	cases := []struct {
		name, out, want string
	}{
		{"NVIDIA over iGPU", `ggml_vulkan: Found 2 Vulkan devices:
Available devices:
  Vulkan0: AMD Radeon 780M Graphics (RADV PHOENIX) (7887 MiB, 6894 MiB free)
  Vulkan1: NVIDIA GeForce RTX 4060 Laptop GPU (8188 MiB, 7795 MiB free)
`, "Vulkan1"},
		{"AMD dGPU over iGPU", `Available devices:
  Vulkan0: AMD Radeon RX 7800 XT (RADV NAVI32) (16368 MiB, 16000 MiB free)
  Vulkan1: AMD Radeon Graphics (RADV RAPHAEL_MENDOCINO) (2048 MiB, 1900 MiB free)
`, "Vulkan0"},
		{"NVIDIA preferred over larger AMD dGPU", `Available devices:
  Vulkan0: AMD Radeon RX 7900 XTX (RADV NAVI31) (24560 MiB, 24000 MiB free)
  Vulkan1: NVIDIA GeForce RTX 3060 (12288 MiB, 12000 MiB free)
`, "Vulkan1"},
		{"only an iGPU", `Available devices:
  Vulkan0: Intel(R) Iris(R) Xe Graphics (RPL-P) (7887 MiB, 6894 MiB free)
`, ""},
		{"single device needs no flag", `Available devices:
  Vulkan0: NVIDIA GeForce RTX 4060 Laptop GPU (8188 MiB, 7795 MiB free)
`, ""},
		{"no devices", "", ""},
	}
	for _, c := range cases {
		if got := llmserver.DiscreteVulkanDevice(c.out); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}
