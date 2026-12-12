package eval_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/chirag3003/dictation/internal/cleanup/eval"
)

func TestDivergenceIsWordEditDistanceOverLength(t *testing.T) {
	cases := []struct {
		a, b string
		want float64
	}{
		{"send it to Bob.", "Send it to Bob", 0},
		{"one two three four", "one two three five", 0.25},
		{"one two", "", 1},
	}
	for _, c := range cases {
		if got := eval.Divergence(c.a, c.b); got != c.want {
			t.Errorf("Divergence(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

func TestDivergenceCountsGrammarEditsAtHalfAWord(t *testing.T) {
	cases := []struct {
		a, b string
		want float64
	}{
		// has→have (inflection), +and, is→are (grammar words): 3 × ½ of 7.
		{"I has two cats they is black.", "I have two cats, and they are black.", 1.5 / 7},
		{"we went to the store", "we went to store", 0.5 / 5},         // grammar word dropped
		{"we went to the store", "we went to the shop", 1.0 / 5},      // content word swapped
		{"we went to the store", "we went to the big store", 1.0 / 5}, // content word added
		{"he is here", "she was here", 1.0 / 3},                       // two grammar swaps
	}
	for _, c := range cases {
		if got := eval.Divergence(c.a, c.b); got != c.want {
			t.Errorf("Divergence(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

type stub struct {
	out   map[string]string
	clock *time.Time
}

// Complete answers the text in the last user turn.
func (s stub) Complete(_ context.Context, msgs []eval.Message) (string, error) {
	*s.clock = s.clock.Add(100 * time.Millisecond)
	if out, ok := s.out[msgs[len(msgs)-1].Content]; ok {
		return out, nil
	}
	return "", errors.New("no answer")
}

func TestRunScoresAccuracyDivergenceAndLatency(t *testing.T) {
	cases := []eval.Case{
		{Name: "exact", Transcript: "um send it to bob", Cleanup: "Send it to bob."},
		{Name: "rephrased", Transcript: "call me tomorrow", Cleanup: "Call me tomorrow."},
		{Name: "list", Transcript: "buy eggs milk", Cleanup: "Buy eggs, milk.", Formatting: "Buy:\n- eggs\n- milk"},
		{Name: "error", Transcript: "nothing here", Cleanup: "Nothing here."},
	}
	now := time.Unix(0, 0)
	s := stub{clock: &now, out: map[string]string{
		"Send it to bob.":   "Send it to bob.",
		"Call me tomorrow.": "Phone me later today.",
		"Buy eggs milk.":    "Buy:\n- eggs\n- milk",
	}}
	r := eval.Runner{Now: func() time.Time { return now }, Threshold: 0.5}
	got := r.Run(context.Background(), "m1", s, cases)

	if got.Model != "m1" || got.Cases != 4 || got.Correct != 2 || got.Errors != 1 {
		t.Fatalf("got %+v", got)
	}
	if got.Accuracy != 0.5 {
		t.Errorf("Accuracy = %v, want 0.5", got.Accuracy)
	}
	// "call me tomorrow" -> "phone me later today": 3 of 3 words changed.
	if got.FellBack != 1 {
		t.Errorf("FellBack = %d, want 1 (only the rephrased case passes 0.5)", got.FellBack)
	}
	if got.MaxDivergence != 1 {
		t.Errorf("MaxDivergence = %v, want 1", got.MaxDivergence)
	}
	if got.P50 != 100*time.Millisecond {
		t.Errorf("P50 = %v, want 100ms", got.P50)
	}
}

func TestRunScoresActualFallbackAndLanguage(t *testing.T) {
	r := eval.Runner{
		Style: func(id string) (eval.PromptOptions, bool) { return eval.PromptOptions{}, id == "default" },
		Guarded: func(_ context.Context, _ eval.Completer, rules, id string, o eval.PromptOptions) (string, string, error) {
			if !o.Formatting || id != "default" || rules != "um livro" {
				t.Fatalf("unexpected input: %q %s %+v", rules, id, o)
			}
			return rules, "translated", nil
		},
	}
	got := r.Run(context.Background(), "test", nil, []eval.Case{{Name: "portuguese", Language: "pt", Transcript: "um livro", Formatting: "um livro"}})
	if got.Correct != 1 || got.FellBack != 1 || got.ByStyle["default"].Correct != 1 || got.Fallbacks[0] != "portuguese (translated)" {
		t.Fatal(got)
	}
}
