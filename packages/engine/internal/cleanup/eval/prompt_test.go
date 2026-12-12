package eval_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/chirag3003/dictation/internal/cleanup/eval"
)

func TestPromptIsSystemThenFewShotTurnsThenTheText(t *testing.T) {
	text := "I has two cats and they is black."
	got := eval.PromptFor(text, eval.PromptOptions{Formatting: true})
	if got[0].Role != "system" || got[len(got)-1] != (eval.Message{Role: "user", Content: text}) {
		t.Fatal(got)
	}
	var bullets, steps bool
	for i := 1; i < len(got)-1; i += 2 {
		if got[i].Role != "user" || got[i+1].Role != "assistant" {
			t.Fatal(got)
		}
		bullets = bullets || strings.Contains(got[i+1].Content, "\n- ")
		steps = steps || strings.Contains(got[i+1].Content, "\n2. ")
	}
	if !bullets || !steps {
		t.Fatal("missing example of bullets or ordered steps")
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
	got := eval.PromptFor("x", eval.PromptOptions{Examples: []eval.Example{{In: "one two", Out: "one\ntwo"}}})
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
