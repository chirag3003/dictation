package main

import (
	"errors"
	"fmt"
	"strings"

	"github.com/chirag3003/dictation/internal/config"
	"github.com/chirag3003/dictation/internal/paths"
	"github.com/chirag3003/dictation/internal/provider"
)

// cmdConfig shows or changes settings; a running service applies a change
// at once.
func cmdConfig(args []string) error {
	if len(args) == 0 || args[0] == "show" {
		c, err := config.Load(paths.ConfigFile())
		if err != nil {
			return err
		}
		fmt.Printf("# %s\n", paths.ConfigFile())
		fmt.Printf("model = %q\nnum_threads = %d\ndevice = %q\nsounds = %t\nhistory = %t\nhistory_days = %d\n"+
			"warm_mic_seconds = %d\ntap_threshold_ms = %d\ntrailing_audio_ms = %d\nright_ctrl = %t\n"+
			"live_text_in_app = %t # experimental\n",
			c.Model, c.NumThreads, c.Device, c.Sounds, c.History, c.HistoryDays,
			c.WarmMicSeconds, c.TapThresholdMs, c.TrailingAudioMs, c.RightCtrl, c.LiveTextInApp)
		for _, st := range []provider.Stage{provider.Speech, provider.Cleanup} {
			s := c.Stage(st)
			fmt.Printf("%s_mode = %q", st, s.Mode)
			if s.Mode == config.Cloud {
				fmt.Printf(" # %s on %s", s.Model, s.Provider)
				if err := c.CloudReady(st); err != nil {
					fmt.Printf("; %v", err)
				}
			}
			fmt.Println()
		}
		return nil
	}
	if args[0] == "reload" {
		c, running, err := runningClient()
		if err != nil {
			return err
		}
		if !running {
			fmt.Println("the service is not running; it reads the files when it starts")
			return nil
		}
		if err := c.ReloadConfig(); err != nil {
			return serviceErr(err)
		}
		fmt.Println("config and Styles applied")
		return nil
	}
	if args[0] != "set" || len(args) < 3 {
		return errors.New("usage: dictation config [show] | config set <key> <value> | config reload")
	}
	key, value := args[1], strings.Join(args[2:], " ")
	if key == "model" {
		return errors.New("use: dictation models use <id>")
	}
	if key == "providers" || key == "cloud_consent" {
		return errors.New("set up Providers and Cloud consent in the Hub")
	}
	if err := config.Set(paths.ConfigFile(), key, value); err != nil {
		return err
	}
	c, running, err := runningClient()
	if err != nil {
		return err
	}
	if !running {
		fmt.Println("saved; it applies when the service starts")
		return nil
	}
	if err := c.ReloadConfig(); err != nil {
		return serviceErr(err)
	}
	if key == "device" || key == "num_threads" {
		fmt.Println("saved; it applies after a restart: systemctl --user restart dictationd")
	} else {
		fmt.Println("saved and applied")
	}
	return nil
}
