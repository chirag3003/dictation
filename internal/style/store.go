package style

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/BurntSushi/toml"
)

// Legacy are the global settings that moved into the Default Style:
// config.toml's formatting and cleanup_rewrites.
type Legacy struct {
	Formatting, Rewrites bool
}

type file struct {
	Version int     `toml:"version"`
	Styles  []Style `toml:"style"`
}

// Upgrade only exact matches for the original shipped text. App mappings,
// names, switches, order and deleted Styles belong to the user. Apply in
// memory until the next Save so reading hand-edited TOML never rewrites it.
func upgrade(ss []Style) []Style {
	original := map[string]struct {
		instructions string
		example      Example
	}{
		"email": {"The text is an email. Use complete sentences and a clear, polite tone. Split a long message into paragraphs with a blank line between them. If the speaker dictates a greeting or sign-off, put it on its own line.",
			Example{"Hi Sam. Thanks for the update I'll review the draft tomorrow and send notes. Best, Priya.", "Hi Sam,\n\nThanks for the update. I'll review the draft tomorrow and send notes.\n\nBest,\nPriya"}},
		"chat": {"The text is a chat message. Keep it casual and short, as the speaker said it. Do not end the last sentence with a period; keep question and exclamation marks.",
			Example{"Sounds good I'll be there in 5 minutes.", "Sounds good, I'll be there in 5 minutes"}},
		"coding-agent": {"The text is a prompt for a coding agent. Be precise. Keep identifiers, file paths, commands, flags and version numbers exactly as spoken, joining spoken symbols (dot, slash, dash, underscore) into them. No markdown, headings or bullet points.",
			Example{"Run go test in the internal slash style package and fix what fails.", "Run go test in the internal/style package and fix what fails."}},
		"social": {"The text is a social media post, such as on LinkedIn or X. Use short paragraphs separated by a blank line. Never add hooks, hashtags, emoji or calls to action the speaker did not say.",
			Example{"So I finally shipped the app I've been building it lets you dictate on Linux completely offline. Now it also picks a style for each app. Would love your feedback.", "I finally shipped the app I've been building. It lets you dictate on Linux, completely offline.\n\nNow it also picks a style for each app.\n\nWould love your feedback."}},
	}
	seen := map[string]bool{}
	pos := len(ss)
	for i := range ss {
		st := &ss[i]
		seen[st.ID] = true
		if st.ID == DefaultID {
			pos = i
		}
		old, ok := original[st.ID]
		if st.ID == DefaultID && st.Instructions == "" && len(st.Examples) == 0 ||
			ok && st.Instructions == old.instructions && slices.Equal(st.Examples, []Example{old.example}) {
			b, _ := Builtin(st.ID)
			st.Instructions, st.Examples = b.Instructions, b.Examples
		}
	}
	for _, id := range []string{"notes", "ai-assistant", "tasks"} {
		if !seen[id] {
			b, _ := Builtin(id)
			ss = slices.Insert(ss, pos, b)
			pos++
		}
	}
	return ss
}

// Load reads the Styles at path in list order. Without the file it seeds
// the built-ins, with Default taking the Legacy switches so behaviour
// stays the same, and writes them. A Default is always present.
func Load(path string, legacy Legacy) ([]Style, error) {
	var f file
	_, err := toml.DecodeFile(path, &f)
	if errors.Is(err, fs.ErrNotExist) {
		ss := Builtins()
		for i := range ss {
			if ss[i].ID == DefaultID {
				ss[i].Formatting, ss[i].MayRewrite = legacy.Formatting, legacy.Rewrites
			}
		}
		return ss, Save(path, ss)
	}
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", path, err)
	}
	ss := f.Styles
	if f.Version == 0 {
		ss = upgrade(ss)
	}
	for _, s := range ss {
		if s.ID == DefaultID {
			return ss, nil
		}
	}
	d, _ := Builtin(DefaultID)
	return append(ss, d), nil
}

// Save writes styles to path atomically.
func Save(path string, styles []Style) error {
	var b bytes.Buffer
	b.WriteString("# Dictation Styles: Cleanup instructions per App, in priority order.\n# Edit in the Hub, or by hand and then run: dictation config reload\n\n")
	if err := toml.NewEncoder(&b).Encode(file{Version: 1, Styles: styles}); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b.Bytes(), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Reset replaces the built-in Style id with its shipped version, keeping
// its place in the list.
func Reset(styles []Style, id string) ([]Style, error) {
	b, ok := Builtin(id)
	if !ok {
		return nil, fmt.Errorf("%q is not a built-in Style", id)
	}
	out := append([]Style(nil), styles...)
	for i := range out {
		if out[i].ID == id {
			out[i] = b
			return out, nil
		}
	}
	return append(out, b), nil
}
