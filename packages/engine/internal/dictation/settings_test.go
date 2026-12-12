package dictation

import (
	"testing"
	"time"
)

func TestSetSettingsAppliesLive(t *testing.T) {
	s := NewService(nil, nil, ServiceOptions{TapThreshold: time.Second, WarmMic: time.Second})
	s.SetSettings(Settings{TrailingAudio: 7 * time.Millisecond, WarmMic: 3 * time.Second, TapThreshold: 0})
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.opts.TrailingAudio != 7*time.Millisecond || s.opts.WarmMic != 3*time.Second || s.opts.TapThreshold != DefaultTapThreshold {
		t.Fatalf("opts = %+v", s.opts)
	}
}
