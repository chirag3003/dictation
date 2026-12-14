//go:build windows

package netstate

import (
	"errors"
	"testing"
)

func TestWindowsOnline(t *testing.T) {
	if !(Windows{probe: func() (bool, error) { return true, nil }}).Online() {
		t.Fatal("expected Online=true when probe returns true")
	}
	if (Windows{probe: func() (bool, error) { return false, nil }}).Online() {
		t.Fatal("expected Online=false when probe returns false")
	}
	if !(Windows{probe: func() (bool, error) { return false, errors.New("dll missing") }}).Online() {
		t.Fatal("expected Online=true fallback when probe errors")
	}
}

