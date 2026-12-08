package llmserver

import (
	"context"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var deviceLine = regexp.MustCompile(`^\s*(Vulkan\d+):\s*(.*?)\s*\((\d+) MiB,`)

// integrated marks device names of typical integrated GPUs, which share
// system RAM (ADR 0002).
var integrated = []string{
	"integrated", "(radv phoenix", "(radv rembrandt", "(radv raphael", "(radv renoir",
	"(radv cezanne", "(radv vangogh", "(radv strix", "(radv gfx1150", "(radv krackan",
	"radeon graphics", "radeon 780m", "radeon 760m", "radeon 680m", "radeon 890m",
	"intel(r) uhd", "intel(r) iris", "intel(r) hd", "intel(r) graphics", "llvmpipe",
}

// DiscreteVulkanDevice picks, from the output of llama-server
// --list-devices, the Vulkan device to pass to --device: an NVIDIA GPU, else
// the discrete GPU with the most memory. It returns "" when the default is
// fine or the choice is unclear: one device, or no discrete one.
func DiscreteVulkanDevice(listDevices string) string {
	type dev struct {
		id     string
		nvidia bool
		mib    int
	}
	var all, discrete []dev
	for _, line := range strings.Split(listDevices, "\n") {
		m := deviceLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		mib, _ := strconv.Atoi(m[3])
		d := dev{id: m[1], nvidia: strings.Contains(strings.ToLower(m[2]), "nvidia"), mib: mib}
		all = append(all, d)
		if !isIntegrated(m[2]) {
			discrete = append(discrete, d)
		}
	}
	if len(all) < 2 || len(discrete) == 0 {
		return ""
	}
	best := discrete[0]
	for _, d := range discrete[1:] {
		if (d.nvidia && !best.nvidia) || (d.nvidia == best.nvidia && d.mib > best.mib) {
			best = d
		}
	}
	return best.id
}

func isIntegrated(name string) bool {
	n := strings.ToLower(name)
	for _, s := range integrated {
		if strings.Contains(n, s) {
			return true
		}
	}
	return false
}

// DeviceArgs returns the flags that put a Vulkan build on the discrete GPU,
// or nil when llama-server's default is kept.
func DeviceArgs(b Backend) []string {
	if b.Name != "vulkan" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, _ := exec.CommandContext(ctx, b.Path, "--list-devices").CombinedOutput()
	if d := DiscreteVulkanDevice(string(out)); d != "" {
		return []string{"--device", d}
	}
	return nil
}
