// Package models downloads, verifies and stores speech models.
//
// Downloads happen only when the user explicitly asks for one (ADR 0001).
package models

import (
	"archive/tar"
	"compress/bzip2"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// Model describes one downloadable model: either an archive (a .tar.bz2
// holding one top-level directory) or, when File is set, a single file.
type Model struct {
	ID     string // stable identifier used in config and on the CLI
	Name   string // human-readable name
	Kind   string // how to load it: one of the stt.Kind* values, or KindVAD
	URL    string // download URL
	SHA256 string // hex SHA-256 of the download
	Size   int64  // download size in bytes, for display only
	Dir    string // top-level directory inside the archive; the install directory
	File   string // for single-file models, the file name under Dir

	// Cleanup models only (Kind == KindCleanupLLM).
	VRAM  int64 // estimated GPU memory in bytes when loaded by llama-server
	OptIn bool  // over the 3 GB default budget (ADR 0002); never a default
}

// Progress is called as bytes arrive. total is -1 when unknown.
type Progress func(done, total int64)

// Store keeps models under Root (e.g. ~/.local/share/dictation/models).
type Store struct {
	Root   string
	Client *http.Client // nil means http.DefaultClient
}

// Path is the directory an installed model lives in.
func (s Store) Path(m Model) string { return filepath.Join(s.Root, m.Dir) }

// FilePath is where a single-file model's file lives.
func (s Store) FilePath(m Model) string { return filepath.Join(s.Path(m), m.File) }

// Installed reports whether the model's directory (or file) exists.
func (s Store) Installed(m Model) bool {
	if m.File != "" {
		fi, err := os.Stat(s.FilePath(m))
		return err == nil && fi.Mode().IsRegular()
	}
	fi, err := os.Stat(s.Path(m))
	return err == nil && fi.IsDir()
}

// Remove deletes an installed model.
func (s Store) Remove(m Model) error { return os.RemoveAll(s.Path(m)) }

// Pull downloads the model archive, verifies its checksum and extracts it.
// Nothing is left under Root if any step fails.
func (s Store) Pull(ctx context.Context, m Model, progress Progress) (err error) {
	if err := os.MkdirAll(s.Root, 0o755); err != nil {
		return err
	}
	archive, err := os.CreateTemp(s.Root, ".download-"+m.ID+"-*")
	if err != nil {
		return err
	}
	defer func() {
		archive.Close()
		os.Remove(archive.Name())
	}()

	if err := s.download(ctx, m, archive, progress); err != nil {
		return err
	}
	if _, err := archive.Seek(0, io.SeekStart); err != nil {
		return err
	}

	staging, err := os.MkdirTemp(s.Root, ".extract-"+m.ID+"-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(staging)

	if m.File != "" {
		if err := archive.Close(); err != nil {
			return err
		}
		if err := os.Mkdir(filepath.Join(staging, m.Dir), 0o755); err != nil {
			return err
		}
		if err := os.Rename(archive.Name(), filepath.Join(staging, m.Dir, m.File)); err != nil {
			return err
		}
	} else if err := extractTarBz2(archive, staging); err != nil {
		return fmt.Errorf("extracting %s: %w", m.ID, err)
	}
	src := filepath.Join(staging, m.Dir)
	if fi, err := os.Stat(src); err != nil || !fi.IsDir() {
		return fmt.Errorf("archive for %s has no %q directory", m.ID, m.Dir)
	}
	if err := os.RemoveAll(s.Path(m)); err != nil {
		return err
	}
	return os.Rename(src, s.Path(m))
}

func (s Store) download(ctx context.Context, m Model, dst io.Writer, progress Progress) error {
	client := s.Client
	if client == nil {
		client = http.DefaultClient
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, m.URL, nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("downloading %s: %s", m.ID, resp.Status)
	}

	h := sha256.New()
	pw := &progressWriter{total: resp.ContentLength, fn: progress}
	if _, err := io.Copy(io.MultiWriter(dst, h, pw), resp.Body); err != nil {
		return fmt.Errorf("downloading %s: %w", m.ID, err)
	}
	got := hex.EncodeToString(h.Sum(nil))
	if !strings.EqualFold(got, m.SHA256) {
		return fmt.Errorf("checksum mismatch for %s: got %s, want %s", m.ID, got, m.SHA256)
	}
	return nil
}

type progressWriter struct {
	done, total int64
	fn          Progress
}

func (p *progressWriter) Write(b []byte) (int, error) {
	p.done += int64(len(b))
	if p.fn != nil {
		p.fn(p.done, p.total)
	}
	return len(b), nil
}

func extractTarBz2(r io.Reader, dst string) error {
	tr := tar.NewReader(bzip2.NewReader(r))
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		target := filepath.Join(dst, hdr.Name)
		if !strings.HasPrefix(target, filepath.Clean(dst)+string(os.PathSeparator)) {
			return fmt.Errorf("unsafe path in archive: %q", hdr.Name)
		}
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			f, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
			if err != nil {
				return err
			}
			if _, err := io.Copy(f, tr); err != nil {
				f.Close()
				return err
			}
			if err := f.Close(); err != nil {
				return err
			}
		}
	}
}
