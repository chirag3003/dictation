package portal

import (
	"github.com/godbus/dbus/v5"
)

// ShortcutID is the id of the dictation hotkey in the GlobalShortcuts portal.
const ShortcutID = "dictate"

// Hotkey receives the debounced hotkey; the Service's HotkeyDown and
// HotkeyUp run the tap/hold logic.
type Hotkey interface {
	HotkeyDown() error
	HotkeyUp() error
}

// Shortcuts is a GlobalShortcuts session forwarding the hotkey.
type Shortcuts struct {
	conn    *dbus.Conn
	session dbus.ObjectPath
	ch      chan *dbus.Signal
	stop    chan struct{}
	done    chan struct{}
}

// BindShortcuts binds the dictation hotkey and forwards its press and
// release through gate to h. On GNOME the user confirms the binding in a
// Settings dialog the first time; preferredTrigger (e.g. "CTRL+ALT+d") is
// only a suggestion. onErr receives errors from h.
func BindShortcuts(conn *dbus.Conn, preferredTrigger string, gate *Gate, h Hotkey, onErr func(error)) (*Shortcuts, error) {
	session, err := createSession(conn, shortcutsIface)
	if err != nil {
		return nil, err
	}
	type shortcut struct {
		ID   string
		Opts map[string]dbus.Variant
	}
	opts := map[string]dbus.Variant{"description": dbus.MakeVariant("Dictate (hold to talk, tap for hands-free)")}
	if preferredTrigger != "" {
		opts["preferred_trigger"] = dbus.MakeVariant(preferredTrigger)
	}
	if _, err := request(conn, shortcutsIface+".BindShortcuts", nil,
		session, []shortcut{{ShortcutID, opts}}, ""); err != nil {
		closeSession(conn, session)
		return nil, err
	}
	s := &Shortcuts{conn: conn, session: session, ch: make(chan *dbus.Signal, 16), stop: make(chan struct{}), done: make(chan struct{})}
	if err := conn.AddMatchSignal(dbus.WithMatchInterface(shortcutsIface)); err != nil {
		closeSession(conn, session)
		return nil, err
	}
	conn.Signal(s.ch)
	go s.loop(gate, h, onErr)
	return s, nil
}

func (s *Shortcuts) loop(gate *Gate, h Hotkey, onErr func(error)) {
	defer close(s.done)
	for {
		var sig *dbus.Signal
		select {
		case <-s.stop:
			return
		case sig = <-s.ch:
		}
		if len(sig.Body) < 2 {
			continue
		}
		if p, _ := sig.Body[0].(dbus.ObjectPath); p != s.session {
			continue
		}
		if id, _ := sig.Body[1].(string); id != ShortcutID {
			continue
		}
		var err error
		switch sig.Name {
		case shortcutsIface + ".Activated":
			if gate.Press() {
				err = h.HotkeyDown()
			}
		case shortcutsIface + ".Deactivated":
			if gate.Release() {
				err = h.HotkeyUp()
			}
		}
		if err != nil && onErr != nil {
			onErr(err)
		}
	}
}

// Close ends the session and stops forwarding.
func (s *Shortcuts) Close() {
	s.conn.RemoveSignal(s.ch)
	s.conn.RemoveMatchSignal(dbus.WithMatchInterface(shortcutsIface))
	close(s.stop)
	<-s.done
	closeSession(s.conn, s.session)
}
