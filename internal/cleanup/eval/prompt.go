package eval

import "strings"

// examples are the few-shot pairs every model sees.
var examples = []struct{ in, out string }{
	{"So I was thinking we meet at 3. Actually 4.", "So I was thinking we meet at 4."},
	{"Me and him goes to the store tomorrow.", "He and I are going to the store tomorrow."},
	{"Things to pack tent sleeping bag and stove.", "Things to pack:\n- tent\n- sleeping bag\n- stove"},
}

// Prompt builds the few-shot Cleanup and Formatting prompt for text, the
// rules-only Cleanup of a Transcript.
func Prompt(text string) string { return PromptFor(text, true) }

// PromptFor builds the Cleanup prompt for text, asking for Formatting
// (conservatively: only lists) when formatting is set.
func PromptFor(text string, formatting bool) string {
	var b strings.Builder
	b.WriteString("Clean up dictated text. Fix grammar, punctuation and capitalization and apply the speaker's self-corrections, but keep the speaker's own wording: never rephrase or add content. ")
	if formatting {
		b.WriteString("If the content is clearly a list, format it as a list with one \"- \" item per line; otherwise leave the structure alone. ")
	} else {
		b.WriteString("Keep it as plain sentences on one line. ")
	}
	b.WriteString("Reply with the text only.\n\n")
	for _, e := range examples {
		if !formatting && strings.Contains(e.out, "\n") {
			continue
		}
		b.WriteString("Input: " + e.in + "\nOutput: " + e.out + "\n\n")
	}
	b.WriteString("Input: " + text + "\nOutput:")
	return b.String()
}
