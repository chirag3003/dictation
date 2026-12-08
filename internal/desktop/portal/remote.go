package portal

import (
	"context"
	"fmt"
	"io"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
)

// Keysyms for the paste chord. Shift+Insert pastes the clipboard in GUI
// apps and terminals alike, which matters since without the extension we
// cannot tell which app has focus.
const (
	keysymShiftL = 0xffe1
	keysymInsert = 0xff63
)

const (
	deviceKeyboard      = 1
	persistUntilRevoked = 2
	textMIME            = "text/plain;charset=utf-8"
)

var textMIMEs = []string{textMIME, "text/plain", "UTF8_STRING", "STRING", "TEXT"}

// transferTimeout bounds reading or writing clipboard contents.
const transferTimeout = 2 * time.Second

// Remote is a RemoteDesktop session with clipboard access. It implements
// Clipboard and Keys for a Paster. While it is open GNOME shows the
// screen-sharing indicator.
type Remote struct {
	conn    *dbus.Conn
	session dbus.ObjectPath
	ch      chan *dbus.Signal
	stop    chan struct{}
	done    chan struct{}

	mu        sync.Mutex
	text      string   // served while we own the selection
	owned     bool     // the session owns the selection
	ownerMIME []string // MIME types of the current selection
}

// OpenRemote starts a RemoteDesktop session for the keyboard with
// clipboard access. With a token stored in tokens it restores the earlier
// permission without a prompt; otherwise GNOME asks once. The new token is
// saved for next time.
func OpenRemote(conn *dbus.Conn, tokens TokenFile) (*Remote, error) {
	session, err := createSession(conn, remoteDesktopIface)
	if err != nil {
		return nil, err
	}
	r := &Remote{conn: conn, session: session, ch: make(chan *dbus.Signal, 16),
		stop: make(chan struct{}), done: make(chan struct{})}
	if err := r.start(tokens); err != nil {
		closeSession(conn, session)
		return nil, err
	}
	return r, nil
}

func (r *Remote) start(tokens TokenFile) error {
	opts := map[string]dbus.Variant{
		"types":        dbus.MakeVariant(uint32(deviceKeyboard)),
		"persist_mode": dbus.MakeVariant(uint32(persistUntilRevoked)),
	}
	if t := tokens.Load(); t != "" {
		opts["restore_token"] = dbus.MakeVariant(t)
	}
	if _, err := request(r.conn, remoteDesktopIface+".SelectDevices", opts, r.session); err != nil {
		return err
	}
	if err := r.conn.Object(busName, objPath).Call(clipboardIface+".RequestClipboard", 0,
		r.session, map[string]dbus.Variant{}).Err; err != nil {
		return fmt.Errorf("RequestClipboard: %w", err)
	}
	if err := r.conn.AddMatchSignal(dbus.WithMatchInterface(clipboardIface)); err != nil {
		return err
	}
	r.conn.Signal(r.ch)
	go r.loop()
	res, err := request(r.conn, remoteDesktopIface+".Start", nil, r.session, "")
	if err != nil {
		r.stopLoop()
		return err
	}
	if v, ok := res["restore_token"]; ok {
		if t, _ := v.Value().(string); t != "" {
			if err := tokens.Save(t); err != nil {
				r.stopLoop()
				return fmt.Errorf("saving restore token: %w", err)
			}
		}
	}
	if v, ok := res["clipboard_enabled"]; ok {
		if on, _ := v.Value().(bool); !on {
			r.stopLoop()
			return fmt.Errorf("clipboard access was not granted")
		}
	}
	return nil
}

