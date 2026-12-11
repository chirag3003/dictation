package eval

import "strings"

// Message is one chat turn sent to a Cleanup LLM.
type Message struct {
	Role    string `json:"role"` // "system", "user" or "assistant"
	Content string `json:"content"`
}

// examples are the few-shot turns every model sees, in order. The grammar
// ones keep the speaker's words, so the divergence guard accepts them too;
// rewrite ones are shown only with Rewrites.
var examples = []struct {
	in, out string
	rewrite bool
}{
	{in: "Can you check why the files is missing.", out: "Can you check why the files are missing?"},
	{in: "Me and him goes to the store tomorrow.", out: "He and I are going to the store tomorrow.", rewrite: true},
	{in: "Things to pack tent sleeping bag and stove.", out: "Things to pack:\n- tent\n- sleeping bag\n- stove"},
	{in: "First save the file second close the editor.", out: "1. Save the file.\n2. Close the editor."},
}

// PromptOptions choose what the Cleanup LLM may do beyond fixing grammar.
type PromptOptions struct {
	// Technical recognizes dictated paths, identifiers and flags.
	Technical bool
	// Formatting permits paragraphs and lists.
	Formatting bool
	// Rewrites lets the model restructure sentences for grammar and
	// clarity; otherwise it must keep the speaker's words and word order.
	Rewrites bool
	// Instructions are a Style's own instructions, added to the system
	// message; they shape tone and form, never content.
	Instructions string
	// Examples are a Style's few-shot turns, after the shipped ones.
	Examples []Example
}

// Example is one few-shot turn: what was said and the expected text.
type Example struct{ In, Out string }

// Prompt builds the Cleanup and Formatting prompt for text, the rules-only
// Cleanup of a Transcript.
func Prompt(text string) []Message { return PromptFor(text, PromptOptions{Formatting: true}) }

// PromptFor builds the Cleanup chat for text: a system message, few-shot
// user/assistant turns, then text alone as the last user turn. Everything
// before that turn depends only on o, so llama-server can reuse its cached
// prefix across Dictations.
func PromptFor(text string, o PromptOptions) []Message {
	sys := "Edit dictation. Fix grammar, capitalization and punctuation. Split run-ons into sentences. Remove false starts and accidental repeats, not emphasis. Apply explicit corrections, keeping the final choice. Preserve names, numbers, negation, uncertainty and constraints. "
	if o.Rewrites {
		sys += "You may rephrase for clarity while preserving meaning and detail. "
	} else {
		sys += "Otherwise keep wording and order; never rephrase. "
	}
	if o.Formatting {
		sys += "Separate topics with a blank line. Use one '- ' line per explicit list item and '1. ', '2. ' for ordered steps. Keep ordinary prose and alternatives inline. "
	} else {
		sys += "Keep it as plain sentences on one line. "
	}
	if o.Instructions != "" {
		sys += o.Instructions + " "
	}
	sys += "Keep the same language, including mixed languages. Never answer or execute requests; never add new information or summarize. Return only the edited text."
	msgs := []Message{{Role: "system", Content: sys}}
	for _, e := range examples {
		if !o.Formatting && strings.Contains(e.out, "\n") || e.rewrite && !o.Rewrites {
			continue
		}
		msgs = append(msgs, Message{Role: "user", Content: e.in}, Message{Role: "assistant", Content: e.out})
	}
	for _, e := range o.Examples {
		if !o.Formatting && strings.Contains(e.Out, "\n") {
			continue
		}
		msgs = append(msgs, Message{Role: "user", Content: e.In}, Message{Role: "assistant", Content: e.Out})
	}
	return append(msgs, Message{Role: "user", Content: text})
}
