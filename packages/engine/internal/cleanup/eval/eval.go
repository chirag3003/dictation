// Package eval scores Cleanup LLMs against a test set of real Transcripts
// with expected Cleanup and Formatting output (issue #23). Its report picks
// the default Cleanup model and the divergence threshold.
package eval

import (
	"slices"
	"strings"
	"unicode"
)

// words splits s into case- and punctuation-insensitive words, so
// Divergence measures changed wording rather than punctuation fixes.
func words(s string) []string {
	var out []string
	for _, w := range strings.Fields(s) {
		w = strings.ToLower(strings.TrimFunc(w, unicode.IsPunct))
		if w != "" {
			out = append(out, w)
		}
	}
	return out
}

// grammar words are the ones a grammar fix may add, drop or swap.
var grammar = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`a an the and or but to of in on at for with by from
		is are was were be been being am do does did doesn't don't didn't isn't aren't wasn't
		weren't has have had hasn't haven't will would shall should can could may might must
		i me my we us our you your he him his she her it its they them their that which who
		this these those not no so as if then than there here i'm it's that's`) {
		grammar[w] = true
	}
}

// related reports whether a and b look like inflections of one word: they
// share a prefix as long as the shorter word, up to 4 letters, and the
// shorter word has at least 2 ("goes"/"go", "running"/"run").
func related(a, b string) bool {
	x, y := []rune(a), []rune(b)
	n := min(len(x), len(y))
	if n < 2 {
		return false
	}
	need := min(4, n)
	for i := range need {
		if x[i] != y[i] {
			return false
		}
	}
	return true
}

// grammarEdit is what a grammar-level edit costs in Divergence, against 1
// for a changed content word. Half rather than nothing: a typical grammar
// fix (a few edits) stays well under the guard's threshold even in a short
// sentence, but a sentence whose function words are all swapped ("I do
// not." → "You did.") still diverges.
const grammarEdit = 0.5

// substitution is the cost of replacing spoken word a with b: a grammar
// edit when b is an inflection of a or both are grammar words.
func substitution(a, b string) float64 {
	switch {
	case a == b:
		return 0
	case related(a, b) || grammar[a] && grammar[b]:
		return grammarEdit
	}
	return 1
}

// indel is the cost of adding or dropping w.
func indel(w string) float64 {
	if grammar[w] {
		return grammarEdit
	}
	return 1
}

// Divergence is the word-level edit distance between a and b divided by the
// word count of a (the reference). Grammar-level edits (an inflection
// change, a grammar word added, dropped or swapped for another) cost
// grammarEdit; any other changed word costs 1. 0 means the same wording.
func Divergence(a, b string) float64 {
	x, y := words(a), words(b)
	if slices.Equal(x, y) {
		return 0
	}
	if len(x) == 0 {
		if len(y) == 0 {
			return 0
		}
		return 1
	}
	prev := make([]float64, len(y)+1)
	for j := 1; j <= len(y); j++ {
		prev[j] = prev[j-1] + indel(y[j-1])
	}
	cur := make([]float64, len(y)+1)
	for i := 1; i <= len(x); i++ {
		cur[0] = prev[0] + indel(x[i-1])
		for j := 1; j <= len(y); j++ {
			cur[j] = min(prev[j-1]+substitution(x[i-1], y[j-1]),
				prev[j]+indel(x[i-1]), cur[j-1]+indel(y[j-1]))
		}
		prev, cur = cur, prev
	}
	return prev[len(y)] / float64(len(x))
}

// AddsWords reports whether out has a word that is neither spoken (allowing
// a changed inflection, see related) nor a grammar word.
func AddsWords(spoken, out string) bool {
	said := words(spoken)
	seen := map[string]bool{}
	for _, w := range said {
		seen[w] = true
	}
next:
	for _, w := range words(out) {
		if seen[w] || grammar[w] {
			continue
		}
		for _, s := range said {
			if related(w, s) {
				continue next
			}
		}
		return true
	}
	return false
}
