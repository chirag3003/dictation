package dictation

import "time"

// HotkeyDown handles a press of the hotkey, from whichever source (the
// GNOME extension, a portal shortcut, evdev). With no Dictation in progress
// it starts one that is inserted when done; otherwise it stops the one in
// progress, which ends a Hands-free Dictation on its second tap.
func (s *Service) HotkeyDown() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pressed = nil
	if s.paused {
		return nil
	}
	if s.active != nil {
		return s.stop()
	}
	if err := s.start(true); err != nil {
		return err
	}
	s.pressed, s.pressedAt = s.active, time.Now()
	return nil
}

// HotkeyUp handles a release of the hotkey. Released within TapThreshold
// of the press that started it, the Dictation goes on Hands-free; released
// later, it was Hold-to-talk and stops now.
func (s *Service) HotkeyUp() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.pressed
	s.pressed = nil
	if d == nil || d != s.active || time.Since(s.pressedAt) < s.opts.TapThreshold {
		return nil
	}
	return s.stop()
}
