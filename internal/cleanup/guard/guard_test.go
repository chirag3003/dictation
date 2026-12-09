package guard_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/chirag3003/dictation/internal/cleanup/eval"
	"github.com/chirag3003/dictation/internal/cleanup/guard"
)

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
		{"answer rejected", rules, "Me and him goes to the store tomorrow. Have a great trip!", rules, guard.Diverged},
		{"added words rejected", rules, "Me and him goes to the big grocery store tomorrow.", rules, guard.AddedWords},
		{"numbered list accepted", "Steps open the lid add water then stir.",
			"Steps:\n1. Open the lid.\n2. Add water.\n3. Then stir.", "Steps:\n1. Open the lid.\n2. Add water.\n3. Then stir.", guard.Accepted},
		{"inflection fix accepted", rules, "Me and him go to the store tomorrow.", "Me and him go to the store tomorrow.", guard.Accepted},
		{"invented word rejected", "We went to the store.", "We went to the grocery store.", "We went to the store.", guard.AddedWords},
		{"empty output rejected", rules, "  ", rules, guard.Failed},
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
	msgs := eval.PromptFor("x", true)
	for i := 1; i+1 < len(msgs)-1; i += 2 {
		in, out := msgs[i].Content, msgs[i+1].Content
		got, v, err := guard.Guard{Model: stub{out: out}, Formatting: true}.Clean(context.Background(), in)
		if got != out || v != guard.Accepted {
			t.Errorf("Clean(%q) with answer %q = %q, %v, %v; want it accepted", in, out, got, v, err)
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
