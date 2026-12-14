//go:build windows

package keystore

import (
	"errors"
	"testing"
)

type memCredBackend struct {
	items map[string]string
}

func (m *memCredBackend) write(target, secret string) error {
	m.items[target] = secret
	return nil
}

func (m *memCredBackend) read(target string) (string, error) {
	v, ok := m.items[target]
	if !ok {
		return "", ErrNotFound
	}
	return v, nil
}

func (m *memCredBackend) del(target string) error {
	delete(m.items, target)
	return nil
}

func TestCredentialManagerSaveReadDelete(t *testing.T) {
	cm := &CredentialManager{backend: &memCredBackend{items: map[string]string{}}}

	if _, err := cm.Read("openai"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Read missing = %v, want ErrNotFound", err)
	}
	if err := cm.Save("openai", "sk-secret-1"); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if err := cm.Save("openai", "sk-secret-2"); err != nil {
		t.Fatalf("Save overwrite: %v", err)
	}
	got, err := cm.Read("openai")
	if err != nil || got != "sk-secret-2" {
		t.Fatalf("Read = (%q, %v), want (sk-secret-2, nil)", got, err)
	}
	if err := cm.Delete("openai"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := cm.Read("openai"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Read after Delete = %v, want ErrNotFound", err)
	}
	if err := cm.Delete("openai"); err != nil {
		t.Fatalf("Delete missing = %v, want nil", err)
	}
}

