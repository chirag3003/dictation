// Package cleanup turns a Transcript into final text. Rules is the
// deterministic Cleanup that always runs between Transcript and Insertion;
// its output is the safety net for the optional LLM pass.
package cleanup

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

var fillers = map[string]bool{
	"um": true, "umm": true, "uh": true, "uhh": true, "er": true,
	"erm": true, "ah": true, "hmm": true, "mm": true,
}

// spoken maps spoken punctuation (as word sequences) to the mark it stands for.
var spoken = []struct {
	words []string
	mark  string
}{
	{[]string{"question", "mark"}, "?"},
	{[]string{"exclamation", "mark"}, "!"},
	{[]string{"exclamation", "point"}, "!"},
	{[]string{"full", "stop"}, "."},
	{[]string{"new", "paragraph"}, "\n\n"},
	{[]string{"new", "line"}, "\n"},
	{[]string{"newline"}, "\n"},
	{[]string{"comma"}, ","},
	{[]string{"period"}, "."},
}

var numberWords = map[string]bool{
	"zero": true, "one": true, "two": true, "three": true, "four": true,
	"five": true, "six": true, "seven": true, "eight": true, "nine": true,
	"ten": true, "eleven": true, "twelve": true, "twenty": true,
	"thirty": true, "forty": true, "fifty": true, "hundred": true,
}

type token struct {
	text string
	mark bool // spoken punctuation, not a word
}

// Rules applies the deterministic Cleanup rules: it drops filler words,
// turns spoken punctuation into marks, applies simple self-corrections
// ("2 actually 3", "Bob I mean Alice") and fixes capitalization. It keeps
// the speaker's wording otherwise.
func Rules(transcript string) string {
	toks := tokenize(transcript)
	toks = correct(toks)
	return join(toks)
}

// RulesFor is Rules for a Transcript in the given language (an ISO 639-1
// code, possibly with a region). The rules are English-only, so for any
// other language the text is only whitespace-normalized. An empty language
// (unknown, e.g. from a Local model) is treated as English.
func RulesFor(transcript, language string) string {
	l := strings.ToLower(language)
	if l == "" || l == "en" || strings.HasPrefix(l, "en-") || strings.HasPrefix(l, "en_") {
		return Rules(transcript)
	}
	return strings.Join(strings.Fields(transcript), " ")
}

func bare(w string) string {
	return strings.ToLower(strings.TrimRightFunc(w, unicode.IsPunct))
}

func tokenize(s string) []token {
	words := strings.Fields(s)
	var out []token
	for i := 0; i < len(words); {
		if fillers[bare(words[i])] {
			i++
			continue
		}
		matched := false
		for _, sp := range spoken {
			n := len(sp.words)
			if i+n > len(words) {
				continue
			}
			ok := true
			for j, w := range sp.words {
				if bare(words[i+j]) != w {
					ok = false
					break
				}
			}
			if ok && !literalMark(words, i, sp.words[0]) {
				out = append(out, token{sp.mark, true})
				i += n
				matched = true
				break
			}
		}
		if !matched {
			out = append(out, token{words[i], false})
			i++
		}
	}
	return out
}

// Articles and common modifiers distinguish mentions of marks from commands.
func literalMark(words []string, i int, w string) bool {
	if i == 0 {
		return true
	}
	switch bare(words[i-1]) {
	case "a", "an", "the", "this", "that", "another", "each", "every", "missing", "trailing", "serial", "oxford":
		return true
	case "trial", "grace", "notice", "waiting", "time", "billing", "probation", "cooling", "recovery":
		return w == "period"
	}
	return false
}

func isNumber(w string) bool {
	b := bare(w)
	if numberWords[b] {
		return true
	}
	if b == "" {
		return false
	}
	for _, r := range b {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

func isProper(w string) bool {
	r, _ := utf8.DecodeRuneInString(w)
	return unicode.IsUpper(r) && w != "I"
}

// correct applies self-corrections: "X marker Y" becomes "Y" when X and Y
// are both numbers, or (for "I mean") both proper nouns. The neighbour test
// keeps ordinary uses ("no idea", "what I mean") untouched.
func correct(toks []token) []token {
	var out []token
	for i := 0; i < len(toks); i++ {
		t := toks[i]
		if t.mark || len(out) == 0 || out[len(out)-1].mark {
			out = append(out, t)
			continue
		}
		prev := out[len(out)-1].text
		n := 0
		switch b := bare(t.text); {
		case b == "no" && i+2 < len(toks) && bare(toks[i+1].text) == "wait":
			n = 2
		case (b == "actually" || b == "no" || b == "sorry") && i+1 < len(toks):
			n = 1
		case b == "i" && i+2 < len(toks) && bare(toks[i+1].text) == "mean":
			n = 2
		}
		if n > 0 && i+n < len(toks) && !toks[i+n].mark {
			next := toks[i+n].text
			if (isNumber(prev) && isNumber(next)) || (n == 2 && isProper(prev) && isProper(next)) {
				out = out[:len(out)-1]
				i += n - 1
				continue
			}
		}
		out = append(out, t)
	}
	return out
}

func join(toks []token) string {
	var b strings.Builder
	capNext := true
	for _, t := range toks {
		if t.mark {
			if b.Len() == 0 {
				continue
			}
			// Spaces are written before words, never after them.
			b.WriteString(t.text)
			capNext = t.text != ","
			continue
		}
		w := t.text
		if w == "i" || strings.HasPrefix(w, "i'") {
			w = "I" + w[1:]
		}
		if capNext {
			r, size := utf8.DecodeRuneInString(w)
			w = string(unicode.ToUpper(r)) + w[size:]
		}
		if b.Len() > 0 && !strings.HasSuffix(b.String(), "\n") {
			b.WriteByte(' ')
		}
		b.WriteString(w)
		last, _ := utf8.DecodeLastRuneInString(w)
		capNext = last == '.' || last == '?' || last == '!'
	}
	s := strings.TrimSpace(b.String())
	if s == "" {
		return ""
	}
	if last, _ := utf8.DecodeLastRuneInString(s); !strings.ContainsRune(".?!", last) {
		s = strings.TrimRight(s, ",;:") + "."
	}
	return s
}
