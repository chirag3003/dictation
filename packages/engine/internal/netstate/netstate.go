// Package netstate tells whether the system is online, from
// NetworkManager over D-Bus, for the offline check of Cloud speech.
package netstate

import "github.com/godbus/dbus/v5"

// NetworkManager reads NetworkManager's State on the system bus.
type NetworkManager struct {
	// Conn is the system bus; nil means always online.
	Conn *dbus.Conn
}

// NetworkManager states (NMState).
const (
	nmStateUnknown        = 0
	nmStateConnectedLocal = 50
)

// Online reports whether NetworkManager has a connection. When it cannot
// tell (not running, unknown state), the system counts as online, so a
// missing NetworkManager never blocks Dictation.
func (n NetworkManager) Online() bool {
	if n.Conn == nil {
		return true
	}
	v, err := n.Conn.Object("org.freedesktop.NetworkManager", "/org/freedesktop/NetworkManager").
		GetProperty("org.freedesktop.NetworkManager.State")
	if err != nil {
		return true
	}
	st, ok := v.Value().(uint32)
	return !ok || Online(st)
}

// Online interprets an NMState: connecting, disconnected or asleep is
// offline; unknown is online.
func Online(state uint32) bool {
	return state == nmStateUnknown || state >= nmStateConnectedLocal
}
