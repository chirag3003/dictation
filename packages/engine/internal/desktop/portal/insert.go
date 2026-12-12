package portal

import (
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
)

// AppID is the app id registered with the portal registry; it matches
// the installed .desktop file.
const AppID = "io.github.chirag3003.Dictation"

// Inserter performs Insertion through the portals. It opens the
// RemoteDesktop session on first use, so the permission prompt appears at
// the first Insertion (and, thanks to the restore token, only then).
type Inserter struct {
	Conn   *dbus.Conn
	Tokens TokenFile

	mu     sync.Mutex
	remote *Remote
	paster *Paster
}

// Insert pastes text and returns the Insertion method, "paste".
func (i *Inserter) Insert(text string) (string, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.remote == nil {
		r, err := OpenRemote(i.Conn, i.Tokens)
		if err != nil {
			return "", err
		}
		i.remote = r
		i.paster = &Paster{Clipboard: r, Keys: r, Settle: 50 * time.Millisecond}
	}
	if err := i.paster.Insert(text); err != nil {
		// The session may have been closed or revoked; reopen next time.
		i.remote.Close()
		i.remote, i.paster = nil, nil
		return "", err
	}
	return "paste", nil
}

// Close ends the RemoteDesktop session, if open.
func (i *Inserter) Close() {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.remote != nil {
		i.remote.Close()
		i.remote, i.paster = nil, nil
	}
}
