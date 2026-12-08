package main

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/chirag3003/dictation/internal/dbusapi"
	"github.com/chirag3003/dictation/internal/dictionary"
	"github.com/chirag3003/dictation/internal/paths"
	"github.com/chirag3003/dictation/internal/stt"
)

func cmdDict(args []string) error {
	if len(args) == 0 {
		return errors.New("dict: expected add, rm or list")
	}
	path := paths.DictionaryFile()
	switch args[0] {
	case "list":
		es, err := dictionary.Load(path)
		if err != nil {
			return err
		}
		for _, e := range es {
			boost := "default"
			if e.Boost != 0 {
				boost = strconv.FormatFloat(e.Boost, 'g', -1, 64)
			}
			fmt.Printf("%-40s boost %s\n", e.Phrase, boost)
		}
		if len(es) == 0 {
			fmt.Println("the personal dictionary is empty; add words with: dictation dict add <phrase> [--boost N]")
		}
		return nil
	case "add":
		e, err := dictArgs(args[1:])
		if err != nil {
			return err
		}
		if err := dictionary.Add(path, e); err != nil {
			return err
		}
		return reloadDictionary()
	case "rm":
		if len(args) < 2 {
			return errors.New("dict rm: expected a phrase")
		}
		if err := dictionary.Remove(path, strings.Join(args[1:], " ")); err != nil {
			return err
		}
		return reloadDictionary()
	}
	return fmt.Errorf("dict: unknown subcommand %q", args[0])
}

// dictArgs parses "<phrase words...> [--boost N]".
func dictArgs(args []string) (dictionary.Entry, error) {
	var e dictionary.Entry
	var words []string
	for i := 0; i < len(args); i++ {
		if args[i] == "--boost" {
			if i+1 == len(args) {
				return e, errors.New("dict add: --boost needs a number")
			}
			b, err := strconv.ParseFloat(args[i+1], 64)
			if err != nil {
				return e, fmt.Errorf("dict add: bad boost: %w", err)
			}
			e.Boost = b
			i++
			continue
		}
		words = append(words, args[i])
	}
	if len(words) == 0 {
		return e, errors.New("dict add: expected a phrase")
	}
	e.Phrase = strings.Join(words, " ")
	return e, nil
}

// reloadDictionary makes a running service apply the saved dictionary.
func reloadDictionary() error {
	c, running, err := runningClient()
	if err != nil {
		return err
	}
	if !running {
		fmt.Println("saved; it applies when the service starts")
		return nil
	}
	fmt.Println("saved; reloading the speech model...")
	if err := c.ReloadDictionary(); err != nil {
		if errors.Is(err, dbusapi.ErrBusy) {
			return fmt.Errorf("%w; the dictionary is saved, run any dict command again after the Dictation", err)
		}
		return serviceErr(err)
	}
	fmt.Println("applied")
	return nil
}

// dictionaryHotwords loads the Personal dictionary for a local Dictation.
func dictionaryHotwords() []stt.Hotword {
	es, err := dictionary.Load(paths.DictionaryFile())
	if err != nil {
		fmt.Fprintln(os.Stderr, "personal dictionary not applied:", err)
		return nil
	}
	return dictionary.Hotwords(es)
}
