//go:build !linux

package main

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/chirag3003/dictation/internal/dictation"
	"github.com/chirag3003/dictation/internal/ipc"
	"github.com/chirag3003/dictation/internal/paths"
)

func client() (*ipc.UnixClient, error) {
	c, err := ipc.DialUnix(paths.SocketFile())
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(20 * time.Second)
	for {
		_, err := c.State()
		if !errors.Is(err, ipc.ErrNotReady) || time.Now().After(deadline) {
			return c, nil
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func runningClient() (*ipc.UnixClient, bool, error) {
	c, err := ipc.DialUnix(paths.SocketFile())
	if err != nil {
		if ipc.IsUnavailable(err) {
			return nil, false, nil
		}
		return nil, false, err
	}
	return c, true, nil
}

func serviceErr(err error) error {
	if ipc.IsUnavailable(err) {
		return fmt.Errorf("%w\n(is Dictation running? launch dictationd or open Dictation from the Start Menu)", err)
	}
	return err
}

func cmdClient(name string) error {
	c, err := client()
	if err != nil {
		return serviceErr(err)
	}
	defer c.Close()
	switch name {
	case "start":
		err = c.Start(ipc.ModeHold)
	case "stop":
		err = c.Stop()
	case "cancel":
		err = c.Cancel()
	}
	return serviceErr(err)
}

func listenService() error {
	c, err := client()
	if err != nil {
		return serviceErr(err)
	}
	defer c.Close()
	finished := make(chan dictation.Result, 1)
	failed := make(chan string, 1)
	unsubscribe, err := c.Subscribe(ipc.ServiceEvents{
		Events: dictation.Events{
			LiveText: func(s string) { fmt.Printf("\r\033[K… %s", lastChars(s, 100)) },
			Finished: func(r dictation.Result) { finished <- r },
			Error:    func(code, msg string) { failed <- code + ": " + msg },
		},
	})
	if err != nil {
		return err
	}
	defer unsubscribe()

	if err := c.Start(ipc.ModeListen); err != nil {
		return serviceErr(err)
	}
	fmt.Fprintln(os.Stderr, "listening; press Enter (or Ctrl+C) to stop")
	waitForStop()
	if err := c.Stop(); err != nil {
		return serviceErr(err)
	}
	select {
	case r := <-finished:
		fmt.Printf("\r\033[K%s\n\n  release-to-text:   %s\n", r.Text, ms(r.Timings.ReleaseToText))
		return nil
	case msg := <-failed:
		return errors.New(msg)
	case <-time.After(10 * time.Second):
		return errors.New("timed out waiting for the Transcript")
	}
}

func cmdStats() error {
	c, err := client()
	if err != nil {
		return serviceErr(err)
	}
	defer c.Close()
	st, err := c.Stats()
	if err != nil {
		return serviceErr(err)
	}
	state, _ := c.State()
	fmt.Printf("state:            %s\n", state)
	fmt.Printf("model:            %s\n", st.Model)
	fmt.Printf("resident memory:  %s\n", mb(st.RSS))
	if len(st.Latencies) == 0 {
		fmt.Println("recent latencies: none yet")
		return nil
	}
	parts := make([]string, len(st.Latencies))
	for i, l := range st.Latencies {
		parts[i] = fmt.Sprintf("%d", l.Milliseconds())
	}
	fmt.Printf("recent latencies: %s ms (release-to-text, oldest first)\n", strings.Join(parts, ", "))
	return nil
}

