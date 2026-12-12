// Package guard runs the optional LLM pass of Cleanup behind a divergence
// guard (issue #24): the model's output replaces the rules-only text only
// when it keeps the speaker's wording, adds no unspoken words beyond
// grammar fixes, and arrives before the context's deadline. With Rewrites
// the wording checks give way to a length bound. Both paths check facts.
package guard

import (
	"context"
	"errors"
	"slices"
	"strings"
	"unicode"

	"github.com/chirag3003/dictation/internal/cleanup/eval"
	"github.com/chirag3003/dictation/internal/format"
)

// DefaultMaxDivergence is the share of words the model may change, a
// grammar-level edit counting as half a word (see eval.Divergence).
const DefaultMaxDivergence = 0.4

// Model replies to a Cleanup chat, e.g. eval.ServerCompleter.
type Model interface {
	Complete(ctx context.Context, msgs []eval.Message) (string, error)
}

// Verdict says why Clean returned what it did.
type Verdict int

const (
	Accepted     Verdict = iota // the LLM output is used
	Diverged                    // too many words changed
	AddedWords                  // words that were not spoken
	Failed                      // error, empty output or deadline missed
	TooLong                     // with Rewrites: far longer than what was said
	Translated                  // the output is in another script than the input
	ChangedFacts                // changed a number, negation or constraint
)

func (v Verdict) String() string {
	return [...]string{"accepted", "diverged", "added words", "failed", "too long", "translated", "changed facts"}[v]
}

// Guard asks Model to clean up rules-only text and guards the answer.
type Guard struct {
	Model         Model
	MaxDivergence float64 // 0 means DefaultMaxDivergence
	// Formatting lets the model give structure such as a dash list;
	// without it the output is flattened to one line.
	Formatting bool
	// Rewrites lets the model restructure sentences for grammar and
	// clarity. Its output is then not held to the speaker's wording, only
	// to a length bound that catches answers and rambling (see maxWords).
	Rewrites bool
}

// Clean returns the LLM's Cleanup of rules, or rules itself when the guard
// rejects the output. It returns no later than ctx's deadline. The error
// says why the verdict is Failed (the model's error, ctx's error when the
// deadline passed first, or an empty answer) and is nil otherwise; the
// text is usable either way.
func (g Guard) Clean(ctx context.Context, rules string) (string, Verdict, error) {
	return g.CleanWith(ctx, rules, eval.PromptOptions{Formatting: g.Formatting, Rewrites: g.Rewrites})
}

// CleanWith is Clean with a Style's prompt options, whose Formatting and
// Rewrites switches stand in for the Guard's own.
func (g Guard) CleanWith(ctx context.Context, rules string, o eval.PromptOptions) (string, Verdict, error) {
	g.Formatting, g.Rewrites = o.Formatting, o.Rewrites
	input := rules
	if o.Technical {
		input = technical(input)
	}
	type answer struct {
		out string
		err error
	}
	ch := make(chan answer, 1)
	msgs := eval.PromptFor(input, o)
	go func() {
		out, err := g.Model.Complete(ctx, msgs)
		ch <- answer{out, err}
	}()
	var a answer
	select {
	case a = <-ch:
	case <-ctx.Done():
		return rules, Failed, ctx.Err()
	}
	if a.err != nil {
		return rules, Failed, a.err
	}
	out := strings.TrimSpace(a.out)
	if !g.Formatting {
		out = format.Flatten(out)
	}
	if out == "" {
		return rules, Failed, errors.New("empty answer")
	}
	if translated(rules, out) {
		return rules, Translated, nil
	}
	words := format.StripMarkers(out) // list markers are structure, not words
	// An explicit restart is not a negation of the corrected clause.
	if !strings.Contains(strings.ToLower(words), "wait") && !strings.Contains(input, " no wait time") {
		input = strings.ReplaceAll(input, " no wait ", " ")
	}
	if o.Technical && !slices.Equal(identifiers(input), identifiers(words)) {
		return rules, ChangedFacts, nil
	}
	if repeatedBlock(input, words) || copiedExample(input, out, msgs) {
		return rules, AddedWords, nil
	}
	if !o.Technical {
		// Accept exact symbolic conversions outside Coding agent without
		// proactively converting prose that mentions a symbol.
		if joined := technical(input); joined != input && strings.EqualFold(joined, words) {
			input = joined
		}
		input, words = numeric(input), numeric(words)
	}
	if g.Rewrites {
		if len(strings.Fields(words)) > maxWords(rules) {
			return rules, TooLong, nil
		}
		if changedFacts(input, words) {
			return rules, ChangedFacts, nil
		}
		return out, Accepted, nil
	}
	max := g.MaxDivergence
	if max == 0 {
		max = DefaultMaxDivergence
	}
	if eval.Divergence(input, words) > max {
		return rules, Diverged, nil
	}
	if eval.AddsWords(input, words) {
		return rules, AddedWords, nil
	}
	if changedFacts(input, words) {
		return rules, ChangedFacts, nil
	}
	return out, Accepted, nil
}

// maxWords is the longest a Rewrites answer may be: twice what was said
// plus some slack for short Dictations. A restructured sentence stays near
// its length; an answer or a ramble does not.
func maxWords(rules string) int { return 2*len(strings.Fields(rules)) + 10 }

// translated reports whether out is mostly in another script than in, the
// cheap signal that the model translated the Dictation (e.g. Hindi to
// English). Translation between languages of one script is not caught here;
// the wording checks and the prompt cover that.
func translated(in, out string) bool {
	a, b := dominantScript(in), dominantScript(out)
	return a != nil && b != nil && a != b
}

func dominantScript(s string) *unicode.RangeTable {
	scripts := []*unicode.RangeTable{unicode.Latin, unicode.Cyrillic, unicode.Greek, unicode.Arabic,
		unicode.Hebrew, unicode.Devanagari, unicode.Bengali, unicode.Tamil, unicode.Thai,
		unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul}
	counts := make([]int, len(scripts))
	for _, r := range s {
		for i, t := range scripts {
			if unicode.Is(t, r) {
				counts[i]++
				break
			}
		}
	}
	best := -1
	for i, c := range counts {
		if c > 0 && (best < 0 || c > counts[best]) {
			best = i
		}
	}
	if best < 0 {
		return nil
	}
	return scripts[best]
}
