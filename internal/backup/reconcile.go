package backup

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"time"

	migrations "cricidev/site/db"
	"cricidev/site/internal/content"
	"cricidev/site/internal/requests"
)

func (a *Authority) Reconcile(ctx context.Context, restored *sql.DB) error {
	if _, err := os.Lstat(filepath.Join(a.dir, recoveryPending)); !errors.Is(err, os.ErrNotExist) {
		return errors.New("a autoridade externa tem alterações pendentes ou está indisponível")
	}
	stamp, image, err := a.readState()
	if err != nil {
		return err
	}
	old, err := readRecoveryClock(ctx, restored)
	if err != nil {
		return err
	}
	legacy := old.instance == ""
	if !legacy && (old.instance != stamp.instance || old.generation > stamp.generation) {
		return errors.New("a autoridade externa não confirma a origem ou geração do backup")
	}
	path, err := databasePath(ctx, restored)
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".authority-")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = file.Write(image)
	if err := errors.Join(err, file.Close()); err != nil {
		return err
	}
	return reconcileFrom(ctx, restored, file.Name(), true, legacy)
}

func Reconcile(authority *sql.DB) func(context.Context, *sql.DB) error {
	return func(ctx context.Context, restored *sql.DB) error {
		if authority == nil {
			return errors.New("fonte autoritativa de exclusões necessária")
		}
		path, err := databasePath(ctx, authority)
		if err != nil {
			return err
		}
		return reconcileFrom(ctx, restored, path, false, false)
	}
}

