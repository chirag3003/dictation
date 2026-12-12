// Package format handles Formatting at Insertion (issue #25): the Cleanup
// LLM gives structure as plain text ("- milk\n- eggs"); rich editors get a
// derived text/html, and terminals get the text flattened to one line.
package format

import (
	"html"
	"regexp"
	"strings"
)

var (
	bullet   = regexp.MustCompile(`^\s*[-*•]\s+`)
	numbered = regexp.MustCompile(`^\s*\d+[.)]\s+`)
)

// Formatted reports whether text has structure (more than one line).
func Formatted(text string) bool {
	return strings.Contains(strings.TrimSpace(text), "\n")
}

// item returns the list kind ("ul", "ol" or "") of line and its text.
func item(line string) (string, string) {
	if m := bullet.FindString(line); m != "" {
		return "ul", strings.TrimSpace(line[len(m):])
	}
	if m := numbered.FindString(line); m != "" {
		return "ol", strings.TrimSpace(line[len(m):])
	}
	return "", strings.TrimSpace(line)
}

// StripMarkers removes the list marker ("- ", "1. ") from each line of
// text, leaving only the spoken words.
func StripMarkers(text string) string {
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		_, lines[i] = item(l)
	}
	return strings.Join(lines, "\n")
}

// HTML derives text/html from text's plain-text structure: dash and
// numbered lines become lists, other lines paragraphs.
func HTML(text string) string {
	var b strings.Builder
	open := ""
	for _, line := range strings.Split(strings.TrimSpace(text), "\n") {
		kind, s := item(line)
		if kind != open && open != "" {
			b.WriteString("</" + open + ">")
			open = ""
		}
		if s == "" {
			continue
		}
		if kind == "" {
			b.WriteString("<p>" + html.EscapeString(s) + "</p>")
			continue
		}
		if open == "" {
			b.WriteString("<" + kind + ">")
			open = kind
		}
		b.WriteString("<li>" + html.EscapeString(s) + "</li>")
	}
	if open != "" {
		b.WriteString("</" + open + ">")
	}
	return b.String()
}

// Flatten makes text a single line, for terminals and unformatted
// Dictations: list items are joined with commas, other lines with spaces.
func Flatten(text string) string {
	var b strings.Builder
	prevItem := false
	for _, line := range strings.Split(strings.TrimSpace(text), "\n") {
		kind, s := item(line)
		if s == "" {
			continue
		}
		if b.Len() > 0 {
			if prevItem && kind != "" {
				b.WriteString(", ")
			} else {
				b.WriteString(" ")
			}
		}
		b.WriteString(s)
		prevItem = kind != ""
	}
	return b.String()
}

// ForInsertion returns the text to insert and, for a Formatted Dictation
// outside a terminal, its text/html. An empty html means plain Insertion
// (commit); terminals never get Formatting, only one line of plain text.
func ForInsertion(text string, terminal bool) (plain, html string) {
	if !Formatted(text) {
		return text, ""
	}
	if terminal {
		return Flatten(text), ""
	}
	return text, HTML(text)
}
