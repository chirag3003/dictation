package guard_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/chirag3003/dictation/internal/cleanup/eval"
	"github.com/chirag3003/dictation/internal/cleanup/guard"
	"github.com/chirag3003/dictation/internal/style"
)

func TestShippedExamplesSurviveCleanup(t *testing.T) {
	for _, st := range style.Builtins() {
		for _, e := range st.Examples {
			g := guard.Guard{Model: fixedModel(e.Expected)}
			out, v, err := g.CleanWith(context.Background(), e.Spoken, st.PromptOptions())
			if err != nil || v != guard.Accepted || st.Layout(out) != e.Expected {
				t.Errorf("%s: %q -> %q (%v, %v); want %q", st.ID, e.Spoken, st.Layout(out), v, err, e.Expected)
			}
		}
	}
}

func TestProtectMeaning(t *testing.T) {
	for _, pair := range [][2]string{
		{"I don't want to release today.", "I want to release today."},
		{"We have 12345 requests.", "We have 12346 requests."},
		{"We might finish early.", "We finish early."},
		{"Change only the first file.", "Change the first file."},
		{"Choose tea or coffee.", "Choose tea and coffee."},
		{"Run git status --short.", "Run git status short."},
		{"Call getUser before returning.", "Call getuser before returning."},
	} {
		for _, rewrite := range []bool{false, true} {
			g := guard.Guard{Model: fixedModel(pair[1])}
			out, v, _ := g.CleanWith(context.Background(), pair[0], eval.PromptOptions{Technical: true, Rewrites: rewrite})
			if out != pair[0] || v == guard.Accepted {
				t.Errorf("%q accepted as %q", pair[0], out)
			}
		}
	}
}

func TestComparisonKeepsMeaningfulDetails(t *testing.T) {
	for _, tc := range []struct {
		in, out string
		accept  bool
	}{
		{"Read two pages.", "Read 2 pages.", true},
		{"Read two pages.", "Read 3 pages.", false},
		{"Say \"thank you\" in French.", "Thank you.\n\nSay \"thank you\" in French.", false},
		{"Do not change it.", "Don't change it.", true},
	} {
		g := guard.Guard{Model: fixedModel(tc.out), Formatting: true}
		_, v, _ := g.Clean(context.Background(), tc.in)
		if (v == guard.Accepted) != tc.accept {
			t.Errorf("%q -> %q: %v", tc.in, tc.out, v)
		}
	}
}

func TestRewriteRejectsCopiedExample(t *testing.T) {
	o := eval.PromptOptions{Rewrites: true, Formatting: true, Examples: []eval.Example{{In: "This is new.", Out: "This is new."}}}
	const in = "Non ho ancora deciso."
	for _, answer := range []string{"This is new.\n\n" + in, "This is new."} {
		g := guard.Guard{Model: fixedModel(answer)}
		if out, v, _ := g.CleanWith(context.Background(), in, o); out != in || v != guard.AddedWords {
			t.Fatalf("%s: %s", v, out)
		}
	}
}

type stub struct {
	out   string
	delay time.Duration
}

func (s stub) Complete(ctx context.Context, _ []eval.Message) (string, error) {
	select {
	case <-time.After(s.delay):
		return s.out, nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

func TestClean(t *testing.T) {
	const rules = "Me and him goes to the store tomorrow."
	cases := []struct {
		name, in, out, want string
		verdict             guard.Verdict
	}{
		{"grammar fix accepted", "She don't like it.", "She doesn't like it.", "She doesn't like it.", guard.Accepted},
		{"agreement fix accepted", "I has two cats and they is black.",
			"I have two cats and they are black.", "I have two cats and they are black.", guard.Accepted},
		{"list formatting accepted", "Things to pack tent sleeping bag and stove.",
			"Things to pack:\n- tent\n- sleeping bag\n- stove", "Things to pack:\n- tent\n- sleeping bag\n- stove", guard.Accepted},
		{"rephrase rejected", rules, "Tomorrow we shall visit a shop together.", rules, guard.Diverged},
		{"answer rejected", rules, "Me and him goes to the store tomorrow. Have a great trip!", rules, guard.AddedWords},
		{"answer to a question rejected", "What time does the meeting start?",
			"The meeting starts at 3 PM.", "What time does the meeting start?", guard.Diverged},
		{"added words rejected", rules, "Me and him goes to the big grocery store tomorrow.", rules, guard.AddedWords},
		{"numbered list accepted", "Steps open the lid add water then stir.",
			"Steps:\n1. Open the lid.\n2. Add water.\n3. Then stir.", "Steps:\n1. Open the lid.\n2. Add water.\n3. Then stir.", guard.Accepted},
		{"inflection fix accepted", rules, "Me and him go to the store tomorrow.", "Me and him go to the store tomorrow.", guard.Accepted},
		{"invented word rejected", "We went to the store.", "We went to the grocery store.", "We went to the store.", guard.AddedWords},
		{"empty output rejected", rules, "  ", rules, guard.Failed},
		// Short sentences: three grammar fixes in seven words.
		{"grammar fixes in a short sentence accepted", "I has two cats they is black.",
			"I have two cats, and they are black.", "I have two cats, and they are black.", guard.Accepted},
		{"short rephrase rejected", "Let's meet at the office tomorrow.",
			"We could get together at the workplace the next day.", "Let's meet at the office tomorrow.", guard.Diverged},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, v, err := guard.Guard{Model: stub{out: c.out}, Formatting: true}.Clean(context.Background(), c.in)
			if got != c.want || v != c.verdict {
				t.Fatalf("Clean = %q, %v; want %q, %v", got, v, c.want, c.verdict)
			}
			if (err != nil) != (v == guard.Failed) {
				t.Fatalf("err = %v with verdict %v; want an error exactly when Failed", err, v)
			}
		})
	}
}

