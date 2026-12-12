// Command dictation is the developer CLI: model downloads, test Dictations
// and stats.
package main

import (
	"fmt"
	"os"
)

const usage = `usage: dictation <command> [args]

commands:
  listen              run a Dictation through the service: print Live text, then the Transcript (not inserted)
  listen --local      load the model in this process; prints per-step timings (add --wav FILE)
  start|stop|cancel   control a Dictation in the service (inserted into the focused app)
  stats               show the service's memory, model and recent latencies
  history [-n N]      list recent Dictations with model and release-to-text latency
  history search <text> | show <id> | rm <id>
  models list         list known models and whether they are installed
  models pull [id]    download a model (the only network access the app makes)
  models rm <id>      delete an installed model
  models use <id>     select the speech model (switches a running service)
  dict list           list the personal dictionary
  dict add <phrase> [--boost N]  add or update a word or phrase (streaming models)
  dict rm <phrase>    remove a word or phrase
  config [show]       show the settings
  config set <key> <value>  change a setting (a running service applies it)
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "listen":
		err = cmdListen(os.Args[2:])
	case "start", "stop", "cancel":
		err = cmdClient(os.Args[1])
	case "stats":
		err = cmdStats()
	case "history":
		err = cmdHistory(os.Args[2:])
	case "dict":
		err = cmdDict(os.Args[2:])
	case "config":
		err = cmdConfig(os.Args[2:])
	case "models":
		err = cmdModels(os.Args[2:])
	case "-h", "--help", "help":
		fmt.Print(usage)
		return
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n%s", os.Args[1], usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "dictation:", err)
		os.Exit(1)
	}
}
