package provider

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/chirag3003/dictation/internal/keystore"
)

// ConfigStore keeps the Providers, without keys: in practice the config
// file (config.ProviderFile).
type ConfigStore interface {
	Load() ([]Provider, error)
	Save([]Provider) error
}

// ErrNotFound is returned for an unknown Provider ID.
var ErrNotFound = errors.New("no such Provider")

// ErrInUse is returned when removing a Provider a stage still uses.
var ErrInUse = errors.New("the Provider is in use")

// Registry adds, tests and removes Providers: each Provider's settings go
// to Config and its key only to Keys. Keys go in once and are never
// handed back out.
type Registry struct {
	Config ConfigStore
	Keys   keystore.Store
	Client Client
	// InUse, when set, names what still uses a Provider ("the Speech
	// model"), or returns "" when nothing does. Remove refuses a Provider
	// in use.
	InUse func(id string) string

	mu sync.Mutex
}

// List returns the Providers in the order they were added.
func (r *Registry) List() ([]Provider, error) {
	ps, err := r.Config.Load()
	if ps == nil {
		ps = []Provider{}
	}
	return ps, err
}

// Get returns the Provider with id.
func (r *Registry) Get(id string) (Provider, error) {
	ps, err := r.Config.Load()
	if err != nil {
		return Provider{}, err
	}
	for _, p := range ps {
		if p.ID == id {
			return p, nil
		}
	}
	return Provider{}, fmt.Errorf("%w %q", ErrNotFound, id)
}

// Add sets up a Provider from preset with name (and baseURL for Custom),
// saving key in the keyring, then checks the key. A failed check does not
// undo the add: it is returned as checkErr, holding the Provider's error.
// err is set, and nothing is saved, when the Provider or key is refused,
// such as with no keyring available.
func (r *Registry) Add(ctx context.Context, preset PresetID, name, baseURL, key string) (p Provider, checkErr, err error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return Provider{}, nil, errors.New("paste the Provider's key")
	}
	if p, err = New(preset, name, baseURL); err != nil {
		return Provider{}, nil, err
	}
	r.mu.Lock()
	err = r.add(p, key)
	r.mu.Unlock()
	if err != nil {
		return Provider{}, nil, err
	}
	return p, r.Client.CheckKey(ctx, p, key), nil
}

func (r *Registry) add(p Provider, key string) error {
	ps, err := r.Config.Load()
	if err != nil {
		return err
	}
	if err := r.Keys.Save(p.ID, key); err != nil {
		return err
	}
	if err := r.Config.Save(append(ps, p)); err != nil {
		_ = r.Keys.Delete(p.ID)
		return err
	}
	return nil
}

// ReplaceKey stores a new key for the Provider and checks it, as Add does.
func (r *Registry) ReplaceKey(ctx context.Context, id, key string) (checkErr, err error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil, errors.New("paste the Provider's key")
	}
	p, err := r.Get(id)
	if err != nil {
		return nil, err
	}
	if err := r.Keys.Save(id, key); err != nil {
		return nil, err
	}
	return r.Client.CheckKey(ctx, p, key), nil
}

// Test checks the Provider's stored key again.
func (r *Registry) Test(ctx context.Context, id string) error {
	p, key, err := r.withKey(id)
	if err != nil {
		return err
	}
	return r.Client.CheckKey(ctx, p, key)
}

// ListModels lists the Provider's models for stage.
func (r *Registry) ListModels(ctx context.Context, id string, stage Stage) ([]string, error) {
	p, key, err := r.withKey(id)
	if err != nil {
		return nil, err
	}
	return r.Client.ListModels(ctx, p, key, stage)
}

func (r *Registry) withKey(id string) (Provider, string, error) {
	p, err := r.Get(id)
	if err != nil {
		return Provider{}, "", err
	}
	key, err := r.Keys.Read(id)
	return p, key, err
}

// Remove deletes the Provider and its key, unless a stage still uses it.
func (r *Registry) Remove(id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.InUse != nil {
		if what := r.InUse(id); what != "" {
			return fmt.Errorf("%w: %s uses it; switch that first", ErrInUse, what)
		}
	}
	ps, err := r.Config.Load()
	if err != nil {
		return err
	}
	i := slices.IndexFunc(ps, func(p Provider) bool { return p.ID == id })
	if i < 0 {
		return fmt.Errorf("%w %q", ErrNotFound, id)
	}
	if err := r.Keys.Delete(id); err != nil {
		return err
	}
	return r.Config.Save(slices.Delete(ps, i, i+1))
}