// The few-shot answers must be ones the guard accepts, or they teach the
// model fixes that are thrown away.
func TestCleanAcceptsEveryFewShotAnswer(t *testing.T) {
	for _, rewrites := range []bool{false, true} {
		msgs := eval.PromptFor("x", eval.PromptOptions{Formatting: true, Rewrites: rewrites})
		for i := 1; i+1 < len(msgs)-1; i += 2 {
			in, out := msgs[i].Content, msgs[i+1].Content
			g := guard.Guard{Model: stub{out: out}, Formatting: true, Rewrites: rewrites}
			got, v, err := g.Clean(context.Background(), in)
			if got != out || v != guard.Accepted {
				t.Errorf("rewrites %v: Clean(%q) with answer %q = %q, %v, %v; want it accepted", rewrites, in, out, got, v, err)
			}
		}
	}
}

func TestCleanFallsBackAtDeadline(t *testing.T) {
	g := guard.Guard{Model: stub{out: "Hello there.", delay: time.Second}}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	t0 := time.Now()
	got, v, err := g.Clean(ctx, "Hello there.")
	if got != "Hello there." || v != guard.Failed {
		t.Fatalf("Clean = %q, %v", got, v)
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want the missed deadline", err)
	}
	if d := time.Since(t0); d > 200*time.Millisecond {
		t.Fatalf("waited %v past the deadline", d)
	}
}

type errModel struct{}

func (errModel) Complete(context.Context, []eval.Message) (string, error) {
	return "", errors.New("down")
}

func TestCleanFallsBackOnError(t *testing.T) {
	got, v, err := guard.Guard{Model: errModel{}}.Clean(context.Background(), "Hi.")
	if got != "Hi." || v != guard.Failed {
		t.Fatalf("Clean = %q, %v", got, v)
	}
	if err == nil || !strings.Contains(err.Error(), "down") {
		t.Fatalf("err = %v, want the model's error", err)
	}
}

type recorder struct {
	out  string
	msgs *[]eval.Message
}

func (r recorder) Complete(_ context.Context, msgs []eval.Message) (string, error) {
	*r.msgs = msgs
	return r.out, nil
}

// hasList reports whether any turn shows or asks for a dash list.
func hasList(msgs []eval.Message) bool {
	for _, m := range msgs {
		if strings.Contains(m.Content, "\n- ") || strings.Contains(m.Content, "list") {
			return true
		}
	}
	return false
}

func TestCleanSendsTheTextAsTheLastUserTurn(t *testing.T) {
	var msgs []eval.Message
	const rules = "I has two cats and they is black."
	guard.Guard{Model: recorder{out: rules, msgs: &msgs}, Formatting: true}.Clean(context.Background(), rules)
	if len(msgs) < 2 || msgs[0].Role != "system" {
		t.Fatalf("chat = %+v, want a system message first", msgs)
	}
	if last := msgs[len(msgs)-1]; last != (eval.Message{Role: "user", Content: rules}) {
		t.Fatalf("last turn = %+v, want the text alone as a user turn", last)
	}
}

func TestCleanWithoutFormattingGivesOneLine(t *testing.T) {
	var msgs []eval.Message
	g := guard.Guard{Model: recorder{out: "Things to pack:\n- tent\n- stove", msgs: &msgs}}
	got, v, _ := g.Clean(context.Background(), "Things to pack tent and stove.")
	if got != "Things to pack: tent, stove" || v != guard.Accepted {
		t.Fatalf("Clean = %q, %v", got, v)
	}
	if hasList(msgs) {
		t.Fatalf("chat asks for Formatting:\n%+v", msgs)
	}
	guard.Guard{Model: recorder{out: "x", msgs: &msgs}, Formatting: true}.Clean(context.Background(), "x")
	if !hasList(msgs) {
		t.Fatalf("Formatting chat has no list example:\n%+v", msgs)
	}
}

