package windesktop

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

const (
	modifierWaitMax  = 500 * time.Millisecond
	modifierPollStep = 10 * time.Millisecond
	restoreDelay     = 600 * time.Millisecond
)

// winInsertOS is the thin Win32 OS boundary seam for Insertion.
type winInsertOS interface {
	foreground() FocusInfo
	readClipboardText() (string, bool)
	writeClipboard(text, html string) error
	modifiersHeld() bool
	sendPaste(useShiftInsert bool) error
	sleep(d time.Duration)
}

// Inserter places final Dictation text into the focused Windows App.
type Inserter struct {
	os       winInsertOS
	onNotice func(msg string)

	mu            sync.Mutex
	restoreTimer  *time.Timer
	savedClip     string
	hasSavedClip  bool
	pendingPasted string
	restoreDelay  time.Duration
}

// NewInserter creates an Inserter using the live Windows OS backend.
func NewInserter(onNotice func(msg string)) *Inserter {
	return &Inserter{
		os:           newWin32InsertOS(),
		onNotice:     onNotice,
		restoreDelay: restoreDelay,
	}
}

func (i *Inserter) delay() time.Duration {
	if i.restoreDelay > 0 {
		return i.restoreDelay
	}
	return restoreDelay
}

// Insert places plain text into the focused Windows App.
func (i *Inserter) Insert(text string) (string, error) {
	return i.InsertFormatted(text, "")
}

// InsertFormatted places text (and optional HTML fragment) into the focused
// Windows App, returning the insertion method ("paste" or "clipboard-only").
func (i *Inserter) InsertFormatted(text, html string) (string, error) {
	i.mu.Lock()
	defer i.mu.Unlock()

	focus := i.os.foreground()
	if !focus.HasFocus || focus.Elevated {
		i.cancelRestoreLocked()
		if err := i.os.writeClipboard(text, html); err != nil {
			return "", err
		}
		if i.onNotice != nil {
			if focus.Elevated {
				i.onNotice("Copied to clipboard — paste in elevated app")
			} else {
				i.onNotice("Copied to clipboard — no window focused")
			}
		}
		return "clipboard-only", nil
	}

	// Preserve original clipboard text across overlapping insertions.
	if i.restoreTimer != nil {
		i.restoreTimer.Stop()
		i.restoreTimer = nil
	} else {
		if prev, ok := i.os.readClipboardText(); ok {
			i.savedClip = prev
			i.hasSavedClip = true
		} else {
			i.savedClip = ""
			i.hasSavedClip = false
		}
	}

	if err := i.os.writeClipboard(text, html); err != nil {
		return "", err
	}

	// Wait briefly for any held hotkey modifiers to release before Ctrl+V.
	waited := time.Duration(0)
	for waited < modifierWaitMax && i.os.modifiersHeld() {
		i.os.sleep(modifierPollStep)
		waited += modifierPollStep
	}

	if err := i.os.sendPaste(focus.IsMintty); err != nil {
		i.cancelRestoreLocked()
		return "clipboard-only", nil
	}

	i.pendingPasted = text
	pastedSnapshot := text
	i.restoreTimer = time.AfterFunc(i.delay(), func() {
		i.mu.Lock()
		defer i.mu.Unlock()
		if !i.hasSavedClip {
			i.restoreTimer = nil
			return
		}
		if cur, ok := i.os.readClipboardText(); ok && cur == pastedSnapshot {
			_ = i.os.writeClipboard(i.savedClip, "")
		}
		i.hasSavedClip = false
		i.savedClip = ""
		i.pendingPasted = ""
		i.restoreTimer = nil
	})

	return "paste", nil
}

func (i *Inserter) cancelRestoreLocked() {
	if i.restoreTimer != nil {
		i.restoreTimer.Stop()
		i.restoreTimer = nil
	}
	i.hasSavedClip = false
	i.savedClip = ""
	i.pendingPasted = ""
}

// formatCFHTML wraps an HTML fragment in the Windows CF_HTML Version:0.9
// clipboard envelope with exact UTF-8 byte offsets.
func formatCFHTML(fragment string) string {
	const headerTpl = "Version:0.9\r\n" +
		"StartHTML:%010d\r\n" +
		"EndHTML:%010d\r\n" +
		"StartFragment:%010d\r\n" +
		"EndFragment:%010d\r\n"
	const prefix = "<html><body><!--StartFragment-->"
	const suffix = "<!--EndFragment--></body></html>"

	headerLen := len(fmt.Sprintf(headerTpl, 0, 0, 0, 0))
	startHTML := headerLen
	startFrag := startHTML + len(prefix)
	endFrag := startFrag + len(fragment)
	endHTML := endFrag + len(suffix)

	var b strings.Builder
	b.Grow(endHTML)
	fmt.Fprintf(&b, headerTpl, startHTML, endHTML, startFrag, endFrag)
	b.WriteString(prefix)
	b.WriteString(fragment)
	b.WriteString(suffix)
	return b.String()
}
