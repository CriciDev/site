package requests

import (
	"context"
	"database/sql"
	"time"

	"cricidev/site/internal/analytics"
	"cricidev/site/internal/auth"
)

type policy struct {
	Category, Label string
	Days            int
}

var otherPolicies = []option{
	{"analytics", "Analytics brutos"},
	{"quarantine", "Mídia em quarentena"},
	{"notifications", "Notificações e fila de e-mail"},
	{"administrative_audit", "Auditoria administrativa"},
	{"admin_access_requests", "Pedidos de acesso administrativo"},
	{"editorial_revisions", "Revisões editoriais substituídas"},
}

func retentionTrigger(category string) string {
	switch category {
	case "analytics":
		return "Conta a idade dos eventos e das sessões sem eventos restantes."
	case "quarantine":
		return "Conta a idade do envio privado. Suspensões ativas preservam a mídia em quarentena."
	case "notifications":
		return "Conta a idade do aviso ou da entrega. Para e-mail pendente, conta a entrada na fila."
	case "administrative_audit":
		return "Conta a idade dos registros. O histórico editorial mantém ação e data após ocultar motivo e autor."
	case "admin_access_requests":
		return "Conta desde o primeiro pedido ainda pendente."
	case "editorial_revisions":
		return "Conta a idade das versões substituídas e preserva a versão atual e a publicação."
	default:
		return "Conta desde o encerramento ou a rejeição. Uma suspensão justificada adia o descarte."
	}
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

func (s *Store) setRetention(ctx context.Context, user auth.User, category string, previousDays, days int) error {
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
	if previousDays != prior {
		return ErrStale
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

	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions_admin WHERE expires_at <= ? OR idle_until <= ?`, now.Unix(), now.Unix()); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM admin_access_requests WHERE requested_at <= ? -
		(SELECT days * 86400 FROM retention_policies WHERE category = 'admin_access_requests')`, now.Unix()); err != nil {
		return 0, err
	}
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
	if _, err := tx.ExecContext(ctx, `UPDATE admin_requests SET hold_until = NULL, hold_reason = '', version = version + 1
		WHERE hold_until <= ?`, now.Unix()); err != nil {
		return 0, err
	}
	if err := expireNotifications(ctx, tx, now); err != nil {
		return 0, err
	}
	if err := recordRetention(ctx, tx, now); err != nil {
		return 0, err
	}
	if err := ReapplyRetention(ctx, tx); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO retention_runs(executed_at, erased_requests) VALUES (?, ?)`,
		now.Unix(), count); err != nil {
		return 0, err
	}
	return count, tx.Commit()
}

func expireNotifications(ctx context.Context, tx *sql.Tx, now time.Time) error {
	var days int
	if err := tx.QueryRowContext(ctx, `SELECT days FROM retention_policies WHERE category = 'notifications'`).Scan(&days); err != nil {
		return err
	}
	cutoff := now.UTC().AddDate(0, 0, -days).Unix()
	if _, err := tx.ExecContext(ctx, `DELETE FROM request_notifications WHERE created_at < ?
		AND request_id IN (SELECT id FROM admin_requests WHERE hold_until IS NULL OR hold_until <= ?)`, cutoff, now.Unix()); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `DELETE FROM email_outbox WHERE COALESCE(sent_at, failed_at, queued_at) < ?
		AND request_id IN (SELECT id FROM admin_requests WHERE hold_until IS NULL OR hold_until <= ?)`, cutoff, now.Unix())
	return err
}

func recordRetention(ctx context.Context, tx *sql.Tx, now time.Time) error {
	if _, err := tx.ExecContext(ctx, `INSERT INTO retention_cutoffs(category, before_at)
		SELECT category, ? - days * 86400 FROM retention_policies WHERE category IN ('analytics', 'administrative_audit')
		ON CONFLICT(category) DO UPDATE SET before_at = max(before_at, excluded.before_at)`, now.Unix()); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO retention_revision_erasure(revision_id, created_at, erased_at)
		SELECT v.id, v.created_at, ? FROM content_revisions v
		JOIN content_documents d ON d.id = v.document_id
		WHERE v.id IS NOT d.current_revision_id AND v.id IS NOT d.public_revision_id
		AND julianday(v.created_at) < julianday(? - (SELECT days FROM retention_policies
			WHERE category = 'editorial_revisions') * 86400, 'unixepoch')`, now.Unix(), now.Unix())
	return err
}

