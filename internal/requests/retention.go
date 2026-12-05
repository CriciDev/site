package requests

import (
	"context"
	"database/sql"
	"time"

	"cricidev/site/internal/auth"
)

type policy struct {
	Category, Label string
	Days            int
}

var otherPolicies = []option{
	{"analytics", "Analytics brutos"},
	{"quarantine", "Mídia em quarentena"},
	{"notifications", "Notificações e entregas concluídas"},
}

func (s *Store) RetentionDays(ctx context.Context, category string) (int, error) {
	var days int
	err := s.db.QueryRowContext(ctx, `SELECT days FROM retention_policies WHERE category = ?`, category).Scan(&days)
	return days, err
}

func (s *Store) retention(ctx context.Context) ([]policy, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT category, days FROM retention_policies ORDER BY category`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []policy
	for rows.Next() {
		var item policy
		if err := rows.Scan(&item.Category, &item.Days); err != nil {
			return nil, err
		}
		item.Label = label(kinds, item.Category)
		if item.Label == "" {
			item.Label = label(otherPolicies, item.Category)
		}
		if item.Label != "" {
			result = append(result, item)
		}
	}
	return result, rows.Err()
}

func (s *Store) setRetention(ctx context.Context, user auth.User, category string, days int) error {
	if days < 1 || days > 3650 || (label(kinds, category) == "" && label(otherPolicies, category) == "") {
		return invalid("Escolha uma categoria válida e um prazo entre 1 e 3.650 dias.")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	actor, err := activeUser(ctx, tx, user.ID)
	if err != nil {
		return err
	}
	if actor.Role != auth.Admin {
		return ErrDenied
	}
	var prior int
	if err := tx.QueryRowContext(ctx, `SELECT days FROM retention_policies WHERE category = ?`, category).Scan(&prior); err != nil {
		return err
	}
	if prior == days {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `UPDATE retention_policies SET days = ? WHERE category = ?`, days, category); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO retention_policy_history(category, previous_days, days, author_id)
		VALUES (?, ?, ?, ?)`, category, prior, days, actor.ID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) Purge(ctx context.Context, now time.Time) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO request_erasure_log(request_uid, erased_at)
		SELECT q.uid, ? FROM admin_requests q JOIN retention_policies p ON p.category = q.type
		WHERE q.status IN ('closed', 'rejected') AND q.closed_at <= ? - p.days * 86400
		AND COALESCE(q.hold_until, 0) <= ?`, now.Unix(), now.Unix(), now.Unix()); err != nil {
		return 0, err
	}
	count, err := eraseMarked(ctx, tx)
	if err != nil {
		return 0, err
	}
	var days int
	if err := tx.QueryRowContext(ctx, `SELECT days FROM retention_policies WHERE category = 'notifications'`).Scan(&days); err != nil {
		return 0, err
	}
	cutoff := now.AddDate(0, 0, -days).Unix()
	if _, err := tx.ExecContext(ctx, `DELETE FROM request_notifications WHERE read_at <= ?
		AND request_id IN (SELECT id FROM admin_requests WHERE status IN ('closed', 'rejected'))`, cutoff); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM email_outbox WHERE COALESCE(sent_at, failed_at) <= ?
		AND request_id IN (SELECT id FROM admin_requests WHERE status IN ('closed', 'rejected'))`, cutoff); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO retention_runs(executed_at, erased_requests) VALUES (?, ?)`,
		now.Unix(), count); err != nil {
		return 0, err
	}
	return count, tx.Commit()
}

func eraseMarked(ctx context.Context, tx *sql.Tx) (int64, error) {
	result, err := tx.ExecContext(ctx, `DELETE FROM admin_requests WHERE uid IN (SELECT request_uid FROM request_erasure_log)`)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}
