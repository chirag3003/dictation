package hub

import (
	"errors"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/chirag3003/dictation/internal/dbusapi"
	"github.com/chirag3003/dictation/internal/history"
)

type fakeService struct {
	entries  []history.Entry
	err      error
	query    string
	deleted  []int64
	inserted []string
	method   string
	insErr   error
}

func (f *fakeService) History(limit int) ([]history.Entry, error) { return f.entries, f.err }
func (f *fakeService) SearchHistory(q string, limit int) ([]history.Entry, error) {
	f.query = q
	return f.entries, f.err
}
func (f *fakeService) GetHistory(id int64) (history.Entry, error) {
	if f.err != nil {
		return history.Entry{}, f.err
	}
	for _, e := range f.entries {
		if e.ID == id {
			return e, nil
		}
	}
	return history.Entry{}, history.ErrNotFound
}
func (f *fakeService) DeleteHistory(id int64) error {
	f.deleted = append(f.deleted, id)
	return f.err
}
func (f *fakeService) Insert(text string) (string, error) {
	f.inserted = append(f.inserted, text)
	return f.method, f.insErr
}

var entry = history.Entry{
	ID: 7, Time: time.UnixMilli(1700000000000), Text: "hello world", Model: "nemotron",
	Latency: 180 * time.Millisecond, InsertionMethod: "commit", TargetApp: "org.gnome.TextEditor", Transcript: "hello world um",
	SpeechCloud: "P · m", CleanupCloud: "Q · big",
}

func TestListMapsEntries(t *testing.T) {
	f := &fakeService{entries: []history.Entry{entry}}
	h := NewHistory(f, f)
	page, err := h.List("")
	if err != nil {
		t.Fatal(err)
	}
	if page.State != StateOK || len(page.Entries) != 1 {
		t.Fatalf("got %+v", page)
	}
	got := page.Entries[0]
	want := Entry{ID: 7, TimeMs: 1700000000000, Text: "hello world", Model: "nemotron", LatencyMs: 180, InsertionMethod: "commit", TargetApp: "org.gnome.TextEditor", Transcript: "hello world um", SpeechCloud: "P · m", CleanupCloud: "Q · big"}
	if got != want {
		t.Fatalf("got %+v want %+v", got, want)
	}
}

func TestListSearchesWithTrimmedQuery(t *testing.T) {
	f := &fakeService{}
	h := NewHistory(f, f)
	if _, err := h.List("  hello "); err != nil {
		t.Fatal(err)
	}
	if f.query != "hello" {
		t.Fatalf("query %q", f.query)
	}
}

func TestListStates(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want string
	}{
		{dbus.Error{Name: "org.freedesktop.DBus.Error.ServiceUnknown"}, StateServiceDown},
		{dbus.Error{Name: "org.freedesktop.DBus.Error.NameHasNoOwner"}, StateServiceDown},
		{dbusapi.ErrHistoryOff, StateHistoryOff},
		{dbusapi.ErrNotReady, StateLoading},
	} {
		f := &fakeService{err: tc.err}
		page, err := NewHistory(f, f).List("")
		if err != nil || page.State != tc.want {
			t.Errorf("%v: got %+v, %v; want state %s", tc.err, page, err, tc.want)
		}
	}
}

func TestListOtherErrorPropagates(t *testing.T) {
	f := &fakeService{err: errors.New("boom")}
	if _, err := NewHistory(f, f).List(""); err == nil {
		t.Fatal("want error")
	}
}

func TestNoBusIsServiceDown(t *testing.T) {
	page, err := NewHistory(nil, nil).List("")
	if err != nil || page.State != StateServiceDown {
		t.Fatalf("got %+v, %v", page, err)
	}
}

func TestDelete(t *testing.T) {
	f := &fakeService{}
	if err := NewHistory(f, f).Delete(7); err != nil {
		t.Fatal(err)
	}
	if len(f.deleted) != 1 || f.deleted[0] != 7 {
		t.Fatalf("deleted %v", f.deleted)
	}
}

func TestReinsertHidesThenInserts(t *testing.T) {
	f := &fakeService{entries: []history.Entry{entry}, method: "paste"}
	h := NewHistory(f, f)
	var order []string
	h.BeforeInsert = func() { order = append(order, "hide") }
	m, err := h.Reinsert(7)
	if err != nil || m != "paste" {
		t.Fatalf("got %q, %v", m, err)
	}
	if len(order) != 1 || len(f.inserted) != 1 || f.inserted[0] != "hello world" {
		t.Fatalf("order %v inserted %v", order, f.inserted)
	}
}

func TestReinsertUnknownID(t *testing.T) {
	f := &fakeService{}
	h := NewHistory(f, f)
	h.BeforeInsert = func() { t.Fatal("must not hide for a missing entry") }
	if _, err := h.Reinsert(1); !errors.Is(err, history.ErrNotFound) {
		t.Fatalf("got %v", err)
	}
}

func TestTextOf(t *testing.T) {
	f := &fakeService{entries: []history.Entry{entry}}
	s, err := NewHistory(f, f).Text(7)
	if err != nil || s != "hello world" {
		t.Fatalf("got %q, %v", s, err)
	}
}

func TestTranscriptReturnsRawText(t *testing.T) {
	f := &fakeService{entries: []history.Entry{entry}}
	h := NewHistory(f, f)
	got, err := h.Transcript(7)
	if err != nil || got != "hello world um" {
		t.Fatalf("Transcript = %q, %v", got, err)
	}
	if text, _ := h.Text(7); text != "hello world" {
		t.Fatalf("Text = %q", text)
	}
}
