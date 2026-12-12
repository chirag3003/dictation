package evdev

import (
	"bytes"
	"encoding/binary"
	"io"
	"testing"
)

type rec struct{ calls []string }

func (r *rec) HotkeyDown() error { r.calls = append(r.calls, "down"); return nil }
func (r *rec) HotkeyUp() error   { r.calls = append(r.calls, "up"); return nil }

func ev(typ, code uint16, value int32) []byte {
	var b bytes.Buffer
	binary.Write(&b, binary.LittleEndian, [2]int64{1, 2})
	binary.Write(&b, binary.LittleEndian, typ)
	binary.Write(&b, binary.LittleEndian, code)
	binary.Write(&b, binary.LittleEndian, value)
	return b.Bytes()
}

func TestRightCtrlPressRepeatRelease(t *testing.T) {
	r := &rec{}
	k := newKey(KeyRightCtrl, r)
	var in []byte
	in = append(in, ev(evKey, KeyRightCtrl, 1)...)
	in = append(in, ev(evKey, KeyRightCtrl, 2)...) // autorepeat
	in = append(in, ev(evKey, 30, 1)...)           // other key ignored
	in = append(in, ev(0, 0, 0)...)                // SYN
	in = append(in, ev(evKey, KeyRightCtrl, 0)...)
	if err := k.read(0, bytes.NewReader(in)); err != io.EOF {
		t.Fatalf("read: %v", err)
	}
	if got := r.calls; len(got) != 2 || got[0] != "down" || got[1] != "up" {
		t.Fatalf("calls = %v", got)
	}
}

func TestTwoKeyboardsAnyReleaseOrder(t *testing.T) {
	r := &rec{}
	k := newKey(KeyRightCtrl, r)
	k.feed(0, 1)
	k.feed(1, 1)
	k.feed(0, 0) // first keyboard released first: still held on the other
	if len(r.calls) != 1 {
		t.Fatalf("calls = %v", r.calls)
	}
	k.feed(1, 0)
	if len(r.calls) != 2 || r.calls[1] != "up" {
		t.Fatalf("calls = %v", r.calls)
	}
}

func TestDeviceGoneReleases(t *testing.T) {
	r := &rec{}
	k := newKey(KeyRightCtrl, r)
	k.feed(3, 1)
	k.drop(3)
	if len(r.calls) != 2 || r.calls[1] != "up" {
		t.Fatalf("calls = %v", r.calls)
	}
	k.drop(3)
	if len(r.calls) != 2 {
		t.Fatalf("drop twice: %v", r.calls)
	}
}
