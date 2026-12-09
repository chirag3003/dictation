package style

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/BurntSushi/toml"
)

// Legacy are the global settings that moved into the Default Style:
// config.toml's formatting and cleanup_rewrites.
type Legacy struct {
	Formatting, Rewrites bool
}

type file struct {
	Styles []Style `toml:"style"`
}

// Load reads the Styles at path in list order. Without the file it seeds
// the built-ins, with Default taking the Legacy switches so behaviour
// stays the same, and writes them. A Default is always present.
func Load(path string, legacy Legacy) ([]Style, error) {
	var f file
	_, err := toml.DecodeFile(path, &f)
	if errors.Is(err, fs.ErrNotExist) {
		ss := Builtins()
		for i := range ss {
			if ss[i].ID == DefaultID {
				ss[i].Formatting, ss[i].MayRewrite = legacy.Formatting, legacy.Rewrites
			}
		}
		return ss, Save(path, ss)
	}
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", path, err)
	}
	ss := f.Styles
	for _, s := range ss {
		if s.ID == DefaultID {
			return ss, nil
		}
	}
	d, _ := Builtin(DefaultID)
	return append(ss, d), nil
}

// Save writes styles to path atomically.
func Save(path string, styles []Style) error {
	var b bytes.Buffer
	b.WriteString("# Dictation Styles: Cleanup instructions per App, in priority order.\n# Edit in the Hub, or by hand and then run: dictation config reload\n\n")
	if err := toml.NewEncoder(&b).Encode(file{styles}); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b.Bytes(), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Reset replaces the built-in Style id with its shipped version, keeping
// its place in the list.
func Reset(styles []Style, id string) ([]Style, error) {
	b, ok := Builtin(id)
	if !ok {
		return nil, fmt.Errorf("%q is not a built-in Style", id)
	}
	out := append([]Style(nil), styles...)
	for i := range out {
		if out[i].ID == id {
			out[i] = b
			return out, nil
		}
	}
	return append(out, b), nil
}
