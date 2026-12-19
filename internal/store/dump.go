package store

import (
	"database/sql"
	"errors"
	"time"
)

func (s *Store) migrateDumpState() error {
	_, err := s.DB.Exec(`CREATE TABLE IF NOT EXISTS dump_state (
		id INTEGER PRIMARY KEY CHECK (id = 1),
		last_success_at TEXT NOT NULL DEFAULT ''
	)`)
	return err
}

// Reader expone el pool de lectura para exportaciones que no deben bloquear
// las escrituras de SQLite.
func (s *Store) Reader() *sql.DB {
	return s.reader()
}

// LastDumpSuccess devuelve la fecha del último dump público subido con éxito.
func (s *Store) LastDumpSuccess() (time.Time, error) {
	var raw string
	err := s.reader().QueryRow(`SELECT last_success_at FROM dump_state WHERE id=1`).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, err
	}
	if raw == "" {
		return time.Time{}, nil
	}
	return time.Parse(time.RFC3339, raw)
}

// SetDumpSuccess registra la fecha del último dump público subido con éxito.
func (s *Store) SetDumpSuccess(t time.Time) error {
	_, err := s.DB.Exec(`INSERT INTO dump_state (id, last_success_at) VALUES (1, ?)
		ON CONFLICT(id) DO UPDATE SET last_success_at = excluded.last_success_at`,
		t.UTC().Format(time.RFC3339))
	return err
}
