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
	{in: "So I was thinking we meet at 3. Actually 4.", out: "So I was thinking we meet at 4."},
	{in: "She don't know where they was going.", out: "She doesn't know where they were going."},
	{in: "I has three dog and he like to run.", out: "I have three dogs and he likes to run."},
	{in: "Me and him goes to the store tomorrow.", out: "He and I are going to the store tomorrow.", rewrite: true},
	{in: "Things to pack tent sleeping bag and stove.", out: "Things to pack:\n- tent\n- sleeping bag\n- stove"},
	{in: "Can you send me the report by Friday?", out: "Can you send me the report by Friday?"},
}

// PromptOptions choose what the Cleanup LLM may do beyond fixing grammar.
type PromptOptions struct {
	// Formatting asks for Formatting (conservatively: only lists).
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
	sys := "You correct dictated text. Fix every grammar mistake: subject-verb agreement, verb tense, plurals, articles, pronoun case. Also fix punctuation and capitalization, and apply the speaker's self-corrections. "
	if o.Rewrites {
		sys += "You may rephrase and restructure sentences for correct grammar and clarity, but keep the meaning and all of the content; never summarize, answer the text, or add new information. "
	} else {
		sys += "Otherwise keep the speaker's words and word order; never rephrase, summarize, answer or add content. "
	}
	if o.Formatting {
		sys += "If the content is clearly a list, format it with one \"- \" item per line; otherwise keep it as sentences. "
	} else {
		sys += "Keep it as plain sentences on one line. "
	}
	if o.Instructions != "" {
		sys += "Also follow these instructions for this app, which shape tone and form only; never add hooks, hashtags, emoji or anything else that was not said: " + o.Instructions + " "
	}
	sys += "Keep the text in the same language it is written in; never translate it. Reply with the corrected text only."
	msgs := []Message{{Role: "system", Content: sys}}
	for _, e := range examples {
		if !o.Formatting && strings.Contains(e.out, "\n") || e.rewrite && !o.Rewrites {
			continue
		}
		msgs = append(msgs, Message{Role: "user", Content: e.in}, Message{Role: "assistant", Content: e.out})
	}
	for _, e := range o.Examples {
		msgs = append(msgs, Message{Role: "user", Content: e.In}, Message{Role: "assistant", Content: e.Out})
	}
	return append(msgs, Message{Role: "user", Content: text})
}