func TestCleanWithRewritesAcceptsRestructuringButNotRambling(t *testing.T) {
	const rules = "Let's meet at the office tomorrow." // 6 words: at most 22 back
	cases := []struct {
		name, out, want string
		verdict         guard.Verdict
	}{
		{"rephrase accepted", "We could get together at the workplace the next day.",
			"We could get together at the workplace the next day.", guard.Accepted},
		{"22 words accepted", strings.Repeat("word ", 21) + "end.", strings.Repeat("word ", 21) + "end.", guard.Accepted},
		{"23 words rejected", strings.Repeat("word ", 22) + "end.", rules, guard.TooLong},
		{"empty output rejected", " ", rules, guard.Failed},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, v, err := guard.Guard{Model: stub{out: c.out}, Rewrites: true}.Clean(context.Background(), rules)
			if got != c.want || v != c.verdict {
				t.Fatalf("Clean = %q, %v; want %q, %v", got, v, c.want, c.verdict)
			}
			if (err != nil) != (v == guard.Failed) {
				t.Fatalf("err = %v with verdict %v; want an error exactly when Failed", err, v)
			}
		})
	}
}

func TestCleanWithRewritesStillFallsBackOnFailure(t *testing.T) {
	if got, v, err := (guard.Guard{Model: errModel{}, Rewrites: true}).Clean(context.Background(), "Hi."); got != "Hi." || v != guard.Failed || err == nil {
		t.Fatalf("model error: Clean = %q, %v, %v", got, v, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	g := guard.Guard{Model: stub{out: "Hello there.", delay: time.Second}, Rewrites: true}
	if got, v, err := g.Clean(ctx, "Hi."); got != "Hi." || v != guard.Failed || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("deadline: Clean = %q, %v, %v", got, v, err)
	}
}

func TestCleanWithRewritesSendsTheRewritesPrompt(t *testing.T) {
	for _, rewrites := range []bool{false, true} {
		var msgs []eval.Message
		guard.Guard{Model: styleRecorder{out: "x", msgs: &msgs}, Rewrites: rewrites}.Clean(context.Background(), "x")
		if forbids := strings.Contains(msgs[0].Content, "never rephrase"); forbids == rewrites {
			t.Errorf("rewrites %v: system message %q", rewrites, msgs[0].Content)
		}
	}
}

type styleRecorder struct {
	out  string
	msgs *[]eval.Message
}

func (r styleRecorder) Complete(_ context.Context, msgs []eval.Message) (string, error) {
	*r.msgs = msgs
	return r.out, nil
}

func TestCleanWithFollowsTheStylesRewriteSwitchAndInstructions(t *testing.T) {
	const rules = "Me and him goes to the store tomorrow."
	const rephrased = "Tomorrow he and I are going to the store."
	var seen []eval.Message
	g := guard.Guard{Model: styleRecorder{rephrased, &seen}}
	style := eval.PromptOptions{Instructions: "Keep it casual.", Examples: []eval.Example{{In: "a", Out: "b"}}}

	if out, v, _ := g.CleanWith(context.Background(), rules, style); v != guard.Diverged || out != rules {
		t.Errorf("without may rewrite: %q, %v; want the rules text, diverged", out, v)
	}
	if !strings.Contains(seen[0].Content, "Keep it casual.") || seen[len(seen)-2].Content != "b" {
		t.Errorf("the model did not get the Style's prompt: %#v", seen)
	}
	style.Rewrites = true
	if out, v, _ := g.CleanWith(context.Background(), rules, style); v != guard.Accepted || out != rephrased {
		t.Errorf("with may rewrite: %q, %v; want the rephrasing accepted", out, v)
	}
}

type fixedModel string

func (m fixedModel) Complete(context.Context, []eval.Message) (string, error) { return string(m), nil }

func TestTranslationIsRejectedWhateverTheStyle(t *testing.T) {
	for _, rewrites := range []bool{false, true} {
		g := guard.Guard{Model: fixedModel("Hello, how are you?"), Rewrites: rewrites}
		out, v, _ := g.Clean(context.Background(), "नमस्ते आप कैसे हैं")
		if v != guard.Translated || out != "नमस्ते आप कैसे हैं" {
			t.Errorf("rewrites=%v: %q %v", rewrites, out, v)
		}
	}
	g := guard.Guard{Model: fixedModel("Hola, ¿cómo estás?")}
	if _, v, _ := g.Clean(context.Background(), "Hola cómo estás"); v != guard.Accepted {
		t.Errorf("same-script output: %v", v)
	}
}
