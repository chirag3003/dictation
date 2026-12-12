package portal

import (
	"errors"
	"reflect"
	"testing"
)

type fakeClip struct {
	log  *[]string
	text string
	has  bool
}

func (c *fakeClip) ReadText() (string, bool, error) {
	*c.log = append(*c.log, "read")
	return c.text, c.has, nil
}
func (c *fakeClip) WriteText(s string) error {
	*c.log = append(*c.log, "write "+s)
	c.text, c.has = s, true
	return nil
}

type fakeKeys struct {
	log *[]string
	err error
}

func (k *fakeKeys) Paste() error { *k.log = append(*k.log, "paste"); return k.err }

func TestPasteRestoresClipboard(t *testing.T) {
	var log []string
	p := &Paster{Clipboard: &fakeClip{log: &log, text: "old", has: true}, Keys: &fakeKeys{log: &log}}
	if err := p.Insert("hello"); err != nil {
		t.Fatal(err)
	}
	want := []string{"read", "write hello", "paste", "write old"}
	if !reflect.DeepEqual(log, want) {
		t.Fatalf("got %v, want %v", log, want)
	}
}

func TestPasteRestoresEvenWhenPasteFails(t *testing.T) {
	var log []string
	p := &Paster{Clipboard: &fakeClip{log: &log, text: "old", has: true}, Keys: &fakeKeys{log: &log, err: errors.New("x")}}
	if err := p.Insert("hello"); err == nil {
		t.Fatal("want error")
	}
	if log[len(log)-1] != "write old" {
		t.Fatalf("clipboard not restored: %v", log)
	}
}

func TestPasteLeavesEmptyClipboardAlone(t *testing.T) {
	var log []string
	p := &Paster{Clipboard: &fakeClip{log: &log}, Keys: &fakeKeys{log: &log}}
	p.Insert("hi")
	want := []string{"read", "write hi", "paste"}
	if !reflect.DeepEqual(log, want) {
		t.Fatalf("got %v, want %v", log, want)
	}
}
