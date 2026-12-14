package windesktop

import (
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeInsertOS struct {
	mu           sync.Mutex
	focus        FocusInfo
	clipText     string
	clipHTML     string
	hasClip      bool
	heldCount    int
	pastes       []bool // true = Shift+Insert, false = Ctrl+V
	sendPasteErr error
}

func (f *fakeInsertOS) foreground() FocusInfo {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.focus
}

func (f *fakeInsertOS) readClipboardText() (string, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.clipText, f.hasClip
}

func (f *fakeInsertOS) writeClipboard(text, html string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.clipText = text
	f.clipHTML = html
	f.hasClip = true
	return nil
}

func (f *fakeInsertOS) modifiersHeld() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.heldCount > 0 {
		f.heldCount--
		return true
	}
	return false
}

func (f *fakeInsertOS) sendPaste(useShiftInsert bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.sendPasteErr != nil {
		return f.sendPasteErr
	}
	f.pastes = append(f.pastes, useShiftInsert)
	return nil
}

func (f *fakeInsertOS) sleep(time.Duration) {}

func TestInserterRestoresClipboardAndHandlesMinttyAndHTML(t *testing.T) {
	fake := &fakeInsertOS{
		focus:     FocusInfo{HasFocus: true, AppID: "notepad"},
		clipText:  "original-clip",
		hasClip:   true,
		heldCount: 2,
	}
	ins := &Inserter{os: fake, restoreDelay: 30 * time.Millisecond}

	method, err := ins.InsertFormatted("hello", "<p>hello</p>")
	if err != nil || method != "paste" {
		t.Fatalf("InsertFormatted = (%q, %v), want (paste, nil)", method, err)
	}
	fake.mu.Lock()
	if len(fake.pastes) != 1 || fake.pastes[0] != false {
		t.Fatalf("pastes = %v, want [false] (Ctrl+V)", fake.pastes)
	}
	if fake.clipHTML != "<p>hello</p>" {
		t.Fatalf("clipHTML = %q, want <p>hello</p>", fake.clipHTML)
	}
	fake.mu.Unlock()

	time.Sleep(70 * time.Millisecond)
	got, _ := fake.readClipboardText()
	if got != "original-clip" {
		t.Fatalf("clipboard after restore = %q, want original-clip", got)
	}

	// Mintty uses Shift+Insert.
	fake.mu.Lock()
	fake.focus = FocusInfo{HasFocus: true, AppID: "mintty", IsTerminal: true, IsMintty: true}
	fake.mu.Unlock()
	method, err = ins.Insert("ls -la")
	if err != nil || method != "paste" {
		t.Fatalf("Insert mintty = (%q, %v)", method, err)
	}
	fake.mu.Lock()
	if len(fake.pastes) != 2 || fake.pastes[1] != true {
		t.Fatalf("pastes = %v, want second paste true (Shift+Insert)", fake.pastes)
	}
	fake.mu.Unlock()
}

func TestInserterOverlappingPastesPreserveOriginalClipboard(t *testing.T) {
	fake := &fakeInsertOS{
		focus:    FocusInfo{HasFocus: true, AppID: "msedge"},
		clipText: "keep-me",
		hasClip:  true,
	}
	ins := &Inserter{os: fake, restoreDelay: 50 * time.Millisecond}

	if _, err := ins.Insert("first"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(15 * time.Millisecond)
	if _, err := ins.Insert("second"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(90 * time.Millisecond)
	got, _ := fake.readClipboardText()
	if got != "keep-me" {
		t.Fatalf("clipboard after overlapping pastes = %q, want keep-me", got)
	}
}

func TestInserterElevatedWindowFallsBackToClipboardOnly(t *testing.T) {
	fake := &fakeInsertOS{
		focus:    FocusInfo{HasFocus: true, AppID: "powershell", Elevated: true},
		clipText: "old",
		hasClip:  true,
	}
	var notice string
	ins := &Inserter{
		os:           fake,
		onNotice:     func(msg string) { notice = msg },
		restoreDelay: 20 * time.Millisecond,
	}

	method, err := ins.Insert("admin command")
	if err != nil || method != "clipboard-only" {
		t.Fatalf("Insert elevated = (%q, %v), want (clipboard-only, nil)", method, err)
	}
	if !strings.Contains(strings.ToLower(notice), "elevated") {
		t.Fatalf("expected elevated notice, got %q", notice)
	}
	time.Sleep(40 * time.Millisecond)
	got, _ := fake.readClipboardText()
	if got != "admin command" {
		t.Fatalf("elevated fallback must leave text on clipboard, got %q", got)
	}
}

func TestFormatCFHTMLOffsets(t *testing.T) {
	out := formatCFHTML("<ul><li>one</li></ul>")
	if !strings.HasPrefix(out, "Version:0.9\r\n") {
		t.Fatalf("missing Version:0.9 header: %q", out)
	}
	if !strings.Contains(out, "<!--StartFragment--><ul><li>one</li></ul><!--EndFragment-->") {
		t.Fatalf("missing fragment markers: %q", out)
	}
}

