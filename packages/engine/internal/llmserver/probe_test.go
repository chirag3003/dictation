package llmserver

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

const fakeHelp = `-np,   --parallel N                     number of server slots (default: -1, -1 = auto)
-cram, --cache-ram N                    set the maximum cache size in MiB (default: 8192)
--spec-type none,ngram-simple
--spec-ngram-simple-size-n N            ngram size N
--spec-ngram-simple-size-m N            ngram size M`

func TestProberRunsEachBuildOnceAndCachesOnDisk(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "llama-server-vulkan")
	if err := os.WriteFile(bin, []byte("v1"), 0o755); err != nil {
		t.Fatal(err)
	}
	cache := filepath.Join(dir, "cache", "probe.json")
	runs := map[string]int{}
	run := func(_, flag string) string {
		runs[flag]++
		if flag == "--list-devices" {
			return "Vulkan1: NVIDIA (8188 MiB, 1 MiB free)"
		}
		return fakeHelp
	}
	b := Backend{Name: "vulkan", Path: bin}

	p := &Prober{File: cache, run: run}
	first := p.Probe(b)
	if first.Help != fakeHelp || first.Devices == "" {
		t.Fatalf("probe = %+v", first)
	}
	p.Probe(b)
	if runs["--help"] != 1 || runs["--list-devices"] != 1 {
		t.Fatalf("ran %v, want each flag once", runs)
	}

	// A restart reads the file instead of running the binary.
	if got := (&Prober{File: cache, run: run}).Probe(b); got != first {
		t.Fatalf("from disk = %+v, want %+v", got, first)
	}
	if runs["--help"] != 1 {
		t.Fatalf("ran %v after restart, want the disk cache", runs)
	}

	// A rebuilt binary is probed again.
	later := time.Now().Add(time.Hour)
	if err := os.WriteFile(bin, []byte("v2, longer"), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.Chtimes(bin, later, later)
	(&Prober{File: cache, run: run}).Probe(b)
	if runs["--help"] != 2 {
		t.Fatalf("ran %v after rebuild, want a fresh probe", runs)
	}
}

func TestProberSkipsDeviceListingForCPUBuilds(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "llama-server-cpu")
	_ = os.WriteFile(bin, nil, 0o755)
	var flags []string
	p := &Prober{run: func(_, flag string) string { flags = append(flags, flag); return fakeHelp }}
	p.Probe(Backend{Name: "cpu", Path: bin})
	if !slices.Equal(flags, []string{"--help"}) {
		t.Fatalf("ran %q, want only --help", flags)
	}
}

func TestHelpOffers(t *testing.T) {
	for flag, want := range map[string]bool{
		"-np": true, "--parallel": true, "--cache-ram": true, "-cram": true,
		"-n": false, "--cache": false, "--poll": false,
	} {
		if got := HelpOffers(fakeHelp, flag); got != want {
			t.Errorf("HelpOffers(%q) = %v, want %v", flag, got, want)
		}
	}
}

func TestResidentArgsOnlyUseOfferedFlags(t *testing.T) {
	if got, want := ResidentArgs(fakeHelp), []string{"-np", "1", "--cache-ram", "0"}; !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
	old := "-np,   --parallel N    number of server slots"
	if got, want := ResidentArgs(old), []string{"-np", "1"}; !slices.Equal(got, want) {
		t.Fatalf("older build: got %q, want %q", got, want)
	}
}
