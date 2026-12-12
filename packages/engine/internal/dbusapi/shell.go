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

// shellCallTimeout bounds how long a call to the extension, such as
// Insertion, may block the service.
const shellCallTimeout = 2 * time.Second

// Shell calls the extension.
type Shell struct {
	conn *dbus.Conn
	obj  dbus.BusObject
}

// NewShell returns a Shell client using conn.
func NewShell(conn *dbus.Conn) *Shell {
	return &Shell{conn: conn, obj: conn.Object(ShellBusName, ShellPath)}
}

// Insert asks the extension to place text in the focused application and
// returns how it did so: commit, paste or clipboard-only.
func (s *Shell) Insert(text string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), shellCallTimeout)
	defer cancel()
	var method string
	err := s.obj.CallWithContext(ctx, ShellInterface+".Insert", dbus.FlagNoAutoStart, text).Store(&method)
	return method, err
}

// InsertFormatted asks the extension to paste a Formatted Dictation with
// both text/plain and text/html on the clipboard, so rich editors get real
// structure and plain fields the dash lines. It returns the method.
func (s *Shell) InsertFormatted(text, html string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), shellCallTimeout)
	defer cancel()
	var method string
	err := s.obj.CallWithContext(ctx, ShellInterface+".InsertFormatted", dbus.FlagNoAutoStart, text, html).Store(&method)
	return method, err
}

// App is the focused application as the extension sees it.
type App struct {
	ID       string // desktop app id, e.g. org.gnome.Ptyxis; may be empty
	WMClass  string
	Terminal bool   // Insertion pastes with Ctrl+Shift+V
	Title    string // the focused window's title
}

// FocusedApp asks the extension which application has focus.
func (s *Shell) FocusedApp() (App, error) {
	ctx, cancel := context.WithTimeout(context.Background(), shellCallTimeout)
	defer cancel()
	var a App
	err := s.obj.CallWithContext(ctx, ShellInterface+".GetFocusedApp", dbus.FlagNoAutoStart).
		Store(&a.ID, &a.WMClass, &a.Terminal, &a.Title)
	return a, err
}

// Running reports whether the extension is on the bus.
func (s *Shell) Running() bool {
	var has bool
	err := s.conn.BusObject().Call("org.freedesktop.DBus.NameHasOwner", 0, ShellBusName).Store(&has)
	return err == nil && has
}
