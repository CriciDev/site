package analytics

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"time"
)

type Store struct {
	db *sql.DB
}

func NewStore(db *sql.DB) *Store {
	return &Store{db: db}
}

func (s *Store) DB() *sql.DB { return s.db }

func (s *Store) Ingest(ctx context.Context, event Event, receivedAt time.Time) error {
	if err := event.Validate(); err != nil {
		return errors.Join(ErrInvalidEvent, err)
	}
	path := trackedPath(event.Path)
	if path == "" {
		return ErrUntrackedPath
	}
	if event.ID == "" {
		event.ID = rand.Text()
	}
	var target any
	if event.Type == EventClick {
		target = clickTarget(event.Target)
	}
	timestamp := receivedAt.UTC().Format(time.RFC3339Nano)

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO sessions (id, path, started_at, last_seen_at)
		VALUES (?, ?, ?, ?) ON CONFLICT(id) DO NOTHING`, event.SessionID, path, timestamp, timestamp); err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `
		INSERT INTO events (id, type, session_id, path, target, duration_ms, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?) ON CONFLICT(id) DO NOTHING`,
		event.ID, event.Type, event.SessionID, path, target, event.DurationMS, timestamp)
	if err != nil {
		return err
	}
	inserted, err := result.RowsAffected()
	if err != nil || inserted == 0 {
		return err
	}
	var end any
	if event.Type == EventSessionEnd {
		end = timestamp
	}
	// A later visit can arrive before an earlier page's final delivery.
	if _, err := tx.ExecContext(ctx, `
		UPDATE sessions SET
			path = CASE WHEN sequence <= ? THEN ? ELSE path END,
			last_seen_at = CASE WHEN julianday(last_seen_at) <= julianday(?) THEN ? ELSE last_seen_at END,
			ended_at = CASE WHEN sequence <= ? THEN ? ELSE ended_at END,
			duration_ms = max(duration_ms, ?), sequence = max(sequence, ?)
		WHERE id = ?`, event.Sequence, path, timestamp, timestamp, event.Sequence, end, event.DurationMS, event.Sequence, event.SessionID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) Health(ctx context.Context) error {
	return s.db.PingContext(ctx)
}
