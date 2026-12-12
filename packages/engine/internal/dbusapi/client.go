package dbusapi

import (
	"errors"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/chirag3003/dictation/internal/dictation"
)

// Client talks to the background service.
type Client struct {
	conn *dbus.Conn
	obj  dbus.BusObject
}

// NewClient returns a client using conn.
func NewClient(conn *dbus.Conn) *Client {
	return &Client{conn: conn, obj: conn.Object(BusName, Path)}
}

// ErrNotListening is returned by Stop when no Dictation is in progress.
var ErrNotListening = dictation.ErrNotListening

// ErrNotReady is returned while the service is still loading its model.
var ErrNotReady = errors.New("service is still loading")

func (c *Client) call(method string, args ...any) *dbus.Call {
	return c.obj.Call(Interface+"."+method, 0, args...)
}

func fromDBus(err error) error {
	var derr dbus.Error
	if errors.As(err, &derr) {
		switch derr.Name {
		case errNotListening:
			return ErrNotListening
		case errNotReady:
			return ErrNotReady
		}
	}
	return err
}

// Start begins a Dictation in ModeHold or ModeListen.
func (c *Client) Start(mode string) error { return fromDBus(c.call("Start", mode).Err) }

// Stop ends the current Dictation; the result arrives as a Finished event.
func (c *Client) Stop() error { return fromDBus(c.call("Stop").Err) }

// Cancel discards the current Dictation.
func (c *Client) Cancel() error { return fromDBus(c.call("Cancel").Err) }

// SetPaused pauses or resumes Dictation.
func (c *Client) SetPaused(on bool) error { return fromDBus(c.call("SetPaused", on).Err) }

// Sounds reports whether the start and stop sounds are on.
func (c *Client) Sounds() (bool, error) {
	var on bool
	err := c.call("GetSounds").Store(&on)
	return on, fromDBus(err)
}

// CleanupStatus reports the state of the Cleanup LLM ("" while off).
func (c *Client) CleanupStatus() (string, error) {
	var st string
	err := c.call("GetCleanupStatus").Store(&st)
	return st, fromDBus(err)
}

// LiveTextInApp reports whether Live text is shown inside the focused
// field (experimental).
func (c *Client) LiveTextInApp() (bool, error) {
	var on bool
	err := c.call("GetLiveTextInApp").Store(&on)
	return on, fromDBus(err)
}

// State returns the service's state.
func (c *Client) State() (dictation.State, error) {
	var s string
	err := c.call("GetState").Store(&s)
	return dictation.State(s), fromDBus(err)
}

// Stats describe the running service.
type Stats struct {
	RSS       int64 // resident memory in bytes
	Model     string
	Latencies []time.Duration // recent release-to-text, oldest first
}

// Stats fetches the service's stats.
func (c *Client) Stats() (Stats, error) {
	var rss uint64
	var model string
	var ms []uint32
	if err := c.call("GetStats").Store(&rss, &model, &ms); err != nil {
		return Stats{}, fromDBus(err)
	}
	st := Stats{RSS: int64(rss), Model: model}
	for _, m := range ms {
		st.Latencies = append(st.Latencies, time.Duration(m)*time.Millisecond)
	}
	return st, nil
}

// Subscribe delivers the service's signals to ev until the returned
// function is called. Callbacks run on one goroutine, in signal order.
func (c *Client) Subscribe(ev dictation.Events) (func(), error) {
	opts := []dbus.MatchOption{dbus.WithMatchObjectPath(Path), dbus.WithMatchInterface(Interface)}
	if err := c.conn.AddMatchSignal(opts...); err != nil {
		return nil, err
	}
	ch := make(chan *dbus.Signal, 64)
	c.conn.Signal(ch)
	done := make(chan struct{})
	go func() {
		for {
			select {
			case <-done:
				return
			case sig := <-ch:
				if sig.Path == Path {
					dispatch(sig, ev)
				}
			}
		}
	}()
	return func() {
		c.conn.RemoveSignal(ch)
		_ = c.conn.RemoveMatchSignal(opts...)
		close(done)
	}, nil
}

func dispatch(sig *dbus.Signal, ev dictation.Events) {
	b := sig.Body
	switch sig.Name {
	case Interface + ".StateChanged":
		if s, ok := arg[string](b, 0); ok && ev.StateChanged != nil {
			ev.StateChanged(dictation.State(s))
		}
	case Interface + ".Level":
		if r, ok := arg[float64](b, 0); ok && ev.Level != nil {
			ev.Level(r)
		}
	case Interface + ".LiveText":
		if s, ok := arg[string](b, 0); ok && ev.LiveText != nil {
			ev.LiveText(s)
		}
	case Interface + ".DictationFinished":
		id, ok1 := arg[uint64](b, 0)
		text, ok2 := arg[string](b, 1)
		method, ok3 := arg[string](b, 2)
		ms, ok4 := arg[uint32](b, 3)
		if ok1 && ok2 && ok3 && ok4 && ev.Finished != nil {
			ev.Finished(dictation.Result{
				ID: id, Text: text, InsertionMethod: method,
				Timings: dictation.Timings{ReleaseToText: time.Duration(ms) * time.Millisecond},
			})
		}
	case Interface + ".Error":
		code, ok1 := arg[string](b, 0)
		msg, ok2 := arg[string](b, 1)
		if ok1 && ok2 && ev.Error != nil {
			ev.Error(code, msg)
		}
	}
}

func arg[T any](body []any, i int) (T, bool) {
	var zero T
	if i >= len(body) {
		return zero, false
	}
	v, ok := body[i].(T)
	return v, ok
}
