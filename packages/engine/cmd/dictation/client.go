//go:build linux

package main

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/chirag3003/dictation/internal/dbusapi"
	"github.com/chirag3003/dictation/internal/dictation"
)

func client() (*dbusapi.Client, error) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, fmt.Errorf("connecting to the session bus: %w", err)
	}
	c := dbusapi.NewClient(conn)
	// The service may have just been started by D-Bus activation and still
	// be loading its model.
	deadline := time.Now().Add(20 * time.Second)
	for {
		_, err := c.State()
		if !errors.Is(err, dbusapi.ErrNotReady) || time.Now().After(deadline) {
			return c, nil
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// runningClient connects to the service only if it is already running, so
// the call does not D-Bus-activate it.
func runningClient() (*dbusapi.Client, bool, error) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, false, fmt.Errorf("connecting to the session bus: %w", err)
	}
	var has bool
	if err := conn.BusObject().Call("org.freedesktop.DBus.NameHasOwner", 0, dbusapi.BusName).Store(&has); err != nil {
		return nil, false, err
	}
	if !has {
		return nil, false, nil
	}
	c, err := client()
	return c, err == nil, err
}

// serviceErr adds a hint when the service cannot be reached.
func serviceErr(err error) error {
	var derr dbus.Error
	if errors.As(err, &derr) && strings.HasPrefix(derr.Name, "org.freedesktop.DBus.Error.") {
		return fmt.Errorf("%w\n(is the service running? try: systemctl --user start dictationd)", err)
	}
	return err
}

func cmdClient(name string) error {
	c, err := client()
	if err != nil {
		return err
	}
	switch name {
	case "start":
		err = c.Start(dbusapi.ModeHold)
	case "stop":
		err = c.Stop()
	case "cancel":
		err = c.Cancel()
	}
	return serviceErr(err)
}

// listenService runs a Dictation through the service and prints its signals.
func listenService() error {
	c, err := client()
	if err != nil {
		return err
	}
	finished := make(chan dictation.Result, 1)
	failed := make(chan string, 1)
	unsubscribe, err := c.Subscribe(dictation.Events{
		LiveText: func(s string) { fmt.Printf("\r\033[K… %s", lastChars(s, 100)) },
		Finished: func(r dictation.Result) { finished <- r },
		Error:    func(code, msg string) { failed <- code + ": " + msg },
	})
	if err != nil {
		return err
	}
	defer unsubscribe()

	if err := c.Start(dbusapi.ModeListen); err != nil {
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
		return err
	}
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
