// Package windesktop implements the Windows desktop companion layer inside
// dictationd: global hotkeys (WH_KEYBOARD_LL), focused App detection,
// Insertion (clipboard + SendInput with UIPI fallback), and login autostart.
package windesktop

import (
	"fmt"
	"strings"
	"sync"
)

// DefaultHotkey is the Windows default Dictation hotkey (avoids Win11 Win+Z
// Snap Layouts and Win+Space keyboard layout switching).
const DefaultHotkey = "RightCtrl"

// Windows Virtual-Key codes used by the hotkey parser and matcher.
const (
	vkEscape   uint32 = 0x1B
	vkSpace    uint32 = 0x20
	vkInsert   uint32 = 0x2D
	vkLShift   uint32 = 0xA0
	vkRShift   uint32 = 0xA1
	vkLControl uint32 = 0xA2
	vkRControl uint32 = 0xA3
	vkLMenu    uint32 = 0xA4 // Left Alt
	vkRMenu    uint32 = 0xA5 // Right Alt
	vkLWin     uint32 = 0x5B
	vkRWin     uint32 = 0x5C
	vkF1       uint32 = 0x70
	vkV        uint32 = 0x56
	vkControl  uint32 = 0x11
	vkShift    uint32 = 0x10
)

// Modifier bitmask for chord matching.
type ModMask uint8

const (
	ModCtrl ModMask = 1 << iota
	ModAlt
	ModShift
	ModSuper
)

// Chord represents either a lone modifier key (e.g. RightCtrl) or a
// modifier+key combination (e.g. <Ctrl><Alt>space).
type Chord struct {
	LoneVK uint32  // non-zero when binding a lone modifier key (e.g. VK_RCONTROL)
	Mods   ModMask // required modifiers when LoneVK == 0
	KeyVK  uint32  // main virtual key when LoneVK == 0
}

// ParseAccelerator parses an accelerator string such as "RightCtrl",
// "<Ctrl><Alt>space", or "<Super>z" into a Windows virtual-key Chord.
func ParseAccelerator(spec string) (Chord, error) {
	s := strings.TrimSpace(spec)
	if s == "" {
		return Chord{}, fmt.Errorf("windesktop: empty hotkey")
	}

	// Lone modifier tokens (case-insensitive).
	switch strings.ToLower(s) {
	case "rightctrl", "rctrl", "control_r":
		return Chord{LoneVK: vkRControl}, nil
	case "leftctrl", "lctrl", "control_l":
		return Chord{LoneVK: vkLControl}, nil
	case "rightalt", "ralt", "alt_r":
		return Chord{LoneVK: vkRMenu}, nil
	case "leftalt", "lalt", "alt_l":
		return Chord{LoneVK: vkLMenu}, nil
	case "rightshift", "rshift", "shift_r":
		return Chord{LoneVK: vkRShift}, nil
	case "leftshift", "lshift", "shift_l":
		return Chord{LoneVK: vkLShift}, nil
	case "rightsuper", "rsuper", "super_r", "rwin":
		return Chord{LoneVK: vkRWin}, nil
	case "leftsuper", "lsuper", "super_l", "lwin":
		return Chord{LoneVK: vkLWin}, nil
	}

	var mods ModMask
	rest := s
	for strings.HasPrefix(rest, "<") {
		end := strings.Index(rest, ">")
		if end < 0 {
			return Chord{}, fmt.Errorf("windesktop: malformed hotkey %q", spec)
		}
		tok := strings.ToLower(rest[1:end])
		switch tok {
		case "ctrl", "control", "primary":
			mods |= ModCtrl
		case "alt", "mod1":
			mods |= ModAlt
		case "shift":
			mods |= ModShift
		case "super", "win", "meta", "mod4":
			mods |= ModSuper
		default:
			return Chord{}, fmt.Errorf("windesktop: unknown modifier <%s> in %q", rest[1:end], spec)
		}
		rest = rest[end+1:]
	}

	vk, ok := parseKeyToken(rest)
	if !ok {
		return Chord{}, fmt.Errorf("windesktop: unknown key %q in hotkey %q", rest, spec)
	}
	return Chord{Mods: mods, KeyVK: vk}, nil
}

