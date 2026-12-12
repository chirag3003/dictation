package portal

import (
	"sync"
	"time"
)

// Clipboard reads and writes the text clipboard.
type Clipboard interface {
	// ReadText returns the clipboard's text; ok is false when it holds none.
	ReadText() (text string, ok bool, err error)
	WriteText(text string) error
}

// Keys sends the paste chord to the focused application.
type Keys interface {
	Paste() error
}

// Paster performs Insertion by clipboard plus paste chord, then restores
// the clipboard. Insertions are serialized so overlapping ones cannot
// restore each other's text.
type Paster struct {
	Clipboard Clipboard
	Keys      Keys
	// Settle is how long to wait after writing the clipboard and after
	// pasting, so the target app reads the new text before the restore.
	Settle time.Duration

	mu sync.Mutex
}

// Insert pastes text into the focused application. The previous text
// clipboard is restored even when pasting fails; non-text contents are not.
func (p *Paster) Insert(text string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	old, had, err := p.Clipboard.ReadText()
	if err != nil {
		had = false
	}
	if err := p.Clipboard.WriteText(text); err != nil {
		return err
	}
	time.Sleep(p.Settle)
	pasteErr := p.Keys.Paste()
	if had {
		time.Sleep(p.Settle)
		if err := p.Clipboard.WriteText(old); err != nil && pasteErr == nil {
			return err
		}
	}
	return pasteErr
}
