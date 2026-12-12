package eval

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/chirag3003/dictation/internal/cleanup"
)

// Case is one real Transcript with its expected output. Formatting, when
// set, is the expected text with Formatting on; otherwise Cleanup is.
// Style, when set, names the built-in Style the case runs through.
type Case struct {
	Name         string   `json:"name"`
	Transcript   string   `json:"transcript"`
	Cleanup      string   `json:"cleanup"`
	Formatting   string   `json:"formatting,omitempty"`
	Style        string   `json:"style,omitempty"`
	Language     string   `json:"language,omitempty"`
	Alternatives []string `json:"alternatives,omitempty"`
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
	// Divergence of final text from rules. With Guarded, count real fallbacks.
	MeanDivergence, MaxDivergence float64
	FellBack                      int
	P50, P95, Max                 time.Duration
	Fallbacks                     []string
	ByStyle                       map[string]Score
	Failures                      []string // names of wrong cases
}

type Score struct{ Correct, Cases int }

// Runner runs the test set against one model at a time.
type Runner struct {
	Threshold float64          // divergence guard threshold being evaluated
	Now       func() time.Time // nil means time.Now
	// Style returns the prompt options of a Case's Style; nil, or false,
	// skips Style cases.
	Style func(name string) (PromptOptions, bool)
	// Guarded returns final text and a nonempty reason on fallback.
	Guarded func(ctx context.Context, c Completer, rules, id string, o PromptOptions) (string, string, error)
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
	res := Result{Model: model, Cases: len(cases), ByStyle: make(map[string]Score)}
	var lat []time.Duration
	var divSum float64
	scored := 0
	for _, tc := range cases {
		rules := cleanup.RulesFor(tc.Transcript, tc.Language)
		id := tc.Style
		opts := PromptOptions{Formatting: true}
		if id == "" {
			id = "default"
		}
		if r.Style != nil || tc.Style != "" {
			ok := false
			if r.Style != nil {
				opts, ok = r.Style(id)
			}
			if !ok {
				res.Cases--
				continue
			}
			if tc.Formatting != "" {
				opts.Formatting = true
			}
		}
		score := res.ByStyle[id]
		score.Cases++
		res.ByStyle[id] = score
		start := now()
		var out string
		var err error
		if r.Guarded != nil {
			var reason string
			out, reason, err = r.Guarded(ctx, c, rules, id, opts)
			if reason != "" {
				res.FellBack++
				res.Fallbacks = append(res.Fallbacks, tc.Name+" ("+reason+")")
			}
		} else {
			out, err = c.Complete(ctx, PromptFor(rules, opts))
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
		if r.Guarded == nil && div > r.Threshold {
			res.FellBack++
		}
		got := normalize(out)
		if got == normalize(tc.Want()) || slices.ContainsFunc(tc.Alternatives, func(s string) bool { return normalize(s) == got }) {
			res.Correct++
			score.Correct++
			res.ByStyle[id] = score
		} else {
			res.Failures = append(res.Failures, fmt.Sprintf("%s: got %q, want %q", tc.Name, out, tc.Want()))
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
		res.P95 = lat[(95*len(lat)-1)/100]
	}
	return res
}
