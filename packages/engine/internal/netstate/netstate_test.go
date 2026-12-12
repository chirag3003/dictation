package netstate_test

import (
	"testing"

	"github.com/chirag3003/dictation/internal/netstate"
)

func TestOnline(t *testing.T) {
	for st, want := range map[uint32]bool{0: true, 10: false, 20: false, 30: false, 40: false, 50: true, 60: true, 70: true} {
		if netstate.Online(st) != want {
			t.Errorf("Online(%d) = %v", st, !want)
		}
	}
	if !(netstate.NetworkManager{}).Online() {
		t.Error("no bus should count as online")
	}
}
