package dbusapi_test

import (
	"errors"
	"sync/atomic"
	"testing"

	"github.com/chirag3003/dictation/internal/dictation"
)

func TestReloadConfig(t *testing.T) {
	srv, c := serve(t, &fakeBackend{state: dictation.Idle})
	if err := c.ReloadConfig(); err == nil {
		t.Fatal("ReloadConfig without a reloader succeeded")
	}
	var n atomic.Int32
	srv.SetConfigReloader(func() error { n.Add(1); return nil })
	if err := c.ReloadConfig(); err != nil || n.Load() != 1 {
		t.Fatalf("ReloadConfig = %v, calls %d", err, n.Load())
	}
	srv.SetConfigReloader(func() error { return errors.New("bad config") })
	if err := c.ReloadConfig(); err == nil {
		t.Fatal("ReloadConfig error not passed on")
	}
}
