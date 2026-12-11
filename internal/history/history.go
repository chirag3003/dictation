// Package history keeps completed Dictations in a local SQLite database, so
// nothing is lost and models can be compared by hand.
package history

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

// Entry is one completed Dictation.
type Entry struct {
	ID              int64
	Time            time.Time // when the Dictation finished
	Transcript      string    // raw speech-to-text output; empty for entries saved before it was kept
	Text            string    // final text after Cleanup and Formatting
	Model           string
	Latency         time.Duration // release-to-text
	InsertionMethod string        // commit, paste, clipboard-only, or empty
	TargetApp       string        // focused app at Insertion, or empty
	Style           string        // name of the Style Cleanup used, or empty
	// SpeechCloud and CleanupCloud are "Provider · model" for a stage that ran
	// in the Cloud; empty means Local (also for entries saved before this).
	SpeechCloud  string
	CleanupCloud string
}

// ErrNotFound is returned for an ID that is not in the history.
var ErrNotFound = errors.New("no such history entry")

// Store is the history database. It is safe for concurrent use.
type Store struct {
	db        *sql.DB
	retention time.Duration
}

const schema = `CREATE TABLE IF NOT EXISTS entries (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	time_ms INTEGER NOT NULL,
	text TEXT NOT NULL,
	model TEXT NOT NULL,
	latency_ms INTEGER NOT NULL,
	insertion_method TEXT NOT NULL,
	target_app TEXT NOT NULL,
	transcript TEXT NOT NULL DEFAULT '',
	style TEXT NOT NULL DEFAULT '',
	speech_cloud TEXT NOT NULL DEFAULT '',
	cleanup_cloud TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS entries_time ON entries(time_ms);`

// Open opens or creates the database at path. Entries older than retention
// are dropped; zero keeps them forever.
func Open(path string, retention time.Duration) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite3", "file:"+path+"?_busy_timeout=5000&_journal_mode=WAL")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, err
	}
	if err := migrate(db); err != nil {
		db.Close()
		return nil, err
	}
	s := &Store{db: db, retention: retention}
	if err := s.prune(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// migrate brings a database from an older schema up to date. Entries saved
// before Transcripts were kept get an empty Transcript: the raw text is gone.
// Entries saved before Styles get no Style.
func migrate(db *sql.DB) error {
	for _, col := range []string{"transcript", "style", "speech_cloud", "cleanup_cloud"} {
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('entries') WHERE name = ?`, col).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			continue
		}
		if _, err := db.Exec(`ALTER TABLE entries ADD COLUMN ` + col + ` TEXT NOT NULL DEFAULT ''`); err != nil {
			return err
		}
	}
	return nil
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

func (s *Store) prune() error {
	if s.retention <= 0 {
		return nil
	}
	_, err := s.db.Exec(`DELETE FROM entries WHERE time_ms < ?`, time.Now().Add(-s.retention).UnixMilli())
	return err
}

// Add stores e and returns its ID. e.ID is ignored.
func (s *Store) Add(e Entry) (int64, error) {
	res, err := s.db.Exec(`INSERT INTO entries (time_ms, text, model, latency_ms, insertion_method, target_app, transcript, style, speech_cloud, cleanup_cloud)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		e.Time.UnixMilli(), e.Text, e.Model, e.Latency.Milliseconds(), e.InsertionMethod, e.TargetApp, e.Transcript, e.Style, e.SpeechCloud, e.CleanupCloud)
	if err != nil {
		return 0, err
	}
	if err := s.prune(); err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

const columns = `id, time_ms, text, model, latency_ms, insertion_method, target_app, transcript, style, speech_cloud, cleanup_cloud`

func scan(row interface{ Scan(...any) error }) (Entry, error) {
	var e Entry
	var t, l int64
	err := row.Scan(&e.ID, &t, &e.Text, &e.Model, &l, &e.InsertionMethod, &e.TargetApp, &e.Transcript, &e.Style, &e.SpeechCloud, &e.CleanupCloud)
	e.Time = time.UnixMilli(t)
	e.Latency = time.Duration(l) * time.Millisecond
	return e, err
}

func (s *Store) query(q string, args ...any) ([]Entry, error) {
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	entries := []Entry{}
	for rows.Next() {
		e, err := scan(rows)
		if err != nil {
			return nil, err
		}
		entries = append(entries, e)
	}
	return entries, rows.Err()
}

// List returns up to limit entries, newest first.
func (s *Store) List(limit int) ([]Entry, error) {
	return s.query(`SELECT `+columns+` FROM entries ORDER BY time_ms DESC, id DESC LIMIT ?`, limit)
}

// Search returns up to limit entries whose text or Transcript contains query, ignoring
// ASCII case, newest first.
func (s *Store) Search(query string, limit int) ([]Entry, error) {
	esc := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(query)
	return s.query(`SELECT `+columns+` FROM entries WHERE (text LIKE ? ESCAPE '\' OR transcript LIKE ? ESCAPE '\')
		ORDER BY time_ms DESC, id DESC LIMIT ?`, "%"+esc+"%", "%"+esc+"%", limit)
}

// Get returns the entry with id.
func (s *Store) Get(id int64) (Entry, error) {
	e, err := scan(s.db.QueryRow(`SELECT `+columns+` FROM entries WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Entry{}, ErrNotFound
	}
	return e, err
}

// Delete removes the entry with id.
func (s *Store) Delete(id int64) error {
	res, err := s.db.Exec(`DELETE FROM entries WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
