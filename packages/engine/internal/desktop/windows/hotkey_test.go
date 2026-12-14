package windesktop

import "testing"

func TestParseAccelerator(t *testing.T) {
	c, err := ParseAccelerator("RightCtrl")
	if err != nil || c.LoneVK != vkRControl {
		t.Fatalf("ParseAccelerator(RightCtrl) = (%+v, %v)", c, err)
	}
	c, err = ParseAccelerator("<Ctrl><Alt>space")
	if err != nil || c.LoneVK != 0 || c.Mods != (ModCtrl|ModAlt) || c.KeyVK != vkSpace {
		t.Fatalf("ParseAccelerator(<Ctrl><Alt>space) = (%+v, %v)", c, err)
	}
	c, err = ParseAccelerator("<Super>z")
	if err != nil || c.Mods != ModSuper || c.KeyVK != uint32('Z') {
		t.Fatalf("ParseAccelerator(<Super>z) = (%+v, %v)", c, err)
	}
	if _, err := ParseAccelerator(""); err == nil {
		t.Fatal("expected error for empty accelerator")
	}
	if _, err := ParseAccelerator("<Bogus>a"); err == nil {
		t.Fatal("expected error for unknown modifier")
	}
}

func TestHotkeyMatcherLoneRightCtrlAndRepeatAndEscCancel(t *testing.T) {
	chord, err := ParseAccelerator(DefaultHotkey)
	if err != nil {
		t.Fatal(err)
	}
	var downs, ups, cancels int
	listening := false
	m := newHotkeyMatcher(chord, HotkeyCallbacks{
		OnDown:      func() { downs++; listening = true },
		OnUp:        func() { ups++ },
		OnCancel:    func() { cancels++; listening = false },
		IsListening: func() bool { return listening },
	})

	// Press Right Ctrl, auto-repeat twice, release.
	m.handleKey(vkRControl, true)
	m.handleKey(vkRControl, true)
	m.handleKey(vkRControl, true)
	if downs != 1 {
		t.Fatalf("downs = %d, want 1", downs)
	}
	m.handleKey(vkRControl, false)
	if ups != 1 {
		t.Fatalf("ups = %d, want 1", ups)
	}

	// Esc while listening cancels and swallows Esc.
	if !m.handleKey(vkEscape, true) {
		t.Fatal("expected Esc while listening to be swallowed")
	}
	m.handleKey(vkEscape, false)
	if cancels != 1 {
		t.Fatalf("cancels = %d, want 1", cancels)
	}

	// Esc when idle is not swallowed and does not cancel.
	if m.handleKey(vkEscape, true) {
		t.Fatal("expected Esc when idle to pass through")
	}
	m.handleKey(vkEscape, false)
	if cancels != 1 {
		t.Fatalf("cancels = %d, want 1", cancels)
	}
}

func TestHotkeyMatcherChordSwallowsMainKey(t *testing.T) {
	chord, err := ParseAccelerator("<Ctrl><Alt>space")
	if err != nil {
		t.Fatal(err)
	}
	var downs, ups int
	m := newHotkeyMatcher(chord, HotkeyCallbacks{
		OnDown: func() { downs++ },
		OnUp:   func() { ups++ },
	})

	m.handleKey(vkLControl, true)
	m.handleKey(vkLMenu, true)
	if !m.handleKey(vkSpace, true) {
		t.Fatal("expected Space in <Ctrl><Alt>space to be swallowed")
	}
	if downs != 1 {
		t.Fatalf("downs = %d, want 1", downs)
	}
	if !m.handleKey(vkSpace, false) {
		t.Fatal("expected Space release to be swallowed")
	}
	if ups != 1 {
		t.Fatalf("ups = %d, want 1", ups)
	}
}

