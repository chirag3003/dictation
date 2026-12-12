package dictionary_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/chirag3003/dictation/internal/dictionary"
)

func TestAddListRemove(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "dictionary.txt")
	if es, err := dictionary.Load(path); err != nil || len(es) != 0 {
		t.Fatalf("Load missing = %v, %v", es, err)
	}
	if err := dictionary.Add(path, dictionary.Entry{Phrase: "  Kubernetes  "}); err != nil {
		t.Fatal(err)
	}
	if err := dictionary.Add(path, dictionary.Entry{Phrase: "sherpa onnx", Boost: 2.5}); err != nil {
		t.Fatal(err)
	}
	// Adding again replaces, case-insensitively.
	if err := dictionary.Add(path, dictionary.Entry{Phrase: "kubernetes", Boost: 3}); err != nil {
		t.Fatal(err)
	}
	es, err := dictionary.Load(path)
	want := []dictionary.Entry{{Phrase: "kubernetes", Boost: 3}, {Phrase: "sherpa onnx", Boost: 2.5}}
	if err != nil || len(es) != 2 || es[0] != want[0] || es[1] != want[1] {
		t.Fatalf("Load = %+v, %v", es, err)
	}
	if err := dictionary.Remove(path, "SHERPA ONNX"); err != nil {
		t.Fatal(err)
	}
	if err := dictionary.Remove(path, "nope"); !errors.Is(err, dictionary.ErrNotFound) {
		t.Fatalf("Remove missing = %v", err)
	}
	es, _ = dictionary.Load(path)
	if len(es) != 1 || es[0].Phrase != "kubernetes" {
		t.Fatalf("after Remove = %+v", es)
	}
}

func TestAddRejectsBadEntries(t *testing.T) {
	path := filepath.Join(t.TempDir(), "d.txt")
	for _, e := range []dictionary.Entry{{Phrase: " "}, {Phrase: "a\nb"}, {Phrase: "x", Boost: -1}, {Phrase: "a :b"}} {
		if err := dictionary.Add(path, e); err == nil {
			t.Errorf("Add(%+v) succeeded", e)
		}
	}
}

func TestLoadParsesFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "d.txt")
	os.WriteFile(path, []byte("# comment\n\nGNOME Shell :1.5\nWispr\n"), 0o600)
	es, err := dictionary.Load(path)
	if err != nil || len(es) != 2 || es[0] != (dictionary.Entry{Phrase: "GNOME Shell", Boost: 1.5}) || es[1] != (dictionary.Entry{Phrase: "Wispr"}) {
		t.Fatalf("Load = %+v, %v", es, err)
	}
	os.WriteFile(path, []byte("bad :x\n"), 0o600)
	if _, err := dictionary.Load(path); err == nil {
		t.Fatal("bad boost parsed")
	}
}
