package llmserver

import "regexp"

// Cleanup output mostly copies its input, so n-gram speculative decoding
// drafts the next tokens from the prompt itself: about 1.45x faster on
// long Dictations, with no draft model and no memory across requests.
// size-n 3 matches short spans despite Cleanup's small edits.
var speculativeArgs = []string{"--spec-type", "ngram-simple", "--spec-ngram-simple-size-n", "3", "--spec-ngram-simple-size-m", "16"}

var specType = regexp.MustCompile(`(?m)^\s*--spec-type\b.*\bngram-simple\b`)

// SpeculativeArgs returns the speculative decoding flags when help, the
// output of llama-server --help, offers them, and nil otherwise: an
// unknown flag would stop the server from starting at all.
func SpeculativeArgs(help string) []string {
	if !specType.MatchString(help) {
		return nil
	}
	for _, f := range []string{"--spec-ngram-simple-size-n", "--spec-ngram-simple-size-m"} {
		if !HelpOffers(help, f) {
			return nil
		}
	}
	return append([]string(nil), speculativeArgs...)
}

// SpecArgs returns the speculative decoding flags the probed build supports.
func SpecArgs(p Probe) []string { return SpeculativeArgs(p.Help) }
