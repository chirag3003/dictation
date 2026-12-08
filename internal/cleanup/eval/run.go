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
type Case struct {
	Name       string `json:"name"`
	Transcript string `json:"transcript"`
	Cleanup    string `json:"cleanup"`
	Formatting string `json:"formatting,omitempty"`
}

// Want is the output the model should produce for c.
func (c Case) Want() string {
	if c.Formatting != "" {
		return c.Formatting
	}
	return c.Cleanup
}

// Completer sends a prompt to a Cleanup LLM and returns its reply.
type Completer interface {
	Complete(ctx context.Context, prompt string) (string, error)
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
		start := now()
		out, err := c.Complete(ctx, Prompt(rules))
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
	if len(cases) > 0 {
		res.Accuracy = float64(res.Correct) / float64(len(cases))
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
