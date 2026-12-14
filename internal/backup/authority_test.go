package backup

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"testing"

	migrations "cricidev/site/db"
	"cricidev/site/internal/auth"
	"cricidev/site/internal/media"
	"cricidev/site/internal/requests"
)

func recoveryFixture(t *testing.T) (*Authority, *sql.DB, string) {
	t.Helper()
	ctx := t.Context()
	origin := t.TempDir()
	address, err := sqliteAddress(filepath.Join(origin, "site.sqlite"), "rwc")
	if err != nil {
		t.Fatal(err)
	}
	authority, err := OpenAuthority(ctx, t.TempDir(), testKey)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { authority.Close() })
	db := authority.OpenDB(address)
	t.Cleanup(func() { db.Close() })
	if err := authority.Prepare(ctx, db); err != nil {
		t.Fatal(err)
	}
	if err := migrations.ApplyLegacy(ctx, db); err != nil {
		t.Fatal(err)
	}
	if err := migrations.Apply(ctx, db); err != nil {
		t.Fatal(err)
	}
	if err := authority.Sync(ctx, db); err != nil {
		t.Fatal(err)
	}
	return authority, db, origin
}

func TestRecoveryAfterTotalPrimaryLoss(t *testing.T) {
	ctx := t.Context()
	authority, db, origin := recoveryFixture(t)
	files, err := media.New(ctx, db, media.Config{LocalDir: filepath.Join(origin, "media")})
	if err != nil {
		t.Fatal(err)
	}
	mustExec(t, db, `
		INSERT INTO admins(github_id, login, role, active, restricted, notification_email)
		VALUES (1,'synthetic-account','admin',1,1,'fixture@example.test'), (2,'current-admin','admin',1,1,'other@example.test'),
		       (3,'editor-anterior','editor',1,0,''),(4,'editor-atual','editor',1,0,'');`)
	mustExec(t, db, `INSERT INTO sessions_admin VALUES (x'12', 1, 'csrf-ficticio', 1, 1);`)
	mustExec(t, db, `
		INSERT INTO admin_requests(uid,type,origin,name,contact,title,description,extra,assignee_id)
		VALUES ('case-deleted','privacy','web','fixture','private-contact-fixture','Pedido','','',1),
		       ('case-moved','conduct','web','fixture','','Relato','','',1),
		       ('event-moved','event','web','fixture','','Ideia de encontro','','',3);`)
	mustExec(t, db, `INSERT INTO email_outbox(request_id,recipient_id) SELECT id,1 FROM admin_requests;`)
	mustExec(t, db, `
		INSERT INTO content_documents(id,kind,slug) VALUES (101,'event','retirado'),(102,'event','em-revisao');
		INSERT INTO content_revisions(id,document_id,title,state) VALUES
		  (100,101,'Revisão antiga','draft'), (101,101,'Registro retirado','published'),(102,102,'Despublicado','published');
		UPDATE content_documents SET current_revision_id=id,public_revision_id=id WHERE id IN (101,102);`)
	mustExec(t, db, `
		INSERT INTO sessions(id,path,started_at,last_seen_at) VALUES ('old','/','2026-12-01','2026-12-01');
		INSERT INTO events(id,type,session_id,path,created_at) VALUES ('old','pageview','old','/','2026-12-01');`)
	mustExec(t, db, `INSERT INTO media_backends VALUES ('local','fixture');`)
	assets := []media.Object{
		{Backend: "local", Key: "11111111111111111111111111111111"},
		{Backend: "local", Key: "22222222222222222222222222222222"},
	}
	for i, asset := range assets {
		input := []byte("%PDF-1.7\nDocumento de teste " + asset.Key + "\n%%EOF\n")
		sum := sha256.Sum256(input)
		asset.SHA256, asset.Bytes = hex.EncodeToString(sum[:]), int64(len(input))
		mustExec(t, db, `INSERT INTO media_assets(id,backend,kind,byte_size,sha256,publication,download,card,created_at,approved_at)
			VALUES (?,?,'pdf',?,?,1,0,0,1,1)`, asset.Key, asset.Backend, asset.Bytes, asset.SHA256)
		if err := files.PutObject(ctx, asset, bytes.NewReader(input)); err != nil {
			t.Fatal(err)
		}
		assets[i] = asset
	}
	if err := files.RebindRestoredDB(ctx, db); err != nil {
		t.Fatal(err)
	}
	if err := authority.Sync(ctx, db); err != nil {
		t.Fatal(err)
	}
	service, err := New(db, MediaStorage(files), Config{LocalDir: filepath.Join(origin, "backups"), ExternalDir: authority.dir, Key: testKey, Authority: authority})
	if err != nil {
		t.Fatal(err)
	}
	archive, err := service.Backup(ctx)
	if err != nil {
		t.Fatal(err)
	}
	archivePath := filepath.Join(authority.dir, archive.Name)
	var eventRequest int64
	if err := db.QueryRowContext(ctx, `SELECT id FROM admin_requests WHERE uid='event-moved'`).Scan(&eventRequest); err != nil {
		t.Fatal(err)
	}
	priorEditor := auth.User{ID: 3, Role: auth.Editor}
	if _, err := requests.New(db).Get(ctx, priorEditor, eventRequest); err != nil {
		t.Fatal("o responsável no backup deve conseguir ler o registro", err)
	}
	mustExec(t, db, `UPDATE admin_requests SET assignee_id=4 WHERE uid='event-moved'`)
	if _, err := os.Stat(filepath.Join(authority.dir, recoveryPending)); err != nil {
		t.Fatal("reatribuição de solicitação comum não protegida", err)
	}
	slug := sha256.Sum256([]byte("retirado"))
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE admins SET active=0, restricted=0, login='', notification_email='' WHERE github_id=1;
		UPDATE admin_requests SET assignee_id=2 WHERE uid='case-moved';
		INSERT INTO request_conflicts SELECT id,1 FROM admin_requests WHERE uid='case-moved';
		INSERT INTO request_erasure_log VALUES ('case-deleted',99);
		DELETE FROM admin_requests WHERE uid='case-deleted';
		UPDATE media_assets SET revoked_at=99,revoked_by=2 WHERE id=?;
		INSERT INTO media_erasure_fingerprints VALUES (printf('%064d',7),100);
		INSERT INTO content_removals VALUES ('event',?2,'document','2026-12-05T13:00:00.000Z');
		UPDATE content_documents SET public_revision_id=NULL WHERE id=102;
		INSERT INTO retention_cutoffs VALUES ('analytics',unixepoch('2026-12-03'));
		INSERT INTO retention_revision_erasure SELECT id,created_at,unixepoch() FROM content_revisions WHERE id=100;`,
		assets[1].Key, hex.EncodeToString(slug[:])); err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(authority.dir, recoveryPending)); err != nil {
		t.Fatal("commit sem marcador durável", err)
	}
	if _, err := OpenAuthority(ctx, authority.dir, testKey); err == nil {
		t.Fatal("o volume admitiu simultaneamente outro processo SQLite")
	}
	blockedPath := filepath.Join(t.TempDir(), "nao-publicado.sqlite")
	blockedStore, err := media.New(ctx, nil, media.Config{LocalDir: filepath.Join(filepath.Dir(blockedPath), "media")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Restore(ctx, archivePath, blockedPath, testKey, MediaStorage(blockedStore), authority.Reconcile); err == nil {
		t.Fatal("a restauração publicou um backup durante uma exclusão pendente")
	}
	if _, err := os.Stat(blockedPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("a restauração bloqueada deixou um SQLite visível")
	}
	if leaked, err := blockedStore.OpenObject(ctx, assets[1]); err == nil {
		leaked.Close()
		t.Fatal("a restauração bloqueada gravou o objeto revogado")
	}
	if err := authority.Sync(ctx, db); err != nil {
		t.Fatal(err)
	}
	_, projected, err := authority.readState()
	if err != nil || bytes.Contains(projected, []byte("private-contact-fixture")) || bytes.Contains(projected, []byte("fixture@example.test")) {
		t.Fatal("a projeção externa contém dados além dos necessários", err)
	}
	if err := errors.Join(db.Close(), authority.Close(), os.RemoveAll(origin)); err != nil {
		t.Fatal(err)
	}
	recovery, err := OpenAuthority(ctx, authority.dir, testKey)
	if err != nil {
		t.Fatal(err)
	}
	defer recovery.Close()
	target := t.TempDir()
	store, err := media.New(ctx, nil, media.Config{LocalDir: filepath.Join(target, "media")})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(target, "recovered.sqlite")
	if _, err := Restore(ctx, archivePath, path, testKey, MediaStorage(store), recovery.Reconcile); err != nil {
		t.Fatal(err)
	}
	restored, err := ReadOnlyDB(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	assertScalar(t, restored, `SELECT count(*) FROM admins WHERE github_id=1 AND active=0 AND restricted=0 AND notification_email=''`, 1)
	assertScalar(t, restored, `SELECT count(*) FROM admins WHERE github_id=2 AND active=1 AND restricted=1`, 1)
	assertScalar(t, restored, `SELECT count(*) FROM sessions_admin`, 0)
	assertScalar(t, restored, `SELECT count(*) FROM email_outbox`, 0)
	assertScalar(t, restored, `SELECT count(*) FROM admin_requests WHERE uid='case-deleted'`, 0)
	assertScalar(t, restored, `SELECT assignee_id FROM admin_requests WHERE uid='case-moved'`, 2)
	if _, err := requests.New(restored).Get(ctx, priorEditor, eventRequest); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("acesso do editor anterior voltou no backup: %v", err)
	}
	if _, err := requests.New(restored).Get(ctx, auth.User{ID: 4, Role: auth.Editor}, eventRequest); err != nil {
		t.Fatal("o responsável atual perdeu o acesso ao registro", err)
	}
	assertScalar(t, restored, `SELECT count(*) FROM request_conflicts`, 1)
	assertScalar(t, restored, `SELECT count(*) FROM content_documents WHERE id IN (101,102) AND public_revision_id IS NOT NULL`, 0)
	assertScalar(t, restored, `SELECT count(*) FROM content_documents WHERE kind='project' AND slug='site' AND public_revision_id IS NOT NULL`, 1)
	assertScalar(t, restored, `SELECT count(*) FROM content_revisions WHERE id=100`, 0)
	assertScalar(t, restored, `SELECT count(*) FROM events`, 0)
	assertScalar(t, restored, `SELECT count(*) FROM media_erasure_fingerprints`, 2)
	assertScalar(t, restored, `SELECT enrolled FROM backup_recovery`, 0)
	body, err := store.OpenObject(ctx, assets[0])
	if err != nil {
		t.Fatal("mídia legítima não restaurada", err)
	}
	body.Close()
	if body, err := store.OpenObject(ctx, assets[1]); err == nil {
		body.Close()
		t.Fatal("mídia revogada restaurada fisicamente")
	}
}

func TestAuthorityRejectsUnconfirmedRecovery(t *testing.T) {
	ctx := t.Context()
	authority, db, _ := recoveryFixture(t)
	mustExec(t, db, `INSERT INTO admins(github_id, role, active) VALUES (1,'admin',1)`)
	if err := authority.Reconcile(ctx, db); err == nil {
		t.Fatal("recuperação aceitou uma alteração pendente")
	}
	if err := authority.Sync(ctx, db); err != nil {
		t.Fatal(err)
	}
	stale, _, err := authority.readState()
	if err != nil || stale.generation == 0 {
		t.Fatalf("geração efetivada: %v %v", stale, err)
	}
	old, err := os.ReadFile(filepath.Join(authority.dir, recoveryState))
	if err != nil {
		t.Fatal(err)
	}
	mustExec(t, db, `UPDATE admins SET restricted=1 WHERE github_id=1`)
	if err := authority.Sync(ctx, db); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(authority.dir, recoveryState)
	for _, test := range []struct {
		name  string
		state []byte
	}{
		{"desatualizada", old},
		{"corrompida", []byte("dados externos incompletos")},
		{"ausente", nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			if test.state == nil {
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
			} else if err := os.WriteFile(path, test.state, 0o600); err != nil {
				t.Fatal(err)
			}
			if err := authority.Reconcile(t.Context(), db); err == nil {
				t.Fatal("recuperação aceitou a autoridade inválida")
			}
			if err := authority.Prepare(t.Context(), db); err == nil {
				t.Fatal("inicialização aceitou a autoridade inválida")
			}
		})
	}
}

func TestAuthorityAbortsCommitWhenExternalMountIsLost(t *testing.T) {
	ctx := t.Context()
	authority, db, _ := recoveryFixture(t)
	mustExec(t, db, `INSERT INTO admins(github_id, role, active) VALUES (1,'admin',1)`)
	if err := authority.Sync(ctx, db); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(authority.dir, recoveryPending)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	mount := authority.dir
	detached := mount + "-detached"
	if err := os.Rename(mount, detached); err != nil {
		t.Fatal(err)
	}
	defer os.Rename(detached, mount)
	if _, err := db.ExecContext(ctx, `UPDATE admins SET active=0 WHERE github_id=1`); err == nil {
		t.Fatal("revogação foi commitada sem proteção externa")
	}
	assertScalar(t, db, `SELECT active FROM admins WHERE github_id=1`, 1)
	if err := authority.Check(); err == nil {
		t.Fatal("perda do volume não sinalizada")
	}
}

func TestRestoreRejectsWrongArchiveKey(t *testing.T) {
	service, _ := newBackupFixture(t)
	info, err := service.Backup(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	files := make(testFiles)
	wrong := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{8}, 32))
	path := filepath.Join(t.TempDir(), "destino.sqlite")
	if _, err := Restore(t.Context(), filepath.Join(service.config.ExternalDir, info.Name), path, wrong, files.storage(), acceptSynthetic); err == nil {
		t.Fatal("restauração aceitou uma chave incorreta")
	}
	if len(files) != 0 {
		t.Fatal("chave inválida deixou mídia no destino")
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("chave inválida criou SQLite público", err)
	}
}
