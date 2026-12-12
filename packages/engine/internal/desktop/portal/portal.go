// Package portal is the fallback desktop integration for when the GNOME
// extension is not running (ADR 0004): the hotkey comes from the
// GlobalShortcuts portal and Insertion pastes through the RemoteDesktop
// and Clipboard portals.
package portal

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	"github.com/godbus/dbus/v5"
)

const (
	busName = "org.freedesktop.portal.Desktop"
	objPath = dbus.ObjectPath("/org/freedesktop/portal/desktop")

	registryIface      = "org.freedesktop.host.portal.Registry"
	requestIface       = "org.freedesktop.portal.Request"
	sessionIface       = "org.freedesktop.portal.Session"
	shortcutsIface     = "org.freedesktop.portal.GlobalShortcuts"
	remoteDesktopIface = "org.freedesktop.portal.RemoteDesktop"
	clipboardIface     = "org.freedesktop.portal.Clipboard"
)

// requestTimeout bounds a portal request, which may wait on a user dialog.
const requestTimeout = 2 * time.Minute

// Register registers appID with the portal registry. A host (non-Flatpak)
// app must do so on its connection before any other portal call, or
// GlobalShortcuts refuses it. appID must match the basename of the app's
// .desktop file.
func Register(conn *dbus.Conn, appID string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return conn.Object(busName, objPath).
		CallWithContext(ctx, registryIface+".Register", 0, appID, map[string]dbus.Variant{}).Err
}

// requestPath is the object path the portal uses for a Request created by
// sender with handle_token token.
func requestPath(sender, token string) dbus.ObjectPath {
	s := strings.ReplaceAll(strings.TrimPrefix(sender, ":"), ".", "_")
	return dbus.ObjectPath(fmt.Sprintf("%s/request/%s/%s", objPath, s, token))
}

var tokenSeq atomic.Uint64

func newToken() string { return fmt.Sprintf("dictation%d", tokenSeq.Add(1)) }

// request calls a portal method that answers through a Request object and
// returns the Response results. opts is the method's trailing options
// argument; a handle_token is added to it.
func request(conn *dbus.Conn, method string, opts map[string]dbus.Variant, args ...any) (map[string]dbus.Variant, error) {
	token := newToken()
	if opts == nil {
		opts = map[string]dbus.Variant{}
	}
	opts["handle_token"] = dbus.MakeVariant(token)
	path := requestPath(conn.Names()[0], token)
	match := []dbus.MatchOption{dbus.WithMatchObjectPath(path), dbus.WithMatchInterface(requestIface), dbus.WithMatchMember("Response")}
	if err := conn.AddMatchSignal(match...); err != nil {
		return nil, err
	}
	defer conn.RemoveMatchSignal(match...)
	ch := make(chan *dbus.Signal, 4)
	conn.Signal(ch)
	defer conn.RemoveSignal(ch)

	call := conn.Object(busName, objPath).Call(method, 0, append(args, opts)...)
	if call.Err != nil {
		return nil, fmt.Errorf("%s: %w", method, call.Err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
	defer cancel()
	for {
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("%s: no response", method)
		case sig := <-ch:
			if sig.Path != path || sig.Name != requestIface+".Response" || len(sig.Body) < 2 {
				continue
			}
			code, _ := sig.Body[0].(uint32)
			results, _ := sig.Body[1].(map[string]dbus.Variant)
			switch code {
			case 0:
				return results, nil
			case 1:
				return nil, fmt.Errorf("%s: cancelled by the user", method)
			default:
				return nil, fmt.Errorf("%s: failed", method)
			}
		}
	}
}

// createSession creates a portal session on iface and returns its handle.
func createSession(conn *dbus.Conn, iface string) (dbus.ObjectPath, error) {
	res, err := request(conn, iface+".CreateSession", map[string]dbus.Variant{
		"session_handle_token": dbus.MakeVariant(newToken()),
	})
	if err != nil {
		return "", err
	}
	var h string
	if v, ok := res["session_handle"]; ok {
		switch x := v.Value().(type) {
		case string:
			h = x
		case dbus.ObjectPath:
			h = string(x)
		}
	}
	if h == "" {
		return "", fmt.Errorf("%s.CreateSession: no session handle", iface)
	}
	return dbus.ObjectPath(h), nil
}

func closeSession(conn *dbus.Conn, session dbus.ObjectPath) {
	conn.Object(busName, session).Call(sessionIface+".Close", 0)
}
