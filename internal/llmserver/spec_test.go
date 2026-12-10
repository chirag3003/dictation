package llmserver

import (
	"slices"
	"testing"
)

func TestSpeculativeArgsUseNgramSimpleWhenTheBuildHasIt(t *testing.T) {
	help := `----- speculative params -----
--spec-type none,draft-simple,ngram-simple,ngram-mod
--spec-ngram-simple-size-n N            ngram size N for ngram-simple speculative decoding
--spec-ngram-simple-size-m N            ngram size M for ngram-simple speculative decoding`
	want := []string{"--spec-type", "ngram-simple", "--spec-ngram-simple-size-n", "3", "--spec-ngram-simple-size-m", "16"}
	if got := SpeculativeArgs(help); !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestSpeculativeArgsAreOffForBuildsWithoutThem(t *testing.T) {
	for _, help := range []string{
		"",
		"--draft-max N   number of tokens to draft",
		"--spec-type none,ngram-simple\n--spec-ngram-size-n N   the argument has been removed",
	} {
		if got := SpeculativeArgs(help); got != nil {
			t.Errorf("SpeculativeArgs(%q) = %q, want none", help, got)
		}
	}
}