func reconcileFrom(ctx context.Context, restored *sql.DB, path string, projected, legacy bool) (resultErr error) {
	if err := migrations.Apply(ctx, restored); err != nil {
		return err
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
	if legacy {
		var verified bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM main.backup_runs b
			JOIN latest.backup_runs a ON a.archive=b.archive WHERE b.state='running')`).Scan(&verified); err != nil {
			return err
		}
		if !verified {
			return errors.New("a autoridade externa não reconhece esta cópia anterior à adoção da recuperação")
		}
	}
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
	if err := removeRevokedReferences(ctx, tx); err != nil {
		return err
	}
	var unknown bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM main.admin_requests AS r
			WHERE NOT EXISTS (
				SELECT 1 FROM latest.admin_requests AS l WHERE l.uid = r.uid AND l.type = r.type))`).Scan(&unknown); err != nil {
		return err
	}
	if unknown {
		return errors.New("a fonte autoritativa não confirma o acesso a todas as solicitações recuperadas")
	}
	if projected {
		if legacy {
			if _, err := tx.ExecContext(ctx, `DELETE FROM main.events; DELETE FROM main.sessions;`); err != nil {
				return err
			}
		}
		if err := requests.ReapplyRetention(ctx, tx); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE backup_recovery SET instance_id=lower(hex(randomblob(16))), generation=0, enrolled=0`); err != nil {
			return err
		}
	} else if _, err := tx.ExecContext(ctx, legacyAnalytics); err != nil {
		return err
	}
	return tx.Commit()
}

func removeRevokedReferences(ctx context.Context, tx *sql.Tx) error {
	type revokedAsset struct {
		id string
		at int64
	}
	rows, err := tx.QueryContext(ctx, `SELECT id, revoked_at FROM media_assets WHERE revoked_at IS NOT NULL`)
	if err != nil {
		return err
	}
	defer rows.Close()
	var revoked []revokedAsset
	for rows.Next() {
		var asset revokedAsset
		if err := rows.Scan(&asset.id, &asset.at); err != nil {
			return err
		}
		revoked = append(revoked, asset)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, asset := range revoked {
		if err := content.ApplyAssetRevocation(ctx, tx, asset.id, 0, time.Unix(asset.at, 0)); err != nil {
			return err
		}
	}
	_, err = tx.ExecContext(ctx, `UPDATE main.content_documents AS d SET public_revision_id=NULL
		WHERE d.public_revision_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM latest.content_documents l
		WHERE l.id=d.id AND l.kind=d.kind AND l.public_revision_id=d.public_revision_id)`)
	return err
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
DELETE FROM main.admin_access_requests;
DELETE FROM main.email_outbox;
DELETE FROM main.request_notifications;
DELETE FROM main.backup_runs WHERE state = 'running';

UPDATE main.admins SET active = 0, restricted = 0, login = '', notification_email = ''
WHERE github_id NOT IN (SELECT github_id FROM latest.admins);
INSERT INTO main.admins (github_id, login, role, active, restricted, notification_email, revision)
SELECT github_id, '', role, active, CASE WHEN active=1 THEN restricted ELSE 0 END, '', revision FROM latest.admins WHERE true
ON CONFLICT (github_id) DO UPDATE SET login = '', role = excluded.role, active = excluded.active,
  restricted = excluded.restricted, notification_email = '', revision = max(revision, excluded.revision) + 1;

INSERT INTO main.request_erasure_log (request_uid, erased_at)
SELECT request_uid, erased_at FROM latest.request_erasure_log WHERE true
ON CONFLICT (request_uid) DO UPDATE SET erased_at = max(erased_at, excluded.erased_at);
DELETE FROM main.admin_requests WHERE uid IN (SELECT request_uid FROM main.request_erasure_log);
UPDATE main.admin_requests AS r SET assignee_id = l.assignee_id
FROM latest.admin_requests AS l WHERE r.uid = l.uid AND r.type = l.type;
UPDATE main.admin_requests AS r SET status=l.status, closed_at=l.closed_at, hold_until=l.hold_until,
  hold_reason=CASE WHEN r.hold_until IS l.hold_until AND l.hold_until>unixepoch() THEN r.hold_reason ELSE '' END
FROM latest.admin_requests AS l WHERE r.uid=l.uid AND r.type=l.type;
INSERT OR IGNORE INTO main.request_conflicts (request_id, github_id)
SELECT r.id, c.github_id FROM main.admin_requests AS r
JOIN latest.admin_requests AS l ON l.uid = r.uid AND l.type = r.type
JOIN latest.request_conflicts AS c ON c.request_id = l.id;

INSERT INTO main.media_erasure_fingerprints (sha256, removed_at)
SELECT sha256, removed_at FROM latest.media_erasure_fingerprints WHERE true
ON CONFLICT (sha256) DO UPDATE SET removed_at=max(removed_at, excluded.removed_at);
UPDATE main.media_assets AS a SET revoked_at = coalesce(a.revoked_at, l.revoked_at), deleted_at = unixepoch()
FROM latest.media_assets AS l WHERE a.id = l.id AND l.revoked_at IS NOT NULL;
UPDATE main.media_assets AS a SET revoked_at = coalesce(revoked_at, unixepoch()), deleted_at = unixepoch()
WHERE revoked_at IS NOT NULL OR (approved_at IS NULL
  AND NOT EXISTS (SELECT 1 FROM main.admin_requests AS r WHERE r.id = a.request_id));

UPDATE main.retention_policies AS p SET days=l.days FROM latest.retention_policies l WHERE p.category=l.category;
INSERT INTO main.retention_cutoffs (category,before_at) SELECT category,before_at FROM latest.retention_cutoffs WHERE true
ON CONFLICT (category) DO UPDATE SET before_at=max(before_at, excluded.before_at);
INSERT INTO main.retention_revision_erasure (revision_id,created_at,erased_at)
SELECT revision_id,created_at,erased_at FROM latest.retention_revision_erasure WHERE true
ON CONFLICT (revision_id,created_at) DO UPDATE SET erased_at=max(erased_at, excluded.erased_at);
`

const legacyAnalytics = `

DELETE FROM main.events AS e WHERE NOT EXISTS (SELECT 1 FROM latest.events AS l WHERE l.id = e.id);
DELETE FROM main.events AS e WHERE NOT EXISTS (SELECT 1 FROM latest.sessions AS l WHERE l.id = e.session_id);
DELETE FROM main.sessions AS s WHERE NOT EXISTS (SELECT 1 FROM latest.sessions AS l WHERE l.id = s.id);
`
