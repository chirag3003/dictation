package stt

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHotwordsBuf(t *testing.T) {
	tokens := filepath.Join(t.TempDir(), "tokens.txt")
	os.WriteFile(tokens, []byte("<unk> 0\n▁K 1\nub 2\ner 3\nnetes 4\n▁sh 5\nerpa 6\n▁ 7\nx 8\n"), 0o600)
	buf, skipped, err := hotwordsBuf(tokens, []Hotword{
		{Phrase: "Kubernetes", Boost: 2.5},
		{Phrase: "sherpa"},
		{Phrase: "Kub sherpa"},
		{Phrase: "zz"}, // not tokenizable
	})
	if err != nil {
		t.Fatal(err)
	}
	want := "▁K ub er netes :2.5\n▁sh erpa\n▁K ub ▁sh erpa\n"
	if buf != want {
		t.Fatalf("buf = %q, want %q", buf, want)
	}
	if len(skipped) != 1 || skipped[0] != "zz" {
		t.Fatalf("skipped = %v", skipped)
	}
}
