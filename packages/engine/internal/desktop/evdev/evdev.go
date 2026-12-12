// Package evdev implements Right Ctrl mode: the hotkey read straight from
// keyboard input devices (/dev/input/event*), so a lone modifier can be
// the hotkey. Reading those devices needs membership of the input group
// (see packaging/udev), which lets any program the user runs read every
// keystroke; that is why the mode is opt-in.
package evdev

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
)

// KeyRightCtrl is the Linux key code of Right Ctrl.
const KeyRightCtrl = 97

const (
	evKey     = 1
	eventSize = 24 // struct input_event on 64-bit Linux
)

// Hotkey receives the press and release of the key; the service decides
// between a tap (Hands-free) and a hold (Hold-to-talk).
type Hotkey interface {
	HotkeyDown() error
	HotkeyUp() error
}

// key merges one key's state over every device: it is down while held on
// any of them, so releases may come in any order.
type key struct {
	code uint16
	h    Hotkey
	mu   sync.Mutex
	held map[int]bool
	err  func(error)
}

func newKey(code uint16, h Hotkey) *key {
	return &key{code: code, h: h, held: map[int]bool{}, err: func(error) {}}
}

// feed applies one event value (1 press, 0 release, 2 autorepeat) from dev.
func (k *key) feed(dev int, value int32) {
	k.mu.Lock()
	defer k.mu.Unlock()
	was := len(k.held) > 0
	switch value {
	case 1:
		k.held[dev] = true
	case 0:
		delete(k.held, dev)
	default:
		return
	}
	k.edge(was)
}

// drop forgets dev, as if released, when it goes away.
func (k *key) drop(dev int) {
	k.mu.Lock()
	defer k.mu.Unlock()
	was := len(k.held) > 0
	delete(k.held, dev)
	k.edge(was)
}

func (k *key) edge(was bool) {
	now := len(k.held) > 0
	var err error
	switch {
	case now && !was:
		err = k.h.HotkeyDown()
	case was && !now:
		err = k.h.HotkeyUp()
	}
	if err != nil {
		k.err(err)
	}
}

// read feeds events from one device until r fails.
func (k *key) read(dev int, r io.Reader) error {
	buf := make([]byte, eventSize*64)
	for {
		n, err := io.ReadAtLeast(r, buf[:eventSize], eventSize)
		if err == nil && n%eventSize != 0 {
			var m int
			m, err = io.ReadFull(r, buf[n:n+eventSize-n%eventSize])
			n += m
		}
		for off := 0; off+eventSize <= n; off += eventSize {
			e := buf[off+16 : off+eventSize]
			typ := binary.NativeEndian.Uint16(e[0:])
			code := binary.NativeEndian.Uint16(e[2:])
			value := int32(binary.NativeEndian.Uint32(e[4:]))
			if typ == evKey && code == k.code {
				k.feed(dev, value)
			}
		}
		if err != nil {
			return err
		}
	}
}

// Watcher reads Right Ctrl from every input device it could open.
type Watcher struct {
	files []*os.File
	wg    sync.WaitGroup
}

// Watch opens /dev/input/event* and forwards Right Ctrl to h. Devices
// plugged in later are not picked up until Watch is called again. onErr
// gets hotkey errors and devices that stop reading.
func Watch(h Hotkey, onErr func(error)) (*Watcher, error) {
	paths, _ := filepath.Glob("/dev/input/event*")
	k := newKey(KeyRightCtrl, h)
	k.err = onErr
	w := &Watcher{}
	denied := false
	for _, p := range paths {
		f, err := os.Open(p)
		if errors.Is(err, fs.ErrPermission) {
			denied = true
			continue
		}
		if err != nil {
			continue
		}
		w.files = append(w.files, f)
	}
	if len(w.files) == 0 {
		if denied {
			return nil, errors.New("no permission to read /dev/input/event*: add yourself to the input group (see packaging/udev) and log in again")
		}
		return nil, errors.New("no input devices found")
	}
	for i, f := range w.files {
		w.wg.Add(1)
		go func() {
			defer w.wg.Done()
			err := k.read(i, f)
			k.drop(i)
			if !errors.Is(err, os.ErrClosed) && !errors.Is(err, io.EOF) {
				onErr(fmt.Errorf("%s: %w", f.Name(), err))
			}
		}()
	}
	return w, nil
}

// Close stops reading input devices and waits for the readers to end.
func (w *Watcher) Close() error {
	for _, f := range w.files {
		f.Close()
	}
	w.wg.Wait()
	return nil
}
