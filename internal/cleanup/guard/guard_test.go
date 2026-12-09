package guard_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/chirag3003/dictation/internal/cleanup/guard"
)

type stub struct {
	out   string
	delay time.Duration
}

func (s stub) Complete(ctx context.Context, prompt string) (string, error) {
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

func (errModel) Complete(context.Context, string) (string, error) { return "", errors.New("down") }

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
	out    string
	prompt *string
}

func (r recorder) Complete(_ context.Context, p string) (string, error) {
	*r.prompt = p
	return r.out, nil
}

func TestCleanWithoutFormattingGivesOneLine(t *testing.T) {
	var prompt string
	g := guard.Guard{Model: recorder{out: "Things to pack:\n- tent\n- stove", prompt: &prompt}}
	got, v, _ := g.Clean(context.Background(), "Things to pack tent and stove.")
	if got != "Things to pack: tent, stove" || v != guard.Accepted {
		t.Fatalf("Clean = %q, %v", got, v)
	}
	if strings.Contains(prompt, "\n- ") || strings.Contains(prompt, "as a list") {
		t.Fatalf("prompt asks for Formatting:\n%s", prompt)
	}
	guard.Guard{Model: recorder{out: "x", prompt: &prompt}, Formatting: true}.Clean(context.Background(), "x")
	if !strings.Contains(prompt, "\n- ") {
		t.Fatalf("Formatting prompt has no list example:\n%s", prompt)
	}
}