func (r *Remote) loop() {
	defer close(r.done)
	for {
		var sig *dbus.Signal
		select {
		case <-r.stop:
			return
		case sig = <-r.ch:
		}
		if len(sig.Body) < 2 {
			continue
		}
		if p, _ := sig.Body[0].(dbus.ObjectPath); p != r.session {
			continue
		}
		switch sig.Name {
		case clipboardIface + ".SelectionOwnerChanged":
			opts, _ := sig.Body[1].(map[string]dbus.Variant)
			var mimes []string
			if v, ok := opts["mime_types"]; ok {
				mimes, _ = v.Value().([]string)
			}
			owned := false
			if v, ok := opts["session_is_owner"]; ok {
				owned, _ = v.Value().(bool)
			}
			r.mu.Lock()
			r.ownerMIME, r.owned = mimes, owned
			r.mu.Unlock()
		case clipboardIface + ".SelectionTransfer":
			if len(sig.Body) < 3 {
				continue
			}
			serial, _ := sig.Body[2].(uint32)
			go r.serve(serial)
		}
	}
}

// serve writes our text to a client pasting it.
func (r *Remote) serve(serial uint32) {
	r.mu.Lock()
	text := r.text
	r.mu.Unlock()
	obj := r.conn.Object(busName, objPath)
	var fd dbus.UnixFD
	err := obj.Call(clipboardIface+".SelectionWrite", 0, r.session, serial).Store(&fd)
	ok := false
	if err == nil {
		f := os.NewFile(uintptr(fd), "selection")
		f.SetWriteDeadline(time.Now().Add(transferTimeout))
		_, err = io.WriteString(f, text)
		ok = err == nil
		f.Close()
	}
	obj.Call(clipboardIface+".SelectionWriteDone", 0, r.session, serial, ok)
}

// ReadText returns the clipboard's text, if it holds any.
func (r *Remote) ReadText() (string, bool, error) {
	r.mu.Lock()
	owned, text := r.owned, r.text
	mime := ""
	for _, m := range textMIMEs {
		if slices.Contains(r.ownerMIME, m) {
			mime = m
			break
		}
	}
	r.mu.Unlock()
	if owned {
		return text, true, nil
	}
	if mime == "" {
		return "", false, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), transferTimeout)
	defer cancel()
	var fd dbus.UnixFD
	if err := r.conn.Object(busName, objPath).CallWithContext(ctx, clipboardIface+".SelectionRead", 0,
		r.session, mime).Store(&fd); err != nil {
		return "", false, err
	}
	f := os.NewFile(uintptr(fd), "selection")
	defer f.Close()
	f.SetReadDeadline(time.Now().Add(transferTimeout))
	b, err := io.ReadAll(f)
	if err != nil {
		return "", false, err
	}
	return string(b), true, nil
}

// WriteText makes the session own the clipboard, serving text.
func (r *Remote) WriteText(text string) error {
	r.mu.Lock()
	r.text = text
	r.mu.Unlock()
	return r.conn.Object(busName, objPath).Call(clipboardIface+".SetSelection", 0, r.session,
		map[string]dbus.Variant{"mime_types": dbus.MakeVariant(textMIMEs)}).Err
}

// Paste sends Shift+Insert.
func (r *Remote) Paste() error {
	for _, k := range []struct {
		sym   int32
		state uint32
	}{{keysymShiftL, 1}, {keysymInsert, 1}, {keysymInsert, 0}, {keysymShiftL, 0}} {
		if err := r.keysym(k.sym, k.state); err != nil {
			// Do not leave Shift (or Insert) held down in the session.
			r.keysym(keysymInsert, 0)
			r.keysym(keysymShiftL, 0)
			return fmt.Errorf("NotifyKeyboardKeysym: %w", err)
		}
	}
	return nil
}

func (r *Remote) keysym(sym int32, state uint32) error {
	return r.conn.Object(busName, objPath).Call(remoteDesktopIface+".NotifyKeyboardKeysym", 0,
		r.session, map[string]dbus.Variant{}, sym, state).Err
}

func (r *Remote) stopLoop() {
	r.conn.RemoveSignal(r.ch)
	r.conn.RemoveMatchSignal(dbus.WithMatchInterface(clipboardIface))
	close(r.stop)
	<-r.done
}

// Close ends the session.
func (r *Remote) Close() {
	r.stopLoop()
	closeSession(r.conn, r.session)
}
