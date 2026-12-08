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
func Prompt(text string) string {
	var b strings.Builder
	b.WriteString("Clean up dictated text. Fix grammar, punctuation and capitalization and apply the speaker's self-corrections, but keep the speaker's own wording: never rephrase or add content. If the content is a list, format it as a list; otherwise leave the structure alone. Reply with the text only.\n\n")
	for _, e := range examples {
		b.WriteString("Input: " + e.in + "\nOutput: " + e.out + "\n\n")
	}
	b.WriteString("Input: " + text + "\nOutput:")
	return b.String()
}
