package backup

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"cricidev/site/internal/content"
)

func Reconcile(authority *sql.DB) func(context.Context, *sql.DB) error {
	return func(ctx context.Context, restored *sql.DB) (resultErr error) {
		if authority == nil {
			return errors.New("fonte autoritativa de exclusões necessária")
		}
		var sequence int
		var schema, path string
		if err := authority.QueryRowContext(ctx, `PRAGMA database_list`).Scan(&sequence, &schema, &path); err != nil {
			return err
		}
		if schema != "main" || path == "" {
			return errors.New("fonte autoritativa precisa ser um arquivo SQLite")
		}
		address, err := sqliteAddress(path, "ro")
		if err != nil {
			return err
		}
		connection, err := restored.Conn(ctx)
		if err != nil {
			return err
		}
		defer connection.Close()
		if _, err := connection.ExecContext(ctx, `ATTACH DATABASE ? AS latest`, address); err != nil {
			return err
		}
		defer func() {
			cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			defer cancel()
			_, err := connection.ExecContext(cleanup, `DETACH DATABASE latest`)
			resultErr = errors.Join(resultErr, err)
		}()
		tx, err := connection.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		removals, err := readRemovals(ctx, tx)
		if err != nil {
			return err
		}
		if err := content.ApplyRemovals(ctx, tx, removals); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, reconcileSQL); err != nil {
			return err
		}
		var unknown bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM main.admin_requests AS r
			WHERE r.type IN ('conduct', 'privacy') AND NOT EXISTS (
				SELECT 1 FROM latest.admin_requests AS l WHERE l.uid = r.uid AND l.type = r.type))`).Scan(&unknown); err != nil {
			return err
		}
		if unknown {
			return errors.New("a fonte autoritativa não confirma o acesso a todos os casos restritos")
		}
		return tx.Commit()
	}
}

func readRemovals(ctx context.Context, tx *sql.Tx) ([]content.Removal, error) {
	rows, err := tx.QueryContext(ctx, `SELECT kind, slug_hash, scope, removed_at FROM latest.content_removals`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var removals []content.Removal
	for rows.Next() {
		var record content.Removal
		var removed string
		if err := rows.Scan(&record.Kind, &record.SlugHash, &record.Scope, &removed); err != nil {
			return nil, err
		}
		record.RemovedAt, err = time.Parse(time.RFC3339Nano, removed)
		if err != nil {
			return nil, err
		}
		removals = append(removals, record)
	}
	return removals, rows.Err()
}

const reconcileSQL = `
DELETE FROM main.sessions_admin;
DELETE FROM main.email_outbox;
DELETE FROM main.backup_runs WHERE state = 'running';

UPDATE main.admins SET active = 0, restricted = 0, notification_email = ''
WHERE github_id NOT IN (SELECT github_id FROM latest.admins);
INSERT INTO main.admins (github_id, login, role, active, restricted, notification_email, revision)
SELECT github_id, login, role, active, restricted, notification_email, revision FROM latest.admins WHERE true
ON CONFLICT (github_id) DO UPDATE SET login = excluded.login, role = excluded.role, active = excluded.active,
  restricted = excluded.restricted, notification_email = excluded.notification_email, revision = max(revision, excluded.revision) + 1;

INSERT INTO main.request_erasure_log (request_uid, erased_at)
SELECT request_uid, erased_at FROM latest.request_erasure_log WHERE true
ON CONFLICT (request_uid) DO UPDATE SET erased_at = max(erased_at, excluded.erased_at);
DELETE FROM main.admin_requests WHERE uid IN (SELECT request_uid FROM main.request_erasure_log);
UPDATE main.admin_requests AS r SET assignee_id = l.assignee_id
FROM latest.admin_requests AS l WHERE r.uid = l.uid AND r.type = l.type AND r.type IN ('conduct', 'privacy');
INSERT OR IGNORE INTO main.request_conflicts (request_id, github_id)
SELECT r.id, c.github_id FROM main.admin_requests AS r
JOIN latest.admin_requests AS l ON l.uid = r.uid AND l.type = r.type
JOIN latest.request_conflicts AS c ON c.request_id = l.id;

UPDATE main.media_assets AS a SET revoked_at = l.revoked_at, deleted_at = unixepoch()
FROM latest.media_assets AS l WHERE a.id = l.id AND l.revoked_at IS NOT NULL;
UPDATE main.media_assets AS a SET revoked_at = coalesce(revoked_at, unixepoch()), deleted_at = unixepoch()
WHERE revoked_at IS NOT NULL OR (approved_at IS NULL
  AND NOT EXISTS (SELECT 1 FROM main.admin_requests AS r WHERE r.id = a.request_id));

UPDATE main.content_documents AS d SET public_revision_id = NULL
WHERE EXISTS (SELECT 1 FROM latest.content_documents AS l WHERE l.kind = d.kind AND l.slug = d.slug AND l.public_revision_id IS NULL);

DELETE FROM main.events AS e WHERE NOT EXISTS (SELECT 1 FROM latest.events AS l WHERE l.id = e.id);
DELETE FROM main.events AS e WHERE NOT EXISTS (SELECT 1 FROM latest.sessions AS l WHERE l.id = e.session_id);
DELETE FROM main.sessions AS s WHERE NOT EXISTS (SELECT 1 FROM latest.sessions AS l WHERE l.id = s.id);
`
