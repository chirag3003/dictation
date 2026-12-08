package hub

import (
	"errors"
	"fmt"
	"strings"

	"github.com/chirag3003/dictation/internal/dbusapi"
	"github.com/chirag3003/dictation/internal/dictionary"
)

// DictionaryService is the part of the background service the Dictionary
// screen uses: in practice a *dbusapi.Client.
type DictionaryService interface {
	ReloadDictionary() error
}

// DictEntry is a Personal dictionary entry as the frontend sees it. Boost
// zero means the default.
type DictEntry struct {
	Phrase string  `json:"phrase"`
	Boost  float64 `json:"boost"`
}

// Dictionary backs the Dictionary screen. It writes the dictionary file
// and asks the service to apply it.
type Dictionary struct {
	path string
	svc  DictionaryService
}

// NewDictionary returns a Dictionary over the file at path; svc may be nil
// when there is no session bus.
func NewDictionary(path string, svc DictionaryService) *Dictionary {
	return &Dictionary{path: path, svc: svc}
}

// List returns the entries in file order.
func (d *Dictionary) List() ([]DictEntry, error) {
	es, err := dictionary.Load(d.path)
	if err != nil {
		return nil, err
	}
	out := make([]DictEntry, len(es))
	for i, e := range es {
		out[i] = DictEntry{Phrase: e.Phrase, Boost: e.Boost}
	}
	return out, nil
}

// Add adds an entry, replacing one with the same phrase, and applies it.
func (d *Dictionary) Add(phrase string, boost float64) (Result, error) {
	if err := dictionary.Add(d.path, dictionary.Entry{Phrase: phrase, Boost: boost}); err != nil {
		return Result{}, err
	}
	return d.apply()
}

// Edit replaces the entry old with phrase and boost, and applies it. A
// rejected new entry leaves old in place.
func (d *Dictionary) Edit(old, phrase string, boost float64) (Result, error) {
	if err := dictionary.Add(d.path, dictionary.Entry{Phrase: phrase, Boost: boost}); err != nil {
		return Result{}, err
	}
	if !strings.EqualFold(strings.Join(strings.Fields(old), " "), strings.Join(strings.Fields(phrase), " ")) {
		if err := dictionary.Remove(d.path, old); err != nil && !errors.Is(err, dictionary.ErrNotFound) {
			return Result{}, err
		}
	}
	return d.apply()
}

// Remove deletes the entry with phrase and applies it.
func (d *Dictionary) Remove(phrase string) (Result, error) {
	if err := dictionary.Remove(d.path, phrase); err != nil {
		return Result{}, err
	}
	return d.apply()
}

// apply asks the service to reload the dictionary. A service that is down
// or busy is not an error: the file is saved and applies later.
func (d *Dictionary) apply() (Result, error) {
	if d.svc == nil {
		return Result{Note: "Saved; it applies when the service starts"}, nil
	}
	err := d.svc.ReloadDictionary()
	switch {
	case err == nil:
		return Result{Applied: true}, nil
	case serviceDown(err):
		return Result{Note: "Saved; it applies when the service starts"}, nil
	case errors.Is(err, dbusapi.ErrBusy):
		return Result{Note: "Saved; it applies after the current Dictation (change any entry to retry)"}, nil
	case errors.Is(err, dbusapi.ErrNotReady):
		return Result{Note: "Saved; the service is loading its model and will pick it up"}, nil
	}
	return Result{}, fmt.Errorf("saved, but the service couldn't apply it: %w", err)
}
