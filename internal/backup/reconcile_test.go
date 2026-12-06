package backup

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	schema "cricidev/site/db"
)

func TestReconcileRestoredDatabaseWithCurrentAccessAndErasures(t *testing.T) {
	ctx := t.Context()
	work := t.TempDir()
	currentPath := filepath.Join(work, "authority.sqlite")
	current, err := openSQLite(ctx, currentPath, "rwc")
	if err != nil {
		t.Fatal(err)
	}
	defer current.Close()
	legacy, err := os.ReadFile("../../db/schema.sql")
	if err != nil {
		t.Fatal(err)
	}
	mustExec(t, current, string(legacy))
	if err := schema.Apply(ctx, current); err != nil {
		t.Fatal(err)
	}
	mustExec(t, current, `
		INSERT INTO admins(github_id, role, active, restricted) VALUES (1, 'admin', 1, 1), (2, 'admin', 1, 1);
		INSERT INTO sessions_admin VALUES (x'12', 1, 'csrf-sintetico', 1, 1);
		INSERT INTO admin_access_requests(github_id, login) VALUES (3, 'pedido-sintetico');
		INSERT INTO admin_requests(uid, type, origin, name, contact, title, description, extra, assignee_id)
		VALUES ('case-removed', 'privacy', 'web', '', 'synthetic', 'Pedido', '', '', 1),
		       ('case-moved', 'conduct', 'web', '', '', 'Relato', '', '', 1);
		INSERT INTO email_outbox(request_id, recipient_id) SELECT id, 1 FROM admin_requests;
		INSERT INTO content_documents(id, kind, slug) VALUES (999, 'media', 'material-removido');
		INSERT INTO content_revisions(id,document_id,title,state) VALUES (999,999,'Material sintético','published');
		UPDATE content_documents SET public_revision_id=999, current_revision_id=999 WHERE id=999;
		INSERT INTO media_backends VALUES ('local','identity');
		INSERT INTO media_assets(id, backend, kind, byte_size, sha256, publication, download, card, created_at, approved_at)
		VALUES ('abcdef0123456789abcdef0123456789','local','pdf',100,printf('%064d',1),1,0,0,1,1);
		INSERT INTO sessions(id,path,started_at,last_seen_at) VALUES ('old','/','2026-12-01','2026-12-01');
		INSERT INTO events(id,type,session_id,path,created_at) VALUES ('old','pageview','old','/','2026-12-01');`)
	snapshot := filepath.Join(work, "old.sqlite")
	mustExec(t, current, `VACUUM INTO ?`, snapshot)
	mustExec(t, current, `
		UPDATE admins SET active=0, restricted=0 WHERE github_id=1;
		DELETE FROM admin_access_requests;
		UPDATE admin_requests SET assignee_id=2 WHERE uid='case-moved';
		INSERT INTO request_conflicts SELECT id, 1 FROM admin_requests WHERE uid='case-moved';
		INSERT INTO request_erasure_log VALUES ('case-removed', 99);
		DELETE FROM admin_requests WHERE uid='case-removed';
		UPDATE media_assets SET revoked_at=99, deleted_at=100;
		DELETE FROM events;
		DELETE FROM sessions;`)
	slugDigest := sha256.Sum256([]byte("material-removido"))
	mustExec(t, current, `INSERT INTO content_removals(kind,slug_hash,scope,removed_at) VALUES ('media',?,'document','2026-12-05T13:00:00.000Z')`, hex.EncodeToString(slugDigest[:]))
	readOnly, err := ReadOnlyDB(ctx, currentPath)
	if err != nil {
		t.Fatal(err)
	}
	defer readOnly.Close()
	restored, err := openSQLite(ctx, snapshot, "rw")
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	if err := Reconcile(readOnly)(ctx, restored); err != nil {
		t.Fatal(err)
	}
	assertScalar(t, restored, `SELECT count(*) FROM sessions_admin`, 0)
	assertScalar(t, restored, `SELECT count(*) FROM admin_access_requests`, 0)
	assertScalar(t, restored, `SELECT count(*) FROM email_outbox`, 0)
	assertScalar(t, restored, `SELECT count(*) FROM sessions`, 0)
	assertScalar(t, restored, `SELECT count(*) FROM events`, 0)
	assertScalar(t, restored, `SELECT active FROM admins WHERE github_id=1`, 0)
	assertScalar(t, restored, `SELECT count(*) FROM admin_requests WHERE uid='case-removed'`, 0)
	assertScalar(t, restored, `SELECT assignee_id FROM admin_requests WHERE uid='case-moved'`, 2)
	assertScalar(t, restored, `SELECT count(*) FROM request_conflicts WHERE github_id=1`, 1)
	assertScalar(t, restored, `SELECT count(*) FROM content_documents WHERE id=999 AND public_revision_id IS NOT NULL`, 0)
	assertScalar(t, restored, `SELECT count(*) FROM media_assets WHERE revoked_at IS NOT NULL AND deleted_at IS NOT NULL`, 1)
	if err := integrity(ctx, restored); err != nil {
		t.Fatal(err)
	}
	mustExec(t, restored, `
		DROP TRIGGER admin_access_request_authorized;
		DROP TABLE admin_access_requests;
		DELETE FROM retention_policies WHERE category='admin_access_requests';
		DELETE FROM schema_migrations WHERE version=16;`)
	if err := Reconcile(readOnly)(ctx, restored); err != nil {
		t.Fatalf("restore of a copy before the access request migration failed: %v", err)
	}
	assertScalar(t, restored, `SELECT count(*) FROM admin_access_requests`, 0)
	mustExec(t, current, `DELETE FROM admin_requests WHERE uid='case-moved'`)
	if err := Reconcile(readOnly)(ctx, restored); err == nil {
		t.Fatal("restore accepted an unknown restricted request without an erasure record")
	}
}

func assertScalar(t *testing.T, db *sql.DB, query string, expected int) {
	t.Helper()
	var got int
	if err := db.QueryRowContext(t.Context(), query).Scan(&got); err != nil || got != expected {
		t.Fatalf("%s = %d, %v; esperado %d", query, got, err, expected)
	}
}
