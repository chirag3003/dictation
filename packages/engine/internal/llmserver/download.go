package llmserver

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// ArchiveSpec describes one downloadable runtime archive and its expected
// SHA-256 checksum.
type ArchiveSpec struct {
	URL    string
	SHA256 string
}

// RuntimeSpec describes a pinned llama.cpp release for a specific backend.
type RuntimeSpec struct {
	Backend  string        // "cuda", "vulkan" or "cpu"
	Tag      string        // pinned llama.cpp release tag
	Archives []ArchiveSpec // one archive for vulkan/cpu; binary + cudart for cuda
}

// PinnedLlamaRelease is the tested llama.cpp Windows release tag downloaded
// on demand when setting up a Local Cleanup model on Windows.
const PinnedLlamaRelease = "b5147"

// WindowsRuntimeSpecs returns the pinned llama.cpp Windows x64 runtime specs.
// SHA-256 values can be updated whenever PinnedLlamaRelease is bumped.
func WindowsRuntimeSpecs() map[string]RuntimeSpec {
	base := "https://github.com/ggml-org/llama.cpp/releases/download/" + PinnedLlamaRelease + "/"
	return map[string]RuntimeSpec{
		"cuda": {
			Backend: "cuda",
			Tag:     PinnedLlamaRelease,
			Archives: []ArchiveSpec{
				{URL: base + "llama-" + PinnedLlamaRelease + "-bin-win-cuda-cu12.4-x64.zip"},
				{URL: base + "cudart-llama-bin-win-cuda-cu12.4-x64.zip"},
			},
		},
		"vulkan": {
			Backend: "vulkan",
			Tag:     PinnedLlamaRelease,
			Archives: []ArchiveSpec{
				{URL: base + "llama-" + PinnedLlamaRelease + "-bin-win-vulkan-x64.zip"},
			},
		},
		"cpu": {
			Backend: "cpu",
			Tag:     PinnedLlamaRelease,
			Archives: []ArchiveSpec{
				{URL: base + "llama-" + PinnedLlamaRelease + "-bin-win-cpu-x64.zip"},
			},
		},
	}
}

// SelectRuntimeSpec picks the best RuntimeSpec for gpu from catalog.
func SelectRuntimeSpec(catalog map[string]RuntimeSpec, gpu GPU) (RuntimeSpec, error) {
	var order []string
	if gpu.NVIDIA {
		order = append(order, "cuda")
	}
	if gpu.Vulkan || gpu.NVIDIA {
		order = append(order, "vulkan")
	}
	order = append(order, "cpu")
	for _, name := range order {
		if spec, ok := catalog[name]; ok && len(spec.Archives) > 0 {
			return spec, nil
		}
	}
	return RuntimeSpec{}, fmt.Errorf("llmserver: no runtime spec available for gpu %+v", gpu)
}

// Progress receives download progress as bytes transferred and total bytes (-1 if unknown).
type Progress func(done, total int64)

// DownloadRuntime downloads all archives in spec, verifies SHA-256 checksums
// (when specified), safely extracts each .zip into a staging directory, and
// atomically moves it to <dir>/llama-server-<backend>/.
func DownloadRuntime(ctx context.Context, dir string, spec RuntimeSpec, client *http.Client, progress Progress) (string, error) {
	if client == nil {
		client = http.DefaultClient
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("llmserver: mkdir %s: %w", dir, err)
	}
	staging, err := os.MkdirTemp(dir, ".stage-llama-*")
	if err != nil {
		return "", fmt.Errorf("llmserver: staging dir: %w", err)
	}
	defer os.RemoveAll(staging)

	for _, arc := range spec.Archives {
		zipPath, err := downloadArchive(ctx, dir, arc, client, progress)
		if err != nil {
			return "", err
		}
		err = extractZipSafe(zipPath, staging)
		_ = os.Remove(zipPath)
		if err != nil {
			return "", err
		}
	}

	binName := "llama-server.exe"
	if _, err := os.Stat(filepath.Join(staging, binName)); err != nil {
		return "", fmt.Errorf("llmserver: downloaded archive missing %s", binName)
	}

	dest := filepath.Join(dir, "llama-server-"+spec.Backend)
	_ = os.RemoveAll(dest)
	if err := os.Rename(staging, dest); err != nil {
		return "", fmt.Errorf("llmserver: install runtime: %w", err)
	}
	return filepath.Join(dest, binName), nil
}

func downloadArchive(ctx context.Context, dir string, arc ArchiveSpec, client *http.Client, progress Progress) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, arc.URL, nil)
	if err != nil {
		return "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("llmserver: download %s: %w", arc.URL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("llmserver: download %s: HTTP %d", arc.URL, resp.StatusCode)
	}

	tmp, err := os.CreateTemp(dir, ".download-llama-*.zip")
	if err != nil {
		return "", err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		_ = tmp.Close()
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	h := sha256.New()
	var written int64
	buf := make([]byte, 32*1024)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			chunk := buf[:n]
			if _, werr := tmp.Write(chunk); werr != nil {
				return "", werr
			}
			_, _ = h.Write(chunk)
			written += int64(n)
			if progress != nil {
				progress(written, resp.ContentLength)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return "", rerr
		}
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}

	if arc.SHA256 != "" {
		got := hex.EncodeToString(h.Sum(nil))
		if !strings.EqualFold(got, arc.SHA256) {
			return "", fmt.Errorf("llmserver: checksum mismatch for %s: got %s, want %s", arc.URL, got, arc.SHA256)
		}
	}
	cleanup = false
	return tmpPath, nil
}

// extractZipSafe extracts zipPath into dst, rejecting any entry whose path
// escapes dst (zip-slip protection).
func extractZipSafe(zipPath, dst string) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return fmt.Errorf("llmserver: open zip: %w", err)
	}
	defer zr.Close()

	cleanDst := filepath.Clean(dst)
	prefix := cleanDst + string(filepath.Separator)

	for _, f := range zr.File {
		target := filepath.Clean(filepath.Join(cleanDst, f.Name))
		if target != cleanDst && !strings.HasPrefix(target, prefix) {
			return fmt.Errorf("llmserver: zip entry %q escapes destination", f.Name)
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
		if err != nil {
			_ = rc.Close()
			return err
		}
		_, copyErr := io.Copy(out, rc)
		closeErr := out.Close()
		_ = rc.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}

