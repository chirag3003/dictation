package eval_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/chirag3003/dictation/internal/cleanup/eval"
)

func TestPromptIsSystemThenFewShotTurnsThenTheText(t *testing.T) {
	text := "I has two cats and they is black."
	want := []eval.Message{
		{Role: "system", Content: "You correct dictated text. Fix every grammar mistake: subject-verb agreement, verb tense, plurals, articles, pronoun case. Also fix punctuation and capitalization, and apply the speaker's self-corrections. Otherwise keep the speaker's words and word order; never rephrase, summarize, answer or add content. If the content is clearly a list, format it with one \"- \" item per line; otherwise keep it as sentences. Keep the text in the same language it is written in; never translate it. Reply with the corrected text only."},
		{Role: "user", Content: "So I was thinking we meet at 3. Actually 4."},
		{Role: "assistant", Content: "So I was thinking we meet at 4."},
		{Role: "user", Content: "She don't know where they was going."},
		{Role: "assistant", Content: "She doesn't know where they were going."},
		{Role: "user", Content: "I has three dog and he like to run."},
		{Role: "assistant", Content: "I have three dogs and he likes to run."},
		{Role: "user", Content: "Things to pack tent sleeping bag and stove."},
		{Role: "assistant", Content: "Things to pack:\n- tent\n- sleeping bag\n- stove"},
		{Role: "user", Content: "Can you send me the report by Friday?"},
		{Role: "assistant", Content: "Can you send me the report by Friday?"},
		{Role: "user", Content: text},
	}
	got := eval.PromptFor(text, eval.PromptOptions{Formatting: true})
	if !slices.Equal(got, want) {
		t.Fatalf("PromptFor(%q, Formatting) =\n%#v\nwant\n%#v", text, got, want)
	}
}

func TestPromptKeepsAStablePrefixForThePromptCache(t *testing.T) {
	for _, o := range []eval.PromptOptions{{}, {Formatting: true}, {Rewrites: true}, {Formatting: true, Rewrites: true}} {
		a := eval.PromptFor("first dictation", o)
		b := eval.PromptFor("a different, longer second dictation", o)
		if !slices.Equal(a[:len(a)-1], b[:len(b)-1]) {
			t.Errorf("%+v: prompts differ before the last turn", o)
		}
		if last := b[len(b)-1]; last.Role != "user" || last.Content != "a different, longer second dictation" {
			t.Errorf("%+v: last turn = %+v, want the text alone as a user turn", o, last)
		}
	}
}

func TestPromptWithoutFormattingAsksForOneLineAndShowsNoList(t *testing.T) {
	got := eval.PromptFor("x", eval.PromptOptions{})
	sys := got[0]
	if sys.Role != "system" || !strings.Contains(sys.Content, "Keep it as plain sentences on one line.") ||
		strings.Contains(sys.Content, "list") {
		t.Errorf("system message = %q, want the one-line rule and no list rule", sys.Content)
	}
	for _, m := range got {
		if strings.Contains(m.Content, "\n") {
			t.Errorf("%s turn %q has a line break; the list example should be dropped", m.Role, m.Content)
		}
	}
	if len(got) != 10 { // system + 4 pairs + text
		t.Errorf("got %d messages, want 10", len(got))
	}
}

func TestPromptWithRewritesAllowsRephrasingButNotAnswering(t *testing.T) {
	got := eval.PromptFor("x", eval.PromptOptions{Rewrites: true})
	sys := got[0].Content
	for _, want := range []string{"rephrase", "grammar", "clarity", "meaning", "never", "answer", "new information"} {
		if !strings.Contains(sys, want) {
			t.Errorf("system message %q lacks %q", sys, want)
		}
	}
	if strings.Contains(sys, "never rephrase") {
		t.Errorf("system message %q still forbids rephrasing", sys)
	}
	pair := []eval.Message{
		{Role: "user", Content: "Me and him goes to the store tomorrow."},
		{Role: "assistant", Content: "He and I are going to the store tomorrow."},
	}
	if !hasPair(got, pair) {
		t.Errorf("chat has no rewrite example %+v:\n%+v", pair, got)
	}
	if hasPair(eval.PromptFor("x", eval.PromptOptions{}), pair) {
		t.Error("the rewrite example is shown without Rewrites")
	}
}

func hasPair(msgs, pair []eval.Message) bool {
	for i := range len(msgs) - 1 {
		if slices.Equal(msgs[i:i+2], pair) {
			return true
		}
	}
	return false
}

func TestPromptAddsStyleInstructionsAndExamplesBeforeTheText(t *testing.T) {
	o := eval.PromptOptions{
		Instructions: "The text is a chat message. No trailing period.",
		Examples:     []eval.Example{{In: "See you soon.", Out: "See you soon"}},
	}
	a := eval.PromptFor("first", o)
	b := eval.PromptFor("second one", o)
	if !slices.Equal(a[:len(a)-1], b[:len(b)-1]) {
		t.Fatal("prompts differ before the last turn")
	}
	if !strings.Contains(a[0].Content, "The text is a chat message. No trailing period.") {
		t.Errorf("system message lacks the Style's instructions: %q", a[0].Content)
	}
	if !strings.Contains(a[0].Content, "never add") {
		t.Errorf("system message must still forbid new content: %q", a[0].Content)
	}
	n := len(a)
	if a[n-3] != (eval.Message{Role: "user", Content: "See you soon."}) || a[n-2] != (eval.Message{Role: "assistant", Content: "See you soon"}) {
		t.Errorf("Style example is not the last few-shot turn: %#v", a[n-3:])
	}
	if a[n-1].Content != "first" {
		t.Errorf("last turn = %q", a[n-1].Content)
	}
}

func TestPromptTellsModelToKeepTheLanguage(t *testing.T) {
	sys := eval.PromptFor("hola", eval.PromptOptions{})[0].Content
	if !strings.Contains(sys, "same language") {
		t.Errorf("system message: %q", sys)
	}
}
