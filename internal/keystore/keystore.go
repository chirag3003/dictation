// Package keystore keeps Provider keys in the desktop keyring (Secret
// Service), never in a file (ADR 0007).
package keystore

import (
	"errors"
	"fmt"
	"sync"
)

var (
	// ErrUnavailable means there is no working keyring, so a key cannot be
	// stored safely.
	ErrUnavailable = errors.New("no desktop keyring is available to store the key safely; install and unlock one, such as GNOME Keyring, then try again")
	// ErrNotFound means no key is stored for the Provider.
	ErrNotFound = errors.New("no key is stored for this Provider")
)

// Store saves, reads and deletes one key per Provider ID.
type Store interface {
	// Save stores key for the Provider, replacing any key it had.
	Save(providerID, key string) error
	// Read returns the Provider's key, or ErrNotFound.
	Read(providerID string) (string, error)
	// Delete removes the Provider's key; deleting a missing key is not an
	// error.
	Delete(providerID string) error
}

// Fake is an in-memory Store for tests. SetUnavailable makes it behave as
// a system without a keyring.
type Fake struct {
	mu          sync.Mutex
	keys        map[string]string
	unavailable bool
}

// NewFake returns an empty, available Fake.
func NewFake() *Fake { return &Fake{keys: map[string]string{}} }

// SetUnavailable turns the "no keyring" mode on or off.
func (f *Fake) SetUnavailable(on bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.unavailable = on
}

// Keys returns a copy of the stored keys, by Provider ID.
func (f *Fake) Keys() map[string]string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := map[string]string{}
	for k, v := range f.keys {
		out[k] = v
	}
	return out
}

func (f *Fake) Save(id, key string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.unavailable {
		return fmt.Errorf("saving the key: %w", ErrUnavailable)
	}
	f.keys[id] = key
	return nil
}

func (f *Fake) Read(id string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.unavailable {
		return "", fmt.Errorf("reading the key: %w", ErrUnavailable)
	}
	k, ok := f.keys[id]
	if !ok {
		return "", ErrNotFound
	}
	return k, nil
}

func (f *Fake) Delete(id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.unavailable {
		return fmt.Errorf("deleting the key: %w", ErrUnavailable)
	}
	delete(f.keys, id)
	return nil
}
