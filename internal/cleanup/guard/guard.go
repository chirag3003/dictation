// Package guard runs the optional LLM pass of Cleanup behind a divergence
// guard (issue #24): the model's output replaces the rules-only text only
// when it keeps the speaker's wording, adds no unspoken words beyond
// grammar fixes, and arrives before the context's deadline.
package guard

import (
	"context"
	"errors"
	"strings"
	"unicode"

	"github.com/chirag3003/dictation/internal/cleanup/eval"
	"github.com/chirag3003/dictation/internal/format"
)

// DefaultMaxDivergence is the share of words the model may change.
const DefaultMaxDivergence = 0.4

// Model replies to a Cleanup chat, e.g. eval.ServerCompleter.
type Model interface {
	Complete(ctx context.Context, msgs []eval.Message) (string, error)
}

// Verdict says why Clean returned what it did.
type Verdict int

const (
	Accepted   Verdict = iota // the LLM output is used
	Diverged                  // too many words changed
	AddedWords                // words that were not spoken
	Failed                    // error, empty output or deadline missed
)

func (v Verdict) String() string {
	return [...]string{"accepted", "diverged", "added words", "failed"}[v]
}

// Guard asks Model to clean up rules-only text and guards the answer.
type Guard struct {
	Model         Model
	MaxDivergence float64 // 0 means DefaultMaxDivergence
	// Formatting lets the model give structure such as a dash list;
	// without it the output is flattened to one line.
	Formatting bool
}

// Clean returns the LLM's Cleanup of rules, or rules itself when the guard
// rejects the output. It returns no later than ctx's deadline. The error
// says why the verdict is Failed (the model's error, ctx's error when the
// deadline passed first, or an empty answer) and is nil otherwise; the
// text is usable either way.
func (g Guard) Clean(ctx context.Context, rules string) (string, Verdict, error) {
	type answer struct {
		out string
		err error
	}
	ch := make(chan answer, 1)
	go func() {
		out, err := g.Model.Complete(ctx, eval.PromptFor(rules, g.Formatting))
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
	max := g.MaxDivergence
	if max == 0 {
		max = DefaultMaxDivergence
	}
	words := format.StripMarkers(out) // list markers are structure, not words
	if eval.Divergence(rules, words) > max {
		return rules, Diverged, nil
	}
	if added(rules, words) {
		return rules, AddedWords, nil
	}
	return out, Accepted, nil
}

// grammar words may be added by a grammar fix.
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

func norm(s string) []string {
	var out []string
	for _, w := range strings.Fields(s) {
		w = strings.ToLower(strings.TrimFunc(w, func(r rune) bool { return unicode.IsPunct(r) && r != '\'' }))
		w = strings.Trim(w, "'")
		if w != "" {
			out = append(out, w)
		}
	}
	return out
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

// added reports whether out has a word that is neither spoken (allowing a
// changed inflection, see related) nor a grammar word.
func added(rules, out string) bool {
	spoken := norm(rules)
	seen := map[string]bool{}
	for _, w := range spoken {
		seen[w] = true
	}
next:
	for _, w := range norm(out) {
		if seen[w] || grammar[w] {
			continue
		}
		for _, s := range spoken {
			if related(w, s) {
				continue next
			}
		}
		return true
	}
	return false
}
