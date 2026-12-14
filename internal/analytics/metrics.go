package analytics

import (
	"context"
	"database/sql"
	"errors"
	"sort"
	"time"
)

type PageCount struct {
	Path  string
	Views int64
}

type Summary struct {
	Sessions       int64
	Pageviews      int64
	WhatsAppClicks int64
	Pages          []PageCount
}

func (s *Store) Summary(ctx context.Context, since time.Time) (Summary, error) {
	var summary Summary
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return Summary{}, err
	}
	defer tx.Rollback()

	cutoff := since.UTC().Format(time.RFC3339Nano)
	if err := tx.QueryRowContext(ctx, `
		SELECT count(DISTINCT session_id),
		       count(CASE WHEN type = 'click' AND (target = 'whatsapp' OR target GLOB 'cta_join_*') THEN 1 END)
		FROM events WHERE julianday(created_at) >= julianday(?)`, cutoff).Scan(&summary.Sessions, &summary.WhatsAppClicks); err != nil {
		return Summary{}, err
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT path, count(*) FROM events
		WHERE type = 'pageview' AND julianday(created_at) >= julianday(?) GROUP BY path`, cutoff)
	if err != nil {
		return Summary{}, err
	}
	defer rows.Close()
	pages := make(map[string]int64)
	for rows.Next() {
		var raw string
		var count int64
		if err := rows.Scan(&raw, &count); err != nil {
			return Summary{}, err
		}
		if path := trackedPath(raw); path != "" {
			pages[path] += count
			summary.Pageviews += count
		}
	}
	if err := rows.Err(); err != nil {
		return Summary{}, err
	}
	if err := tx.Commit(); err != nil {
		return Summary{}, err
	}
	for path, count := range pages {
		summary.Pages = append(summary.Pages, PageCount{Path: path, Views: count})
	}
	sort.Slice(summary.Pages, func(i, j int) bool {
		a, b := summary.Pages[i], summary.Pages[j]
		if a.Views == b.Views {
			return a.Path < b.Path
		}
		return a.Views > b.Views
	})
	if len(summary.Pages) > 10 {
		summary.Pages = summary.Pages[:10]
	}
	return summary, nil
}

func (s *Store) Purge(ctx context.Context, before time.Time) (int64, error) {
	if before.IsZero() || before.After(time.Now()) {
		return 0, errors.New("invalid analytics retention cutoff")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	count, err := PurgeBefore(ctx, tx, before)
	if err != nil {
		return 0, err
	}
	return count, tx.Commit()
}

// PurgeBefore deletes expired analytics in the caller's retention transaction.
func PurgeBefore(ctx context.Context, tx *sql.Tx, before time.Time) (int64, error) {
	cutoff := before.UTC().Format(time.RFC3339Nano)
	result, err := tx.ExecContext(ctx, `DELETE FROM events
		WHERE julianday(created_at) < julianday(?) OR julianday(created_at) IS NULL`, cutoff)
	if err != nil {
		return 0, err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `
		DELETE FROM sessions WHERE (julianday(last_seen_at) < julianday(?) OR julianday(last_seen_at) IS NULL)
		AND NOT EXISTS (SELECT 1 FROM events WHERE session_id = sessions.id)`, cutoff); err != nil {
		return 0, err
	}
	return count, nil
}
