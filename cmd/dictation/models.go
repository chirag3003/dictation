package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"

	"github.com/chirag3003/dictation/internal/config"
	"github.com/chirag3003/dictation/internal/models"
	"github.com/chirag3003/dictation/internal/paths"
)

func cmdModels(args []string) error {
	if len(args) == 0 {
		return errors.New("models: expected list, pull or rm")
	}
	store := models.Store{Root: paths.ModelsDir()}
	switch args[0] {
	case "list":
		for _, m := range models.Catalogue {
			state := "not installed"
			if store.Installed(m) {
				state = "installed at " + store.Path(m)
			}
			fmt.Printf("%-32s %6.0f MB  %s\n  %s\n", m.ID, float64(m.Size)/1e6, state, m.Name)
		}
		return nil
	case "pull":
		m, err := modelArg(args[1:])
		if err != nil {
			return err
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()
		fmt.Printf("downloading %s\n  from %s\n", m.Name, m.URL)
		var lastPct int64 = -1
		err = store.Pull(ctx, m, func(done, total int64) {
			if total <= 0 {
				total = m.Size
			}
			if pct := done * 100 / total; pct != lastPct {
				lastPct = pct
				fmt.Printf("\r  %3d%%  %6.1f / %.1f MB", pct, float64(done)/1e6, float64(total)/1e6)
			}
		})
		fmt.Println()
		if err != nil {
			return err
		}
		fmt.Printf("checksum verified; installed at %s\n", store.Path(m))
		return nil
	case "rm":
		if len(args) < 2 {
			return errors.New("models rm: expected a model id")
		}
		m, err := modelArg(args[1:])
		if err != nil {
			return err
		}
		return store.Remove(m)
	}
	return fmt.Errorf("models: unknown subcommand %q", args[0])
}

// modelArg resolves an optional model ID argument, defaulting to the
// configured model.
func modelArg(args []string) (models.Model, error) {
	id := ""
	if len(args) > 0 {
		id = args[0]
	} else {
		cfg, err := config.Load(paths.ConfigFile())
		if err != nil {
			return models.Model{}, err
		}
		id = cfg.Model
	}
	m, ok := models.Lookup(id)
	if !ok {
		return models.Model{}, fmt.Errorf("unknown model %q (see dictation models list)", id)
	}
	return m, nil
}
