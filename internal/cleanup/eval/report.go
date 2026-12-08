package eval

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// Report renders results as a Markdown table ranked by accuracy, then
// latency. The default pick is the fastest model reaching minAccuracy;
// when none does, the report says to fine-tune.
func Report(results []Result, threshold, minAccuracy float64) string {
	rs := slices.Clone(results)
	slices.SortStableFunc(rs, func(a, b Result) int {
		if a.Accuracy != b.Accuracy {
			if a.Accuracy > b.Accuracy {
				return -1
			}
			return 1
		}
		return int(a.P50 - b.P50)
	})
	var b strings.Builder
	fmt.Fprintf(&b, "# Cleanup evaluation\n\nDivergence guard threshold: %.2f\n\n", threshold)
	b.WriteString("| Model | Correct | Mean divergence | Max divergence | Over threshold | p50 latency |\n")
	b.WriteString("|---|---|---|---|---|---|\n")
	var pick *Result
	for i, r := range rs {
		fmt.Fprintf(&b, "| %s | %d/%d (%.0f%%) | %.2f | %.2f | %d | %s |\n",
			r.Model, r.Correct, r.Cases, r.Accuracy*100, r.MeanDivergence, r.MaxDivergence, r.FellBack, r.P50.Round(time.Millisecond))
		if r.Accuracy >= minAccuracy && (pick == nil || r.P50 < pick.P50) {
			pick = &rs[i]
		}
	}
	b.WriteString("\n")
	if pick != nil {
		fmt.Fprintf(&b, "Default pick: %s (fastest at or above %.0f%% accuracy)\n", pick.Model, minAccuracy*100)
	} else {
		fmt.Fprintf(&b, "No model reaches %.0f%% accuracy: consider fine-tuning.\n", minAccuracy*100)
	}
	var fails []string
	for _, r := range rs {
		if len(r.Failures) > 0 {
			fails = append(fails, fmt.Sprintf("- %s: %s", r.Model, strings.Join(r.Failures, ", ")))
		}
	}
	if len(fails) > 0 {
		b.WriteString("\n## Failed cases\n\n" + strings.Join(fails, "\n") + "\n")
	}
	return b.String()
}
