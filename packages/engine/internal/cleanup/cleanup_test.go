package cleanup

import (
	"strings"
	"testing"
	"time"
)

func TestRules(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"empty", "", ""},
		{"capitalizes and ends sentence", "hello world", "Hello world."},
		{"drops fillers", "um so I think uh we should go", "So I think we should go."},
		{"drops filler with comma", "well, um, okay", "Well, okay."},
		{"keeps words containing fillers", "the drum hummed", "The drum hummed."},
		{"spoken comma and period", "hi there comma how are you period", "Hi there, how are you."},
		{"spoken question mark", "are you coming question mark", "Are you coming?"},
		{"capitalizes after sentence end", "ok period see you soon", "Ok. See you soon."},
		{"new line", "first line new line second line", "First line\nSecond line."},
		{"paragraph", "one new paragraph two", "One\n\nTwo."},
		{"literal period", "the trial period ends soon", "The trial period ends soon."},
		{"literal comma", "review the comma operator", "Review the comma operator."},
		{"literal line", "add a new line here", "Add a new line here."},
		{"restart", "book 3 no wait 5 seats", "Book 5 seats."},
		{"self correction actually", "meet at 2 actually 3", "Meet at 3."},
		{"self correction i mean", "send it to Bob I mean Alice", "Send it to Alice."},
		{"self correction no", "buy five no six apples", "Buy six apples."},
		{"standalone i", "i think i can", "I think I can."},
		{"keeps existing terminal punctuation", "Done!", "Done!"},
		{"collapses whitespace", "  a   b  ", "A b."},
		{"only fillers", "um uh", ""},
		{"exclamation mark", "wow exclamation mark", "Wow!"},
		{"no as ordinary word", "I have no idea", "I have no idea."},
		{"i mean as ordinary words", "you know what i mean", "You know what I mean."},
		{"actually as ordinary word", "I actually like it", "I actually like it."},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Rules(c.in); got != c.want {
				t.Errorf("Rules(%q) = %q, want %q", c.in, got, c.want)
			}
		})
	}
}

// Rules runs on every Dictation inside the < 300 ms no-Cleanup latency
// budget, so a long Dictation must clean in a negligible slice of it.
func TestRulesIsFastOnALongTranscript(t *testing.T) {
	in := strings.Repeat("um so i think we should meet at 2 actually 3 comma right question mark ", 200)
	t0 := time.Now()
	Rules(in)
	if d := time.Since(t0); d > 20*time.Millisecond {
		t.Fatalf("Rules took %v on %d chars, want < 20ms", d, len(in))
	}
}

func TestRulesForSkipsEnglishRulesForOtherLanguages(t *testing.T) {
	in := "um hola  mundo i mean adios"
	if got := RulesFor(in, "es"); got != "um hola mundo i mean adios" {
		t.Errorf("es: %q", got)
	}
	for _, lang := range []string{"", "en", "EN", "en-US"} {
		if got := RulesFor("um hello world", lang); got != Rules("um hello world") {
			t.Errorf("%q: %q", lang, got)
		}
	}
}
