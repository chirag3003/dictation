// Package eval scores Cleanup LLMs against a test set of real Transcripts
// with expected Cleanup and Formatting output (issue #23). Its report picks
// the default Cleanup model and the divergence threshold.
package eval

import (
	"strings"
	"unicode"
)

// words splits s into case- and punctuation-insensitive words, so
// Divergence measures changed wording rather than grammar fixes.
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

// Divergence is the word-level edit distance between a and b divided by the
// word count of a (the reference). 0 means the same wording.
func Divergence(a, b string) float64 {
	x, y := words(a), words(b)
	if len(x) == 0 {
		if len(y) == 0 {
			return 0
		}
		return 1
	}
	prev := make([]int, len(y)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(x); i++ {
		cur := make([]int, len(y)+1)
		cur[0] = i
		for j := 1; j <= len(y); j++ {
			sub := prev[j-1]
			if x[i-1] != y[j-1] {
				sub++
			}
			cur[j] = min(sub, prev[j]+1, cur[j-1]+1)
		}
		prev = cur
	}
	return float64(prev[len(y)]) / float64(len(x))
}
