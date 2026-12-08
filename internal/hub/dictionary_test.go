package hub

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/godbus/dbus/v5"

	"github.com/chirag3003/dictation/internal/dbusapi"
	"github.com/chirag3003/dictation/internal/dictionary"
)

type fakeDictService struct {
	reloads int
	err     error
}

func (f *fakeDictService) ReloadDictionary() error { f.reloads++; return f.err }

func newDict(t *testing.T, svc DictionaryService) (*Dictionary, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "dictionary.txt")
	return NewDictionary(path, svc), path
}

func TestDictionaryEmpty(t *testing.T) {
	d, _ := newDict(t, &fakeDictService{})
	es, err := d.List()
	if err != nil || es == nil || len(es) != 0 {
		t.Fatalf("List = %v, %v; want empty non-nil", es, err)
	}
}

func TestDictionaryAddEditRemoveReloads(t *testing.T) {
	svc := &fakeDictService{}
	d, path := newDict(t, svc)
	if r, err := d.Add("Kubernetes", 2.5); err != nil || !r.Applied {
		t.Fatalf("Add = %+v, %v", r, err)
	}
	if _, err := d.Add("wails", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Edit("wails", "Wails", 1.5); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Edit("Kubernetes", "k8s", 0); err != nil {
		t.Fatal(err)
	}
	es, err := dictionary.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	want := []dictionary.Entry{{Phrase: "Wails", Boost: 1.5}, {Phrase: "k8s"}}
	if len(es) != 2 || es[0] != want[0] || es[1] != want[1] {
		t.Fatalf("file has %+v, want %+v", es, want)
	}
	if _, err := d.Remove("k8s"); err != nil {
		t.Fatal(err)
	}
	got, _ := d.List()
	if len(got) != 1 || got[0] != (DictEntry{Phrase: "Wails", Boost: 1.5}) {
		t.Fatalf("List = %+v", got)
	}
	if svc.reloads != 5 {
		t.Fatalf("reloads = %d, want 5", svc.reloads)
	}
}

func TestDictionaryRejectsBadEntries(t *testing.T) {
	svc := &fakeDictService{}
	d, _ := newDict(t, svc)
	if _, err := d.Add("a:b", 0); err == nil {
		t.Fatal("Add with ':' succeeded")
	}
	if _, err := d.Add("x", -1); err == nil {
		t.Fatal("negative boost accepted")
	}
	if _, err := d.Remove("missing"); !errors.Is(err, dictionary.ErrNotFound) {
		t.Fatalf("Remove missing = %v", err)
	}
	d.Add("keep", 0)
	if _, err := d.Edit("keep", "bad#", 0); err == nil {
		t.Fatal("Edit to a bad phrase succeeded")
	}
	if es, _ := d.List(); len(es) != 1 || es[0].Phrase != "keep" {
		t.Fatalf("failed Edit lost the entry: %+v", es)
	}
	if svc.reloads != 1 {
		t.Fatalf("reloads = %d, want 1", svc.reloads)
	}
}

func TestDictionarySavesWhenServiceDown(t *testing.T) {
	for name, svc := range map[string]DictionaryService{
		"no bus": nil,
		"down":   &fakeDictService{err: dbus.Error{Name: "org.freedesktop.DBus.Error.ServiceUnknown"}},
		"busy":   &fakeDictService{err: dbusapi.ErrBusy},
	} {
		d, path := newDict(t, svc)
		r, err := d.Add("Hub", 0)
		if err != nil || r.Applied || r.Note == "" {
			t.Fatalf("%s: Add = %+v, %v", name, r, err)
		}
		if es, _ := dictionary.Load(path); len(es) != 1 {
			t.Fatalf("%s: not saved", name)
		}
	}
	d, _ := newDict(t, &fakeDictService{err: errors.New("boom")})
	if _, err := d.Add("x", 0); err == nil {
		t.Fatal("reload failure not reported")
	}
}
