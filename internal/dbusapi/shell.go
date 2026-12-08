package dbusapi

import (
	"context"
	"time"

	"github.com/godbus/dbus/v5"
)

// The GNOME Shell extension exports Shell1, which the service calls for
// Insertion (ADR 0004).
const (
	ShellBusName   = "io.github.chirag3003.Dictation.Shell"
	ShellPath      = dbus.ObjectPath("/io/github/chirag3003/Dictation/Shell")
	ShellInterface = "io.github.chirag3003.Dictation.Shell1"
)

// insertTimeout bounds how long Insertion may block the service.
const insertTimeout = 2 * time.Second

// Shell calls the extension.
type Shell struct {
	obj dbus.BusObject
}

// NewShell returns a Shell client using conn.
func NewShell(conn *dbus.Conn) *Shell {
	return &Shell{obj: conn.Object(ShellBusName, ShellPath)}
}

// Insert asks the extension to place text in the focused application and
// returns how it did so: commit, paste or clipboard-only.
func (s *Shell) Insert(text string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), insertTimeout)
	defer cancel()
	var method string
	err := s.obj.CallWithContext(ctx, ShellInterface+".Insert", dbus.FlagNoAutoStart, text).Store(&method)
	return method, err
}
