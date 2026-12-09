package eval

import "strings"

// Message is one chat turn sent to a Cleanup LLM.
type Message struct {
	Role    string `json:"role"` // "system", "user" or "assistant"
	Content string `json:"content"`
}

// examples are the few-shot turns every model sees, in order. The grammar
// ones keep the speaker's words, so the divergence guard accepts them too.
var examples = []struct{ in, out string }{
	{"So I was thinking we meet at 3. Actually 4.", "So I was thinking we meet at 4."},
	{"She don't know where they was going.", "She doesn't know where they were going."},
	{"I has three dog and he like to run.", "I have three dogs and he likes to run."},
	{"Things to pack tent sleeping bag and stove.", "Things to pack:\n- tent\n- sleeping bag\n- stove"},
	{"Can you send me the report by Friday?", "Can you send me the report by Friday?"},
}

// Prompt builds the Cleanup and Formatting prompt for text, the rules-only
// Cleanup of a Transcript.
func Prompt(text string) []Message { return PromptFor(text, true) }

// PromptFor builds the Cleanup chat for text: a system message, few-shot
// user/assistant turns, then text alone as the last user turn. Everything
// before that turn depends only on formatting, so llama-server can reuse
// its cached prefix across Dictations. With formatting set it asks for
// Formatting (conservatively: only lists).
func PromptFor(text string, formatting bool) []Message {
	sys := "You correct dictated text. Fix every grammar mistake: subject-verb agreement, verb tense, plurals, articles, pronoun case. Also fix punctuation and capitalization, and apply the speaker's self-corrections. Otherwise keep the speaker's words and word order; never rephrase, summarize, answer or add content. "
	if formatting {
		sys += "If the content is clearly a list, format it with one \"- \" item per line; otherwise keep it as sentences. "
	} else {
		sys += "Keep it as plain sentences on one line. "
	}
	sys += "Reply with the corrected text only."
	msgs := []Message{{Role: "system", Content: sys}}
	for _, e := range examples {
		if !formatting && strings.Contains(e.out, "\n") {
			continue
		}
		msgs = append(msgs, Message{Role: "user", Content: e.in}, Message{Role: "assistant", Content: e.out})
	}
	return append(msgs, Message{Role: "user", Content: text})
}
