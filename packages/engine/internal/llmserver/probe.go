package llmserver

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Probe is what a llama-server build says about itself: its --help text,
// to feature-detect flags, and its --list-devices output.
type Probe struct {
	Help    string
	Devices string
}

// Prober runs a build's --help and --list-devices once per build and
// caches the answers in memory and in File, keyed by the binary's path,
// size and modification time and by the GPU driver. Listing devices starts
// the GPU driver, which takes about a second when a laptop's discrete GPU
// is asleep, and wakes it; the daemon would otherwise pay that at login
// and on every config reload.
type Prober struct {
	// File caches answers across restarts; empty keeps them in memory only.
	File string
	// run runs the binary with one flag; nil means exec it for real.
	run func(bin, flag string) string

	mu    sync.Mutex
	cache map[string]Probe // by key
}

type probeFile struct {
	Key   string
	Probe Probe
}

// Probe returns b's answers, running the binary only when nothing cached
// matches it.
func (p *Prober) Probe(b Backend) Probe {
	key := probeKey(b.Path)
	p.mu.Lock()
	defer p.mu.Unlock()
	if pr, ok := p.cache[key]; ok && key != "" {
		return pr
	}
	if pr, ok := p.load(key); ok {
		p.remember(key, pr)
		return pr
	}
	run := p.run
	if run == nil {
		run = runFlag
	}
	pr := Probe{Help: run(b.Path, "--help")}
	if b.Name == "vulkan" {
		pr.Devices = run(b.Path, "--list-devices")
	}
	if key != "" && pr.Help != "" {
		p.remember(key, pr)
		p.save(key, pr)
	}
	return pr
}

func (p *Prober) remember(key string, pr Probe) {
	if p.cache == nil {
		p.cache = map[string]Probe{}
	}
	p.cache[key] = pr
}

func (p *Prober) load(key string) (Probe, bool) {
	if p.File == "" || key == "" {
		return Probe{}, false
	}
	b, err := os.ReadFile(p.File)
	if err != nil {
		return Probe{}, false
	}
	var fs []probeFile
	if json.Unmarshal(b, &fs) != nil {
		return Probe{}, false
	}
	for _, f := range fs {
		if f.Key == key {
			return f.Probe, true
		}
	}
	return Probe{}, false
}

// save writes the answers for key, keeping those of other builds.
func (p *Prober) save(key string, pr Probe) {
	if p.File == "" {
		return
	}
	var fs []probeFile
	if b, err := os.ReadFile(p.File); err == nil {
		_ = json.Unmarshal(b, &fs)
	}
	out := []probeFile{{Key: key, Probe: pr}}
	for _, f := range fs {
		if f.Key != key && !strings.HasPrefix(f.Key, keyPath(key)) {
			out = append(out, f)
		}
	}
	b, err := json.Marshal(out)
	if err != nil {
		return
	}
	if os.MkdirAll(filepath.Dir(p.File), 0o755) != nil {
		return
	}
	tmp := p.File + ".tmp"
	if os.WriteFile(tmp, b, 0o644) == nil {
		_ = os.Rename(tmp, p.File)
	}
}

// probeKey identifies a build and the driver it would find: the binary's
// path, size and modification time and the NVIDIA driver version. Empty
// when the binary cannot be read, which disables caching.
func probeKey(path string) string {
	fi, err := os.Stat(path)
	if err != nil {
		return ""
	}
	driver := ""
	if b, err := os.ReadFile("/proc/driver/nvidia/version"); err == nil {
		driver, _, _ = strings.Cut(string(b), "\n")
	}
	return path + "\x00" + strconv.FormatInt(fi.Size(), 10) + "\x00" + fi.ModTime().UTC().Format(time.RFC3339Nano) + "\x00" + driver
}

func keyPath(key string) string {
	p, _, _ := strings.Cut(key, "\x00")
	return p + "\x00"
}

func runFlag(bin, flag string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, _ := exec.CommandContext(ctx, bin, flag).CombinedOutput()
	return strings.TrimSpace(string(out))
}

// HelpOffers reports whether help, the output of llama-server --help,
// lists flag. Passing a flag a build does not know stops it from
// starting at all, so every optional flag is checked first.
func HelpOffers(help, flag string) bool {
	return regexp.MustCompile(`(?m)^\s*(?:-\S+,\s+)*` + regexp.QuoteMeta(flag) + `(?:[\s,]|$)`).MatchString(help)
}

// residentArgs keep the child's host memory flat. One slot serves the
// daemon, which runs one Cleanup at a time; the default of four slots
// keeps state for each. The prompt cache in RAM (8 GiB by default) saves
// every idle slot's state: measured with Qwen3.5 2B over 63 Cleanups
// across 5 Styles, the child's anonymous memory grew from 150 MB to
// 850 MB with the defaults and stayed at 260 MB with these, at the same
// latency, since the keep-awake re-warms the Style's prefix in the one
// slot while the speaker talks.
var residentArgs = [][]string{{"-np", "1"}, {"--cache-ram", "0"}}

// ResidentArgs returns the flags from residentArgs that help offers.
func ResidentArgs(help string) []string {
	var out []string
	for _, a := range residentArgs {
		if HelpOffers(help, a[0]) {
			out = append(out, a...)
		}
	}
	return out
}
