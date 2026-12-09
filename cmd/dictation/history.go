package main

import (
	"errors"
	"flag"
	"fmt"
	"strconv"
	"strings"

	"github.com/chirag3003/dictation/internal/history"
)

// cmdHistory lists, searches, shows or deletes History entries.
func cmdHistory(args []string) error {
	fs := flag.NewFlagSet("history", flag.ContinueOnError)
	n := fs.Int("n", 20, "how many entries to show")
	if err := fs.Parse(args); err != nil {
		return err
	}
	args = fs.Args()
	c, err := client()
	if err != nil {
		return err
	}
	sub := ""
	if len(args) > 0 {
		sub = args[0]
	}
	switch sub {
	case "":
		es, err := c.History(*n)
		if err != nil {
			return serviceErr(err)
		}
		printEntries(es)
		return nil
	case "search":
		if len(args) < 2 {
			return errors.New("usage: dictation history search <text>")
		}
		es, err := c.SearchHistory(strings.Join(args[1:], " "), *n)
		if err != nil {
			return serviceErr(err)
		}
		printEntries(es)
		return nil
	case "show", "rm":
		if len(args) != 2 {
			return fmt.Errorf("usage: dictation history %s <id>", sub)
		}
		id, err := strconv.ParseInt(args[1], 10, 64)
		if err != nil {
			return fmt.Errorf("bad id %q", args[1])
		}
		if sub == "rm" {
			return serviceErr(c.DeleteHistory(id))
		}
		e, err := c.GetHistory(id)
		if err != nil {
			return serviceErr(err)
		}
		fmt.Printf("id:               %d\ntime:             %s\nmodel:            %s\nrelease-to-text:  %d ms\ninsertion method: %s\ntarget app:       %s\nstyle:            %s\n\n%s\n",
			e.ID, e.Time.Format("2006-01-02 15:04:05"), e.Model, e.Latency.Milliseconds(),
			orDash(e.InsertionMethod), orDash(e.TargetApp), orDash(e.Style), e.Text)
		if e.Transcript != "" && e.Transcript != e.Text {
			fmt.Printf("\ntranscript:\n%s\n", e.Transcript)
		}
		return nil
	}
	return fmt.Errorf("unknown history command %q", sub)
}

func printEntries(es []history.Entry) {
	if len(es) == 0 {
		fmt.Println("no entries")
		return
	}
	for _, e := range es {
		fmt.Printf("%5d  %s  %-24s %6d ms  %-14s %s\n",
			e.ID, e.Time.Format("01-02 15:04"), e.Model, e.Latency.Milliseconds(),
			orDash(e.InsertionMethod), firstChars(e.Text, 60))
	}
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func firstChars(s string, n int) string {
	r := []rune(strings.ReplaceAll(s, "\n", " "))
	if len(r) <= n {
		return string(r)
	}
	return string(r[:n-1]) + "…"
}
