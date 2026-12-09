package eval

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/chirag3003/dictation/internal/cleanup"
)

// Case is one real Transcript with its expected output. Formatting, when
// set, is the expected text with Formatting on; otherwise Cleanup is.
// Style, when set, names the built-in Style the case runs through.
type Case struct {
	Name       string `json:"name"`
	Transcript string `json:"transcript"`
	Cleanup    string `json:"cleanup"`
	Formatting string `json:"formatting,omitempty"`
	Style      string `json:"style,omitempty"`
}

// Want is the output the model should produce for c.
func (c Case) Want() string {
	if c.Formatting != "" {
		return c.Formatting
	}
	return c.Cleanup
}

// Completer sends a chat to a Cleanup LLM and returns its reply.
type Completer interface {
	Complete(ctx context.Context, msgs []Message) (string, error)
}

// Result scores one model over the test set.
type Result struct {
	Model          string
	Cases, Correct int
	Errors         int // failed completions; counted as wrong
	Accuracy       float64
	// Divergence of the model output from the rules-only text; FellBack
	// counts outputs the divergence guard would reject at Threshold.
	MeanDivergence, MaxDivergence float64
	FellBack                      int
	P50, Max                      time.Duration
	Failures                      []string // names of wrong cases
}

// Runner runs the test set against one model at a time.
type Runner struct {
	Threshold float64          // divergence guard threshold being evaluated
	Now       func() time.Time // nil means time.Now
	// Style returns the prompt options of a Case's Style; nil, or false,
	// skips Style cases.
	Style func(name string) (PromptOptions, bool)
	// Guarded runs a Style case through the divergence guard, returning
	// what would be inserted; nil scores the raw model output.
	Guarded func(ctx context.Context, c Completer, rules string, o PromptOptions) (string, error)
}

func normalize(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	for i, l := range lines {
		lines[i] = strings.Join(strings.Fields(l), " ")
	}
	return strings.Join(lines, "\n")
}

// Run scores model on cases.
func (r Runner) Run(ctx context.Context, model string, c Completer, cases []Case) Result {
	now := r.Now
	if now == nil {
		now = time.Now
	}
	res := Result{Model: model, Cases: len(cases)}
	var lat []time.Duration
	var divSum float64
	scored := 0
	for _, tc := range cases {
		rules := cleanup.Rules(tc.Transcript)
		msgs := Prompt(rules)
		var opts PromptOptions
		if tc.Style != "" {
			ok := false
			if r.Style != nil {
				opts, ok = r.Style(tc.Style)
			}
			if !ok {
				res.Cases--
				continue
			}
			msgs = PromptFor(rules, opts)
		}
		start := now()
		var out string
		var err error
		if tc.Style != "" && r.Guarded != nil {
			out, err = r.Guarded(ctx, c, rules, opts)
		} else {
			out, err = c.Complete(ctx, msgs)
		}
		d := now().Sub(start)
		lat = append(lat, d)
		res.Max = max(res.Max, d)
		if err != nil {
			res.Errors++
			res.Failures = append(res.Failures, tc.Name+" (error: "+err.Error()+")")
			continue
		}
		div := Divergence(rules, out)
		divSum += div
		scored++
		res.MaxDivergence = max(res.MaxDivergence, div)
		if div > r.Threshold {
			res.FellBack++
		}
		if normalize(out) == normalize(tc.Want()) {
			res.Correct++
		} else {
			res.Failures = append(res.Failures, tc.Name)
		}
	}
	if res.Cases > 0 {
		res.Accuracy = float64(res.Correct) / float64(res.Cases)
	}
	if scored > 0 {
		res.MeanDivergence = divSum / float64(scored)
	}
	if len(lat) > 0 {
		slices.Sort(lat)
		res.P50 = lat[(len(lat)-1)/2]
	}
	return res
}
