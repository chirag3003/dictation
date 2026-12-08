package format_test

import (
	"testing"

	"github.com/chirag3003/dictation/internal/format"
)

func TestHTML(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"Things to pack:\n- tent\n- sleeping bag", "<p>Things to pack:</p><ul><li>tent</li><li>sleeping bag</li></ul>"},
		{"1. eggs\n2. milk & honey", "<ol><li>eggs</li><li>milk &amp; honey</li></ol>"},
		{"Hi Sam.\n\nSee you <soon>.", "<p>Hi Sam.</p><p>See you &lt;soon&gt;.</p>"},
	} {
		if got := format.HTML(c.in); got != c.want {
			t.Errorf("HTML(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestFlatten(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"Things to pack:\n- tent\n- sleeping bag\n- stove", "Things to pack: tent, sleeping bag, stove"},
		{"1. eggs\n2. milk", "eggs, milk"},
		{"Hi Sam.\n\nSee you soon.", "Hi Sam. See you soon."},
		{"one line", "one line"},
	} {
		if got := format.Flatten(c.in); got != c.want {
			t.Errorf("Flatten(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	if format.Formatted("one line") || !format.Formatted("a\n- b") {
		t.Error("Formatted")
	}
}

func TestForInsertion(t *testing.T) {
	list := "Groceries:\n- milk\n- eggs"
	for _, c := range []struct {
		name, in        string
		terminal        bool
		wantText, wantH string
	}{
		{"unformatted keeps commit", "Hello there.", false, "Hello there.", ""},
		{"rich gets html", list, false, list, "<p>Groceries:</p><ul><li>milk</li><li>eggs</li></ul>"},
		{"terminal gets one line", list, true, "Groceries: milk, eggs", ""},
	} {
		text, h := format.ForInsertion(c.in, c.terminal)
		if text != c.wantText || h != c.wantH {
			t.Errorf("%s: ForInsertion = %q, %q", c.name, text, h)
		}
	}
}