func parseKeyToken(tok string) (uint32, bool) {
	t := strings.ToLower(strings.TrimSpace(tok))
	if t == "" {
		return 0, false
	}
	if len(t) == 1 {
		ch := t[0]
		if ch >= 'a' && ch <= 'z' {
			return uint32('A' + (ch - 'a')), true
		}
		if ch >= '0' && ch <= '9' {
			return uint32(ch), true
		}
	}
	switch t {
	case "space":
		return vkSpace, true
	case "tab":
		return 0x09, true
	case "return", "enter":
		return 0x0D, true
	case "escape", "esc":
		return vkEscape, true
	case "backspace":
		return 0x08, true
	case "insert":
		return vkInsert, true
	case "delete":
		return 0x2E, true
	case "f1":
		return vkF1 + 0, true
	case "f2":
		return vkF1 + 1, true
	case "f3":
		return vkF1 + 2, true
	case "f4":
		return vkF1 + 3, true
	case "f5":
		return vkF1 + 4, true
	case "f6":
		return vkF1 + 5, true
	case "f7":
		return vkF1 + 6, true
	case "f8":
		return vkF1 + 7, true
	case "f9":
		return vkF1 + 8, true
	case "f10":
		return vkF1 + 9, true
	case "f11":
		return vkF1 + 10, true
	case "f12":
		return vkF1 + 11, true
	}
	return 0, false
}

// HotkeyCallbacks are invoked asynchronously by the hotkey listener.
type HotkeyCallbacks struct {
	OnDown   func()
	OnUp     func()
	OnCancel func() // called when Esc is pressed while IsListening() is true
	// IsListening reports whether Dictation is currently listening (so Esc
	// only cancels active Dictations and never eats Esc otherwise).
	IsListening func() bool
}

// hotkeyMatcher is the pure-Go state machine driven by low-level key events.
type hotkeyMatcher struct {
	mu      sync.Mutex
	chord   Chord
	cb      HotkeyCallbacks
	pressed map[uint32]bool
	active  bool // true while our chord is currently held down
}

func newHotkeyMatcher(chord Chord, cb HotkeyCallbacks) *hotkeyMatcher {
	return &hotkeyMatcher{
		chord:   chord,
		cb:      cb,
		pressed: make(map[uint32]bool),
	}
}

func (m *hotkeyMatcher) setChord(chord Chord) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.chord = chord
	m.active = false
}

func (m *hotkeyMatcher) currentMods() ModMask {
	var mods ModMask
	if m.pressed[vkLControl] || m.pressed[vkRControl] || m.pressed[vkControl] {
		mods |= ModCtrl
	}
	if m.pressed[vkLMenu] || m.pressed[vkRMenu] {
		mods |= ModAlt
	}
	if m.pressed[vkLShift] || m.pressed[vkRShift] || m.pressed[vkShift] {
		mods |= ModShift
	}
	if m.pressed[vkLWin] || m.pressed[vkRWin] {
		mods |= ModSuper
	}
	return mods
}

// handleKey processes one key-down or key-up event. Returns true if the event
// should be swallowed (consumed) rather than forwarded to the focused App.
func (m *hotkeyMatcher) handleKey(vk uint32, down bool) bool {
	m.mu.Lock()
	if down {
		if m.pressed[vk] {
			// Ignore key auto-repeat while held.
			swallow := m.active && (vk == m.chord.LoneVK || vk == m.chord.KeyVK)
			m.mu.Unlock()
			return swallow
		}
		m.pressed[vk] = true

		// Esc cancels an active Dictation.
		if vk == vkEscape && m.cb.IsListening != nil && m.cb.IsListening() {
			onCancel := m.cb.OnCancel
			m.mu.Unlock()
			if onCancel != nil {
				onCancel()
			}
			return true
		}

		matched := false
		if m.chord.LoneVK != 0 {
			// Lone modifier: only trigger when no other key is pressed.
			matched = vk == m.chord.LoneVK && len(m.pressed) == 1
		} else {
			matched = vk == m.chord.KeyVK && m.currentMods() == m.chord.Mods
		}
		if matched && !m.active {
			m.active = true
			onDown := m.cb.OnDown
			m.mu.Unlock()
			if onDown != nil {
				onDown()
			}
			// Swallow non-lone main key so it doesn't type into the focused App.
			return m.chord.LoneVK == 0
		}
		m.mu.Unlock()
		return false
	}

	// Key up.
	delete(m.pressed, vk)
	if m.active {
		released := (m.chord.LoneVK != 0 && vk == m.chord.LoneVK) ||
			(m.chord.LoneVK == 0 && (vk == m.chord.KeyVK || (m.currentMods()&m.chord.Mods) != m.chord.Mods))
		if released {
			m.active = false
			onUp := m.cb.OnUp
			swallow := m.chord.LoneVK == 0 && vk == m.chord.KeyVK
			m.mu.Unlock()
			if onUp != nil {
				onUp()
			}
			return swallow
		}
	}
	m.mu.Unlock()
	return false
}

