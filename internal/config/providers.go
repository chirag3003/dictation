package config

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/chirag3003/dictation/internal/provider"
)

// SetProviders replaces the Providers in the config file at path with ps,
// keeping every other line (and comment) as it is. Providers are written
// as [[providers]] tables at the end of the file; keys are never written.
func SetProviders(path string, ps []provider.Provider) error {
	b, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	var kept []string
	inProviders := false
	for _, l := range strings.Split(strings.TrimRight(string(b), "\n"), "\n") {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "[") {
			inProviders = strings.HasPrefix(t, "[[providers]]")
		}
		if !inProviders {
			kept = append(kept, l)
		}
	}
	for len(kept) > 0 && strings.TrimSpace(kept[len(kept)-1]) == "" {
		kept = kept[:len(kept)-1]
	}
	out := strings.Join(kept, "\n")
	if out != "" {
		out += "\n"
	}
	for _, p := range ps {
		var buf bytes.Buffer
		if err := toml.NewEncoder(&buf).Encode(p); err != nil {
			return err
		}
		out += "\n[[providers]]\n" + buf.String()
	}
	return write(path, out)
}

// ProviderFile is the config file at its path as a provider.ConfigStore.
type ProviderFile string

// Load reads the Providers from the config file.
func (f ProviderFile) Load() ([]provider.Provider, error) {
	var c struct {
		Providers []provider.Provider `toml:"providers"`
	}
	_, err := toml.DecodeFile(string(f), &c)
	if errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	return c.Providers, err
}

// Save writes the Providers to the config file.
func (f ProviderFile) Save(ps []provider.Provider) error { return SetProviders(string(f), ps) }
