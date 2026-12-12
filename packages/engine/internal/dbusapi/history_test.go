package dbusapi_test

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/chirag3003/dictation/internal/dbusapi"
	"github.com/chirag3003/dictation/internal/dictation"
	"github.com/chirag3003/dictation/internal/history"
)

func TestHistoryMethods(t *testing.T) {
	srv, c := serve(t, &fakeBackend{state: dictation.Idle})
	if _, err := c.History(10); !errors.Is(err, dbusapi.ErrHistoryOff) {
		t.Fatalf("History with no store = %v, want ErrHistoryOff", err)
	}

	store, err := history.Open(filepath.Join(t.TempDir(), "h.db"), 0)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	at := time.UnixMilli(1_700_000_000_000)
	store.Add(history.Entry{Time: at, Text: "first note", Model: "m", Latency: 150 * time.Millisecond})
	id, _ := store.Add(history.Entry{Time: at.Add(time.Second), Text: "second", Model: "m",
		Latency: 200 * time.Millisecond, InsertionMethod: "paste", TargetApp: "kitty", Transcript: "uh second", SpeechCloud: "P · m", CleanupCloud: "Q · big"})
	srv.SetHistory(store)

	list, err := c.History(10)
	if err != nil || len(list) != 2 || list[0].ID != id {
		t.Fatalf("History = %+v, %v", list, err)
	}
	want := history.Entry{ID: id, Time: at.Add(time.Second), Text: "second", Model: "m",
		Latency: 200 * time.Millisecond, InsertionMethod: "paste", TargetApp: "kitty", Transcript: "uh second", SpeechCloud: "P · m", CleanupCloud: "Q · big"}
	if !list[0].Time.Equal(want.Time) {
		t.Fatalf("time = %v, want %v", list[0].Time, want.Time)
	}
	list[0].Time = want.Time
	if list[0] != want {
		t.Fatalf("entry = %+v, want %+v", list[0], want)
	}
	found, err := c.SearchHistory("NOTE", 10)
	if err != nil || len(found) != 1 || found[0].Text != "first note" {
		t.Fatalf("SearchHistory = %+v, %v", found, err)
	}
	if e, err := c.GetHistory(id); err != nil || e.Text != "second" {
		t.Fatalf("GetHistory = %+v, %v", e, err)
	}
	if err := c.DeleteHistory(id); err != nil {
		t.Fatalf("DeleteHistory: %v", err)
	}
	if _, err := c.GetHistory(id); !errors.Is(err, history.ErrNotFound) {
		t.Fatalf("GetHistory after delete = %v, want ErrNotFound", err)
	}
}
