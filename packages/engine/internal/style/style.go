// Package style keeps the Styles: named, editable sets of Cleanup
// instructions and examples that apply to the Apps they match (issue #28).
// They live in styles.toml next to config.toml.
package style

import (
	"fmt"
	"strings"

	"github.com/chirag3003/dictation/internal/cleanup/eval"
	"github.com/chirag3003/dictation/internal/format"
)

// DefaultID is the ID of the Default Style, used when no other matches.
const DefaultID = "default"

// Match picks the Apps a Style applies to: an app ID or WM class,
// optionally narrowed to windows whose title contains Title (ignoring case).
type Match struct {
	App   string `toml:"app" json:"app"`
	Title string `toml:"title,omitempty" json:"title"`
}

// Example is one spoken → expected pair shown to the Cleanup LLM.
type Example struct {
	Spoken   string `toml:"spoken" json:"spoken"`
	Expected string `toml:"expected" json:"expected"`
}

// Style is a named set of Cleanup instructions for the Apps it matches.
type Style struct {
	// ID is stable across renames; built-ins use their shipped IDs.
	ID           string    `toml:"id" json:"id"`
	Name         string    `toml:"name" json:"name"`
	Matches      []Match   `toml:"match,omitempty" json:"matches"`
	Instructions string    `toml:"instructions,omitempty" json:"instructions"`
	Examples     []Example `toml:"example,omitempty" json:"examples"`
	// Formatting lets the Cleanup LLM give structure such as a list.
	Formatting bool `toml:"formatting" json:"formatting"`
	// MayRewrite allows rewording, never new content: it relaxes the
	// divergence guard to a length bound.
	MayRewrite bool `toml:"may_rewrite" json:"mayRewrite"`
	// ShortParagraphs lays out paragraphs of a sentence or two, as for a
	// social post, instead of a message's longer ones. Needs Formatting.
	ShortParagraphs bool `toml:"short_paragraphs,omitempty" json:"shortParagraphs"`
}

// App is the focused App a Dictation starts in.
type App struct {
	ID, WMClass, Title string
}

func (m Match) appMatches(a App) bool {
	want := strings.TrimSpace(m.App)
	return want != "" && (strings.EqualFold(want, a.ID) || strings.EqualFold(want, a.WMClass))
}

func (m Match) titleMatches(a App) bool {
	return strings.Contains(strings.ToLower(a.Title), strings.ToLower(strings.TrimSpace(m.Title)))
}

// Pick returns the Style for a: one matching its App and window title beats
// one matching the App alone, which beats Default; ties go to list order.
func Pick(styles []Style, a App) Style {
	best, score := -1, 0
	for i, s := range styles {
		for _, m := range s.Matches {
			if !m.appMatches(a) || !m.titleMatches(a) {
				continue
			}
			sc := 1
			if strings.TrimSpace(m.Title) != "" {
				sc = 2
			}
			if sc > score {
				best, score = i, sc
			}
		}
	}
	if best >= 0 {
		return styles[best]
	}
	return Default(styles)
}

// Default returns the Default Style in styles, or the shipped one.
func Default(styles []Style) Style {
	for _, s := range styles {
		if s.ID == DefaultID {
			return s
		}
	}
	d, _ := Builtin(DefaultID)
	return d
}

// Layout lays out a Dictation's cleaned text in paragraphs when s has
// Formatting. It runs after the LLM pass, so it also applies when that
// pass fell back to rules-only text.
func (s Style) Layout(text string) string {
	switch {
	case s.ID == "chat" && s.Instructions == chatInstructions:
		return format.Chat(text)
	case !s.Formatting:
		return text
	case s.ShortParagraphs:
		return format.PostParagraphs(text)
	case s.ID == "tasks" && s.Instructions == taskInstructions:
		return format.Tasks(text)
	case s.ID == "email" && s.Instructions == emailInstructions:
		return format.Email(text)
	default:
		return format.Paragraphs(text)
	}
}

// PromptOptions are the Cleanup prompt options for s.
func (s Style) PromptOptions() eval.PromptOptions {
	o := eval.PromptOptions{Formatting: s.Formatting, Rewrites: s.MayRewrite, Instructions: strings.TrimSpace(s.Instructions)}
	o.Technical = s.ID == "coding-agent"
	for _, e := range s.Examples {
		if strings.TrimSpace(e.Spoken) == "" || strings.TrimSpace(e.Expected) == "" {
			continue
		}
		o.Examples = append(o.Examples, eval.Example{In: e.Spoken, Out: e.Expected})
	}
	return o
}

// Soft limits past which the Hub warns that a Style may slow Cleanup or
// confuse a small model.
const (
	WarnWords    = 150
	WarnExamples = 4
)

// Warnings are soft warnings for s, for the Hub.
func (s Style) Warnings() []string {
	var w []string
	if n := len(strings.Fields(s.Instructions)); n > WarnWords {
		w = append(w, fmt.Sprintf("Long instructions slow Cleanup and can confuse small models; aim for under %d words.", WarnWords))
	}
	if len(s.Examples) > WarnExamples {
		w = append(w, fmt.Sprintf("More than %d examples slow Cleanup; keep the ones that matter most.", WarnExamples))
	}
	return w
}
