// Package dictionary keeps the Personal dictionary: words and phrases the
// speech model should recognize better, each with an optional boost. It is
// a plain text file, one entry per line: "phrase" or "phrase :boost".
package dictionary

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/chirag3003/dictation/internal/stt"
)

// Entry is one dictionary word or phrase. Boost zero means the default.
type Entry struct {
	Phrase string
	Boost  float64
}

// ErrNotFound is returned by Remove for a phrase not in the dictionary.
var ErrNotFound = errors.New("no such dictionary entry")

func (e Entry) String() string {
	if e.Boost == 0 {
		return e.Phrase
	}
	return e.Phrase + " :" + strconv.FormatFloat(e.Boost, 'g', -1, 64)
}

func (e Entry) check() error {
	switch {
	case e.Phrase == "":
		return errors.New("empty phrase")
	case strings.ContainsAny(e.Phrase, "\r\n:#"):
		return fmt.Errorf("phrase %q may not contain newlines, ':' or '#'", e.Phrase)
	case e.Boost < 0:
		return fmt.Errorf("boost %g must not be negative", e.Boost)
	}
	return nil
}

func normalize(p string) string { return strings.Join(strings.Fields(p), " ") }

// Load reads the dictionary at path; a missing file is an empty dictionary.
func Load(path string) ([]Entry, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Entry
	for i, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		e := Entry{Phrase: line}
		if j := strings.LastIndex(line, ":"); j >= 0 {
			e.Phrase = line[:j]
			if e.Boost, err = strconv.ParseFloat(strings.TrimSpace(line[j+1:]), 64); err != nil {
				return nil, fmt.Errorf("%s:%d: bad boost: %w", path, i+1, err)
			}
		}
		e.Phrase = normalize(e.Phrase)
		if err := e.check(); err != nil {
			return nil, fmt.Errorf("%s:%d: %w", path, i+1, err)
		}
		out = append(out, e)
	}
	return out, nil
}

// Save replaces the dictionary at path with entries.
func Save(path string, entries []Entry) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	var b strings.Builder
	b.WriteString("# Personal dictionary: one word or phrase per line, optionally \"phrase :boost\".\n")
	for _, e := range entries {
		b.WriteString(e.String() + "\n")
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(b.String()), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Add adds e to the dictionary at path, replacing an entry with the same
// phrase (ignoring case).
func Add(path string, e Entry) error {
	if strings.ContainsAny(e.Phrase, "\r\n") {
		return fmt.Errorf("phrase %q may not contain newlines", e.Phrase)
	}
	e.Phrase = normalize(e.Phrase)
	if err := e.check(); err != nil {
		return err
	}
	es, err := Load(path)
	if err != nil {
		return err
	}
	for i := range es {
		if strings.EqualFold(es[i].Phrase, e.Phrase) {
			es[i] = e
			return Save(path, es)
		}
	}
	return Save(path, append(es, e))
}

// Remove deletes the entry with this phrase (ignoring case).
func Remove(path, phrase string) error {
	phrase = normalize(phrase)
	es, err := Load(path)
	if err != nil {
		return err
	}
	for i := range es {
		if strings.EqualFold(es[i].Phrase, phrase) {
			return Save(path, append(es[:i], es[i+1:]...))
		}
	}
	return fmt.Errorf("%w: %q", ErrNotFound, phrase)
}

// Hotwords converts entries for the speech recognizer.
func Hotwords(entries []Entry) []stt.Hotword {
	out := make([]stt.Hotword, len(entries))
	for i, e := range entries {
		out[i] = stt.Hotword{Phrase: e.Phrase, Boost: e.Boost}
	}
	return out
}
