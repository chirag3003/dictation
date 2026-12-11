package history_test

import (
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/chirag3003/dictation/internal/history"
	_ "github.com/mattn/go-sqlite3"
)

func open(t *testing.T, retention time.Duration) *history.Store {
	t.Helper()
	s, err := history.Open(filepath.Join(t.TempDir(), "sub", "history.db"), retention)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func entry(text string, at time.Time) history.Entry {
	return history.Entry{
		Time: at, Text: text, Model: "m1", Latency: 180 * time.Millisecond,
		InsertionMethod: "commit", TargetApp: "org.gnome.TextEditor",
	}
}

func TestAddedEntriesComeBackNewestFirst(t *testing.T) {
	s := open(t, 0)
	now := time.Now()
	id1, err := s.Add(entry("hello world", now.Add(-time.Minute)))
	if err != nil {
		t.Fatal(err)
	}
	id2, _ := s.Add(entry("second one", now))

	got, err := s.List(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].ID != id2 || got[1].ID != id1 {
		t.Fatalf("List = %+v", got)
	}
	e := got[1]
	if e.Text != "hello world" || e.Model != "m1" || e.Latency != 180*time.Millisecond ||
		e.InsertionMethod != "commit" || e.TargetApp != "org.gnome.TextEditor" ||
		!e.Time.Equal(now.Add(-time.Minute).Truncate(time.Millisecond)) {
		t.Fatalf("entry = %+v", e)
	}
	if got, _ := s.List(1); len(got) != 1 || got[0].ID != id2 {
		t.Fatalf("List(1) = %+v", got)
	}
}

func TestSearchGetDelete(t *testing.T) {
	s := open(t, 0)
	now := time.Now()
	s.Add(entry("buy milk", now))
	id, _ := s.Add(entry("Call 50% of MOM", now))

	got, err := s.Search("mom", 10)
	if err != nil || len(got) != 1 || got[0].ID != id {
		t.Fatalf("Search = %+v, %v", got, err)
	}
	if got, _ := s.Search("50%", 10); len(got) != 1 {
		t.Fatalf("Search with %% = %+v", got)
	}
	if got, _ := s.Search("_", 10); len(got) != 0 {
		t.Fatalf("Search(_) matched %+v", got)
	}
	e, err := s.Get(id)
	if err != nil || e.Text != "Call 50% of MOM" {
		t.Fatalf("Get = %+v, %v", e, err)
	}
	if err := s.Delete(id); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(id); !errors.Is(err, history.ErrNotFound) {
		t.Fatalf("Get after Delete = %v, want ErrNotFound", err)
	}
	if err := s.Delete(id); !errors.Is(err, history.ErrNotFound) {
		t.Fatalf("second Delete = %v, want ErrNotFound", err)
	}
}

func TestRetentionDropsOldEntries(t *testing.T) {
	s := open(t, 24*time.Hour)
	now := time.Now()
	s.Add(entry("old", now.Add(-48*time.Hour)))
	s.Add(entry("new", now))
	got, _ := s.List(10)
	if len(got) != 1 || got[0].Text != "new" {
		t.Fatalf("List = %+v", got)
	}
}

func TestEntriesSurviveReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.db")
	s, err := history.Open(path, 0)
	if err != nil {
		t.Fatal(err)
	}
	s.Add(entry("kept", time.Now()))
	s.Close()
	s, err = history.Open(path, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if got, _ := s.List(10); len(got) != 1 {
		t.Fatalf("List after reopen = %+v", got)
	}
}

func TestTranscriptIsKeptBesideFinalText(t *testing.T) {
	s := open(t, 0)
	e := entry("Hello, world.", time.Now())
	e.Transcript = "hello world"
	id, err := s.Add(e)
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.Get(id)
	if err != nil || got.Transcript != "hello world" || got.Text != "Hello, world." {
		t.Fatalf("Get = %+v, %v", got, err)
	}
}

func TestSearchMatchesTranscript(t *testing.T) {
	s := open(t, 0)
	e := entry("Final text.", time.Now())
	e.Transcript = "um raw words"
	s.Add(e)
	if got, _ := s.Search("raw words", 10); len(got) != 1 {
		t.Fatalf("Search = %+v", got)
	}
}

func TestOpenMigratesHistoryWithoutTranscripts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.db")
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`CREATE TABLE entries (
		id INTEGER PRIMARY KEY AUTOINCREMENT, time_ms INTEGER NOT NULL, text TEXT NOT NULL,
		model TEXT NOT NULL, latency_ms INTEGER NOT NULL, insertion_method TEXT NOT NULL,
		target_app TEXT NOT NULL);
		INSERT INTO entries (time_ms, text, model, latency_ms, insertion_method, target_app)
		VALUES (1700000000000, 'old note', 'm', 100, 'commit', '');`)
	db.Close()
	if err != nil {
		t.Fatal(err)
	}
	s, err := history.Open(path, 0)
	if err != nil {
		t.Fatalf("Open old db: %v", err)
	}
	defer s.Close()
	got, err := s.List(10)
	if err != nil || len(got) != 1 || got[0].Text != "old note" || got[0].Transcript != "" {
		t.Fatalf("List = %+v, %v", got, err)
	}
	e := entry("new", time.Now())
	e.Transcript = "raw"
	if _, err := s.Add(e); err != nil {
		t.Fatalf("Add after migration: %v", err)
	}
}

func TestEntriesRecordTheirStyle(t *testing.T) {
	s := open(t, 0)
	e := entry("hey", time.Now())
	e.Style = "Chat"
	id, err := s.Add(e)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := s.Get(id); err != nil || got.Style != "Chat" {
		t.Fatalf("Get = %+v, %v", got, err)
	}
}

func TestOpenMigratesHistoryWithoutStyles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.db")
	db, _ := sql.Open("sqlite3", path)
	_, err := db.Exec(`CREATE TABLE entries (
		id INTEGER PRIMARY KEY AUTOINCREMENT, time_ms INTEGER NOT NULL, text TEXT NOT NULL,
		model TEXT NOT NULL, latency_ms INTEGER NOT NULL, insertion_method TEXT NOT NULL,
		target_app TEXT NOT NULL, transcript TEXT NOT NULL DEFAULT '');
		INSERT INTO entries (time_ms, text, model, latency_ms, insertion_method, target_app)
		VALUES (1700000000000, 'old note', 'm', 100, 'commit', '');`)
	db.Close()
	if err != nil {
		t.Fatal(err)
	}
	s, err := history.Open(path, 0)
	if err != nil {
		t.Fatalf("Open old db: %v", err)
	}
	defer s.Close()
	if got, err := s.List(10); err != nil || len(got) != 1 || got[0].Style != "" || got[0].SpeechCloud != "" {
		t.Fatalf("List = %+v, %v", got, err)
	}
}

func TestEntriesRecordTheirCloudStages(t *testing.T) {
	s := open(t, 0)
	e := entry("hey", time.Now())
	e.SpeechCloud, e.CleanupCloud = "P · m", "Q · big"
	id, err := s.Add(e)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := s.Get(id); err != nil || got.SpeechCloud != "P · m" || got.CleanupCloud != "Q · big" {
		t.Fatalf("Get = %+v, %v", got, err)
	}
}
