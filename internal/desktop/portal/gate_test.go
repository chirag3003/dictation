package portal

import (
	"testing"
	"time"
)

func TestGateDropsRepeatsWhileHeld(t *testing.T) {
	now := time.Unix(0, 0)
	g := &Gate{RepeatWindow: 100 * time.Millisecond, now: func() time.Time { return now }}
	if !g.Press() {
		t.Fatal("first press dropped")
	}
	now = now.Add(30 * time.Millisecond)
	if g.Press() {
		t.Fatal("autorepeat press passed while held")
	}
	if !g.Release() {
		t.Fatal("release dropped")
	}
	if g.Release() {
		t.Fatal("second release passed")
	}
}

func TestGateDropsPressRightAfterRelease(t *testing.T) {
	now := time.Unix(0, 0)
	g := &Gate{RepeatWindow: 100 * time.Millisecond, now: func() time.Time { return now }}
	g.Press()
	now = now.Add(time.Second)
	g.Release()
	now = now.Add(20 * time.Millisecond)
	if g.Press() {
		t.Fatal("repeat press within the window passed")
	}
	if g.Release() {
		t.Fatal("release of a dropped press passed")
	}
	now = now.Add(200 * time.Millisecond)
	if !g.Press() {
		t.Fatal("a real second tap was dropped")
	}
}