// ReapplyRetention protects previously erased payloads when a backup predates the daily job.
func ReapplyRetention(ctx context.Context, tx *sql.Tx) error {
	const expiredRevisions = `SELECT v.id FROM content_revisions v JOIN retention_revision_erasure e
		ON e.revision_id = v.id AND e.created_at = v.created_at`
	for _, statement := range []string{
		`UPDATE content_documents SET public_revision_id = NULL WHERE public_revision_id IN (` + expiredRevisions + `)`,
		`UPDATE content_documents SET current_revision_id = public_revision_id WHERE current_revision_id IN (` + expiredRevisions + `)`,
		`UPDATE content_revisions SET restored_from_id = NULL WHERE restored_from_id IN (` + expiredRevisions + `)`,
		`DELETE FROM content_audit WHERE revision_id IN (` + expiredRevisions + `)`,
		`DELETE FROM content_revisions WHERE id IN (` + expiredRevisions + `)`,
	} {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	var analyticsBefore, auditBefore sql.NullInt64
	if err := tx.QueryRowContext(ctx, `SELECT
		(SELECT before_at FROM retention_cutoffs WHERE category = 'analytics'),
		(SELECT before_at FROM retention_cutoffs WHERE category = 'administrative_audit')`).
		Scan(&analyticsBefore, &auditBefore); err != nil {
		return err
	}
	if analyticsBefore.Valid {
		if _, err := analytics.PurgeBefore(ctx, tx, time.Unix(analyticsBefore.Int64, 0)); err != nil {
			return err
		}
	}
	if !auditBefore.Valid {
		return nil
	}
	return redactAudit(ctx, tx, auditBefore.Int64)
}

func redactAudit(ctx context.Context, tx *sql.Tx, before int64) error {
	for _, statement := range []string{
		`DELETE FROM admin_access_audit WHERE created_at < ?`,
		`DELETE FROM retention_policy_history WHERE created_at < ?`,
		`DELETE FROM media_upload_limit_changes WHERE created_at < ?`,
		`DELETE FROM smtp_settings_history WHERE changed_at < ?`,
		`DELETE FROM retention_runs WHERE executed_at < ?`,
		`UPDATE content_audit SET reason = '', actor_id = 0 WHERE (reason <> '' OR actor_id <> 0)
			AND julianday(created_at) < julianday(?, 'unixepoch')`,
		`UPDATE content_revisions SET author_id = 0 WHERE author_id <> 0
			AND julianday(created_at) < julianday(?, 'unixepoch')`,
	} {
		if _, err := tx.ExecContext(ctx, statement, before); err != nil {
			return err
		}
	}
	return nil
}

func canEraseRequest(user auth.User, request Request, now time.Time) bool {
	return user.Role == auth.Admin && (request.Status == closed || request.Status == rejected) && !request.HoldUntil.After(now)
}

func eraseRequest(ctx context.Context, tx *sql.Tx, user auth.User, request Request, now time.Time) error {
	if user.Role != auth.Admin {
		return ErrDenied
	}
	if !canEraseRequest(user, request, now) {
		return invalid("Encerre a solicitação e verifique se o descarte pode ocorrer agora.")
	}
	if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO request_erasure_log(request_uid, erased_at)
		SELECT uid, ? FROM admin_requests WHERE id = ?`, now.Unix(), request.ID); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `DELETE FROM admin_requests WHERE id = ?`, request.ID)
	return err
}

func eraseMarked(ctx context.Context, tx *sql.Tx) (int64, error) {
	result, err := tx.ExecContext(ctx, `DELETE FROM admin_requests WHERE uid IN (SELECT request_uid FROM request_erasure_log)`)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}
