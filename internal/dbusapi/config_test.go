package dbusapi_test

import (
	"errors"
	"testing"

	"github.com/chirag3003/dictation/internal/dictation"
)

func TestReloadConfig(t *testing.T) {
	srv, c := serve(t, &fakeBackend{state: dictation.Idle})
	if err := c.ReloadConfig(); err == nil {
		t.Fatal("ReloadConfig without a reloader succeeded")
	}
	n := 0
	srv.SetConfigReloader(func() error { n++; return nil })
	if err := c.ReloadConfig(); err != nil || n != 1 {
		t.Fatalf("ReloadConfig = %v, calls %d", err, n)
	}
	srv.SetConfigReloader(func() error { return errors.New("bad config") })
	if err := c.ReloadConfig(); err == nil {
		t.Fatal("ReloadConfig error not passed on")
	}
}
