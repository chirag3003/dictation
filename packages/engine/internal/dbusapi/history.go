package dbusapi

import (
	"errors"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/chirag3003/dictation/internal/history"
	"github.com/chirag3003/dictation/internal/ipc"
)

const (
	errHistoryOff = Interface + ".Error.HistoryOff"
	errNotFound   = Interface + ".Error.NotFound"
)

// ErrHistoryOff is returned by the history methods when History is turned
// off in the config.
var ErrHistoryOff = ipc.ErrHistoryOff

// HistoryStore is the History the server exposes: in practice a
// *history.Store.
type HistoryStore interface {
	List(limit int) ([]history.Entry, error)
	Search(query string, limit int) ([]history.Entry, error)
	Get(id int64) (history.Entry, error)
	Delete(id int64) error
}

// SetHistory exposes h through the history methods; nil means History is
// off.
func (s *Server) SetHistory(h HistoryStore) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.history = h
}

// wireEntry is a history.Entry on the bus: (xxsssussssss) — id, time in Unix
// ms, final text, model, release-to-text latency in ms, insertion method,
// target app, Transcript, Style, Cloud speech, Cloud Cleanup.
type wireEntry struct {
	ID              int64
	TimeMs          int64
	Text            string
	Model           string
	LatencyMs       uint32
	InsertionMethod string
	TargetApp       string
	Transcript      string
	Style           string
	SpeechCloud     string
	CleanupCloud    string
}

func toWire(e history.Entry) wireEntry {
	return wireEntry{e.ID, e.Time.UnixMilli(), e.Text, e.Model, uint32(e.Latency / time.Millisecond), e.InsertionMethod, e.TargetApp, e.Transcript, e.Style, e.SpeechCloud, e.CleanupCloud}
}

func fromWire(w wireEntry) history.Entry {
	return history.Entry{
		ID: w.ID, Time: time.UnixMilli(w.TimeMs), Text: w.Text, Model: w.Model,
		Latency: time.Duration(w.LatencyMs) * time.Millisecond, InsertionMethod: w.InsertionMethod, TargetApp: w.TargetApp,
		Transcript: w.Transcript, Style: w.Style, SpeechCloud: w.SpeechCloud, CleanupCloud: w.CleanupCloud,
	}
}

func (m methods) history() (HistoryStore, *dbus.Error) {
	if _, derr := m.backend(); derr != nil {
		return nil, derr
	}
	m.s.mu.RLock()
	defer m.s.mu.RUnlock()
	if m.s.history == nil {
		return nil, dbus.NewError(errHistoryOff, []any{ErrHistoryOff.Error()})
	}
	return m.s.history, nil
}

func historyErr(err error) *dbus.Error {
	if errors.Is(err, history.ErrNotFound) {
		return dbus.NewError(errNotFound, []any{err.Error()})
	}
	return toDBus(err)
}

func entriesReply(es []history.Entry, err error) ([]wireEntry, *dbus.Error) {
	if err != nil {
		return nil, historyErr(err)
	}
	out := make([]wireEntry, len(es))
	for i, e := range es {
		out[i] = toWire(e)
	}
	return out, nil
}

// ListHistory returns up to limit History entries, newest first.
func (m methods) ListHistory(limit uint32) ([]wireEntry, *dbus.Error) {
	h, derr := m.history()
	if derr != nil {
		return nil, derr
	}
	return entriesReply(h.List(int(limit)))
}

// SearchHistory returns up to limit History entries containing query.
func (m methods) SearchHistory(query string, limit uint32) ([]wireEntry, *dbus.Error) {
	h, derr := m.history()
	if derr != nil {
		return nil, derr
	}
	return entriesReply(h.Search(query, int(limit)))
}

// GetHistory returns one History entry.
func (m methods) GetHistory(id int64) (wireEntry, *dbus.Error) {
	h, derr := m.history()
	if derr != nil {
		return wireEntry{}, derr
	}
	e, err := h.Get(id)
	if err != nil {
		return wireEntry{}, historyErr(err)
	}
	return toWire(e), nil
}

// DeleteHistory removes one History entry.
func (m methods) DeleteHistory(id int64) *dbus.Error {
	h, derr := m.history()
	if derr != nil {
		return derr
	}
	return historyErr(h.Delete(id))
}

func historyFromDBus(err error) error {
	var derr dbus.Error
	if errors.As(err, &derr) {
		switch derr.Name {
		case errHistoryOff:
			return ErrHistoryOff
		case errNotFound:
			return history.ErrNotFound
		}
	}
	return fromDBus(err)
}

func (c *Client) entries(method string, args ...any) ([]history.Entry, error) {
	var ws []wireEntry
	if err := c.call(method, args...).Store(&ws); err != nil {
		return nil, historyFromDBus(err)
	}
	es := make([]history.Entry, len(ws))
	for i, w := range ws {
		es[i] = fromWire(w)
	}
	return es, nil
}

// History returns up to limit History entries, newest first.
func (c *Client) History(limit int) ([]history.Entry, error) {
	return c.entries("ListHistory", uint32(limit))
}

// SearchHistory returns up to limit History entries containing query.
func (c *Client) SearchHistory(query string, limit int) ([]history.Entry, error) {
	return c.entries("SearchHistory", query, uint32(limit))
}

// GetHistory returns one History entry.
func (c *Client) GetHistory(id int64) (history.Entry, error) {
	var w wireEntry
	if err := c.call("GetHistory", id).Store(&w); err != nil {
		return history.Entry{}, historyFromDBus(err)
	}
	return fromWire(w), nil
}

// DeleteHistory removes one History entry.
func (c *Client) DeleteHistory(id int64) error {
	return historyFromDBus(c.call("DeleteHistory", id).Err)
}
