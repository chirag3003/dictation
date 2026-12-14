package llmserver

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func makeZipBytes(t *testing.T, files map[string]string) ([]byte, string) {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create %s: %v", name, err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatalf("zip write %s: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	sum := sha256.Sum256(buf.Bytes())
	return buf.Bytes(), hex.EncodeToString(sum[:])
}

func TestDownloadRuntimeCUDADualArchiveAndPickBackend(t *testing.T) {
	binZip, binSum := makeZipBytes(t, map[string]string{
		"llama-server.exe": "fake-exe",
		"ggml-cuda.dll":    "fake-cuda",
	})
	cudartZip, cudartSum := makeZipBytes(t, map[string]string{
		"cudart64_12.dll": "fake-cudart",
	})

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/llama-cuda.zip":
			_, _ = w.Write(binZip)
		case "/cudart.zip":
			_, _ = w.Write(cudartZip)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	catalog := map[string]RuntimeSpec{
		"cuda": {
			Backend: "cuda",
			Tag:     "test",
			Archives: []ArchiveSpec{
				{URL: srv.URL + "/llama-cuda.zip", SHA256: binSum},
				{URL: srv.URL + "/cudart.zip", SHA256: cudartSum},
			},
		},
	}

	spec, err := SelectRuntimeSpec(catalog, GPU{NVIDIA: true})
	if err != nil || spec.Backend != "cuda" {
		t.Fatalf("SelectRuntimeSpec = (%+v, %v)", spec, err)
	}

	dir := t.TempDir()
	var calls int
	gotPath, err := DownloadRuntime(context.Background(), dir, spec, srv.Client(), func(done, total int64) {
		calls++
	})
	if err != nil {
		t.Fatalf("DownloadRuntime: %v", err)
	}
	if calls == 0 {
		t.Fatal("expected progress callback to be invoked")
	}
	wantPath := filepath.Join(dir, "llama-server-cuda", "llama-server.exe")
	if gotPath != wantPath {
		t.Fatalf("gotPath = %q, want %q", gotPath, wantPath)
	}
	if _, err := os.Stat(filepath.Join(dir, "llama-server-cuda", "cudart64_12.dll")); err != nil {
		t.Fatalf("expected cudart64_12.dll extracted alongside llama-server.exe: %v", err)
	}

	if runtime.GOOS == "windows" {
		b, err := PickBackend(dir, GPU{NVIDIA: true})
		if err != nil || b.Name != "cuda" || b.Path != wantPath {
			t.Fatalf("PickBackend = (%+v, %v)", b, err)
		}
	}
}

func TestDownloadRuntimeRejectsBadChecksum(t *testing.T) {
	zipBytes, _ := makeZipBytes(t, map[string]string{"llama-server.exe": "ok"})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(zipBytes)
	}))
	defer srv.Close()

	spec := RuntimeSpec{
		Backend:  "cpu",
		Archives: []ArchiveSpec{{URL: srv.URL + "/cpu.zip", SHA256: strings.Repeat("0", 64)}},
	}
	_, err := DownloadRuntime(context.Background(), t.TempDir(), spec, srv.Client(), nil)
	if err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("expected checksum mismatch error, got %v", err)
	}
}

func TestDownloadRuntimeRejectsZipSlip(t *testing.T) {
	zipBytes, sum := makeZipBytes(t, map[string]string{
		"../../evil.exe": "pwned",
	})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(zipBytes)
	}))
	defer srv.Close()

	spec := RuntimeSpec{
		Backend:  "cpu",
		Archives: []ArchiveSpec{{URL: srv.URL + "/evil.zip", SHA256: sum}},
	}
	_, err := DownloadRuntime(context.Background(), t.TempDir(), spec, srv.Client(), nil)
	if err == nil || !strings.Contains(err.Error(), "escapes destination") {
		t.Fatalf("expected zip-slip error, got %v", err)
	}
}

