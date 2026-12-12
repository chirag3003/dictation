package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"

	"github.com/chirag3003/dictation/internal/config"
	"github.com/chirag3003/dictation/internal/dbusapi"
	"github.com/chirag3003/dictation/internal/dictation"
	"github.com/chirag3003/dictation/internal/models"
	"github.com/chirag3003/dictation/internal/paths"
	"github.com/chirag3003/dictation/internal/stt"
)

func cmdModels(args []string) error {
	if len(args) == 0 {
		return errors.New("models: expected list, pull, rm or use")
	}
	store := models.Store{Root: paths.ModelsDir()}
	switch args[0] {
	case "list":
		cfg, err := config.Load(paths.ConfigFile())
		if err != nil {
			return err
		}
		for _, m := range models.Catalogue {
			state := "not installed"
			if store.Installed(m) {
				state = "installed at " + store.Path(m)
			}
			mark := " "
			if m.ID == cfg.Model {
				mark = "*"
			}
			kind := "streaming"
			switch {
			case m.Kind == models.KindVAD:
				kind = "VAD"
			case !stt.Streaming(m.Kind):
				kind = "VAD-segmented"
			}
			fmt.Printf("%s %-32s %6.0f MB  %-13s  %s\n    %s\n", mark, m.ID, float64(m.Size)/1e6, kind, state, m.Name)
		}
		fmt.Println("* selected; VAD-segmented models also need: dictation models pull " + models.SileroVAD.ID)
		return nil
	case "use":
		if len(args) < 2 {
			return errors.New("models use: expected a model id")
		}
		return useModel(store, args[1])
	case "pull":
		m, err := modelArg(args[1:])
		if err != nil {
			return err
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()
		if err := pull(ctx, store, m); err != nil {
			return err
		}
		// A VAD-segmented model is useless without the VAD, so pulling one
		// pulls the (small) VAD too.
		if m.Kind != models.KindVAD && !stt.Streaming(m.Kind) && !store.Installed(models.SileroVAD) {
			return pull(ctx, store, models.SileroVAD)
		}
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

// useModel selects a speech model: it saves the choice and, if the service
// is running, switches it without a restart.
func useModel(store models.Store, id string) error {
	m, ok := models.Lookup(id)
	if !ok || m.Kind == models.KindVAD {
		return fmt.Errorf("unknown speech model %q (see dictation models list)", id)
	}
	if !dictation.Ready(store, m) {
		return fmt.Errorf("model %s is not installed; run: dictation models pull %s (VAD-segmented models also need %s)",
			id, id, models.SileroVAD.ID)
	}
	if err := config.SetModel(paths.ConfigFile(), id); err != nil {
		return err
	}
	c, running, err := runningClient()
	if err != nil {
		return err
	}
	if !running {
		fmt.Printf("selected %s; it loads when the service starts\n", id)
		return nil
	}
	fmt.Printf("switching the service to %s...\n", id)
	if err := c.UseModel(id); err != nil {
		if errors.Is(err, dbusapi.ErrBusy) {
			return fmt.Errorf("%w; the selection is saved, try again when the Dictation ends", err)
		}
		return serviceErr(err)
	}
	fmt.Printf("now using %s\n", id)
	return nil
}

func pull(ctx context.Context, store models.Store, m models.Model) error {
	fmt.Printf("downloading %s\n  from %s\n", m.Name, m.URL)
	var lastPct int64 = -1
	err := store.Pull(ctx, m, func(done, total int64) {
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
}
