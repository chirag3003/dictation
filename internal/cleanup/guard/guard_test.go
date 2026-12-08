package guard_test

import (
	"context"
	"errors"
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
		{"empty output rejected", rules, "  ", rules, guard.Failed},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, v := guard.Guard{Model: stub{out: c.out}}.Clean(context.Background(), c.in)
			if got != c.want || v != c.verdict {
				t.Fatalf("Clean = %q, %v; want %q, %v", got, v, c.want, c.verdict)
			}
		})
	}
}

func TestCleanFallsBackAtDeadline(t *testing.T) {
	g := guard.Guard{Model: stub{out: "Hello there.", delay: time.Second}}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	t0 := time.Now()
	got, v := g.Clean(ctx, "Hello there.")
	if got != "Hello there." || v != guard.Failed {
		t.Fatalf("Clean = %q, %v", got, v)
	}
	if d := time.Since(t0); d > 200*time.Millisecond {
		t.Fatalf("waited %v past the deadline", d)
	}
}

type errModel struct{}

func (errModel) Complete(context.Context, string) (string, error) { return "", errors.New("down") }

func TestCleanFallsBackOnError(t *testing.T) {
	got, v := guard.Guard{Model: errModel{}}.Clean(context.Background(), "Hi.")
	if got != "Hi." || v != guard.Failed {
		t.Fatalf("Clean = %q, %v", got, v)
	}
}
