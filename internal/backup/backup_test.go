package backup

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

var testKey = base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32))

type testFiles map[string][]byte

func (files testFiles) storage() Storage {
	return Storage{
		Inventory: func(ctx context.Context, db *sql.DB) ([]Object, error) {
			rows, err := db.QueryContext(ctx, `SELECT key, bytes, sha256 FROM test_media`)
			if err != nil {
				return nil, err
			}
			defer rows.Close()
			var objects []Object
			for rows.Next() {
				object := Object{Backend: "local"}
				if err := rows.Scan(&object.Key, &object.Bytes, &object.SHA256); err != nil {
					return nil, err
				}
				objects = append(objects, object)
			}
			return objects, rows.Err()
		},
		Lock:    func() func() { return func() {} },
		Isolate: func(context.Context, *sql.DB) error { return nil },
		Open: func(_ context.Context, object Object) (io.ReadCloser, error) {
			data, ok := files[object.Key]
			if !ok {
				return nil, os.ErrNotExist
			}
			return io.NopCloser(bytes.NewReader(data)), nil
		},
		Put: func(_ context.Context, object Object, input io.Reader) error {
			if _, ok := files[object.Key]; ok {
				return os.ErrExist
			}
			data, err := io.ReadAll(input)
			if err == nil {
				files[object.Key] = data
			}
			return err
		},
		Delete: func(_ context.Context, object Object) error {
			delete(files, object.Key)
			return nil
		},
		Rebind: func(context.Context, *sql.DB) error { return nil },
	}
}

func newBackupFixture(t *testing.T) (*Service, testFiles) {
	t.Helper()
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "live.db")
	db, err := openSQLite(ctx, path, "rwc")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	migration, err := os.ReadFile("../../db/migrations/007_backup.sql")
	if err != nil {
		t.Fatal(err)
	}
	mustExec(t, db, string(migration))
	mustExec(t, db, `PRAGMA journal_mode=WAL; PRAGMA wal_autocheckpoint=0;
	CREATE TABLE schema_migrations(version INTEGER PRIMARY KEY);
	INSERT INTO schema_migrations VALUES (7);
	CREATE TABLE example(value TEXT NOT NULL);
	INSERT INTO example VALUES ('synthetic-private-contact');
	CREATE TABLE test_media(key TEXT PRIMARY KEY, bytes INTEGER NOT NULL, sha256 TEXT NOT NULL);`)
	if _, err := os.Stat(path + "-wal"); err != nil {
		t.Fatal("fixture needs WAL changes", err)
	}
	files := testFiles{"retained": bytes.Repeat([]byte("real-data"), chunkSize/8), "erased": []byte("other-data")}
	for name, data := range files {
		sum := sha256.Sum256(data)
		mustExec(t, db, `INSERT INTO test_media VALUES (?,?,?)`, name, len(data), hex.EncodeToString(sum[:]))
	}
	cfg := Config{LocalDir: t.TempDir(), ExternalDir: t.TempDir(), Key: testKey, AppVersion: "test-v1", Hour: 3}
	service, err := New(db, files.storage(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	return service, files
}

func mustExec(t *testing.T, db *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := db.ExecContext(t.Context(), query, args...); err != nil {
		t.Fatal(err)
	}
}

func TestBackupReadbackAndWALRestore(t *testing.T) {
	backup, original := newBackupFixture(t)
	ctx := t.Context()
	info, err := backup.Backup(ctx)
	if err != nil || info.State != "verified" {
		t.Fatalf("backup = %+v, %v", info, err)
	}
	status, err := backup.Status(ctx)
	if err != nil || status.Name != info.Name || status.Bytes != info.Bytes || status.State != "verified" {
		t.Fatalf("status = %+v, %v", status, err)
	}
	externalPath := filepath.Join(backup.config.ExternalDir, info.Name)
	external, err := os.ReadFile(externalPath)
	if err != nil {
		t.Fatal(err)
	}
	local, err := os.ReadFile(filepath.Join(backup.config.LocalDir, info.Name))
	if err != nil || !bytes.Equal(local, external) || bytes.Contains(external, []byte("synthetic-private-contact")) {
		t.Fatalf("cópia ou cifra inválida, %v", err)
	}
	restoredFiles := make(testFiles)
	target := filepath.Join(t.TempDir(), "restored.db")
	result, err := Restore(ctx, externalPath, target, testKey, restoredFiles.storage(), func(ctx context.Context, db *sql.DB) error {
		_, err := db.ExecContext(ctx, `DELETE FROM test_media WHERE key = 'erased'`)
		return err
	})
	if err != nil || result.State != "verified" || result.SchemaVersion != 7 || result.AppVersion != "test-v1" {
		t.Fatalf("restore = %+v, %v", result, err)
	}
	if !bytes.Equal(restoredFiles["retained"], original["retained"]) || len(restoredFiles) != 1 {
		t.Fatal("restore reapplied media erasure incorrectly")
	}
	db, err := ReadOnlyDB(ctx, target)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var value string
	if err := db.QueryRow(`SELECT value FROM example`).Scan(&value); err != nil || value != "synthetic-private-contact" {
		t.Fatalf("snapshot missed WAL data: %q %v", value, err)
	}
	if _, err := Restore(ctx, externalPath, target, testKey, restoredFiles.storage(), acceptSynthetic); err == nil {
		t.Fatal("restore accepted an existing database")
	}
}

func TestRestoreRejectsTamperedArchiveAndRemovesStagedObjects(t *testing.T) {
	backup, _ := newBackupFixture(t)
	ctx := t.Context()
	info, err := backup.Backup(ctx)
	if err != nil {
		t.Fatal(err)
	}
	archivePath := filepath.Join(backup.config.ExternalDir, info.Name)
	archive, err := os.OpenFile(archivePath, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, err = archive.Write([]byte("tampered tail"))
	if err := errors.Join(err, archive.Close()); err != nil {
		t.Fatal(err)
	}
	files := make(testFiles)
	target := filepath.Join(t.TempDir(), "must-not-exist.db")
	if _, err := Restore(ctx, archivePath, target, testKey, files.storage(), acceptSynthetic); err == nil {
		t.Fatal("restore accepted a tampered archive")
	}
	if len(files) != 0 {
		t.Fatal("restore left objects from an invalid backup")
	}
	if _, err := os.Stat(target); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("failed restore made DB visible: %v", err)
	}
}

func TestBackupPreservesLocalCopyWhenExternalIsUnavailable(t *testing.T) {
	backup, _ := newBackupFixture(t)
	if err := os.Remove(backup.config.ExternalDir); err != nil {
		t.Fatal(err)
	}
	info, err := backup.Backup(t.Context())
	if err == nil || info.State != "error" || info.Stage != "cópia externa" {
		t.Fatalf("backup = %+v, %v", info, err)
	}
	if _, err := os.Stat(filepath.Join(backup.config.LocalDir, info.Name)); err != nil {
		t.Fatalf("backup lost its local recovery file: %v", err)
	}
	status, err := backup.Status(t.Context())
	if err != nil || status.State != "error" {
		t.Fatalf("status = %+v, %v", status, err)
	}
}

func TestBackupDailyClaimSurvivesProcessRestart(t *testing.T) {
	backup, files := newBackupFixture(t)
	ctx := t.Context()
	now := time.Now()
	info, err := backup.run(ctx, "day-2026-12-05", now)
	if err != nil || info.State != "verified" {
		t.Fatalf("backup = %+v, %v", info, err)
	}
	cfg := backup.config
	cfg.Key = testKey
	restarted, err := New(backup.db, files.storage(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if info, err := restarted.run(ctx, "day-2026-12-05", now.Add(time.Hour)); err != nil || info.Name != "" {
		t.Fatalf("backup repeated after restart: %+v, %v", info, err)
	}
}

func TestBackupWorkerRunsDailySlot(t *testing.T) {
	service, _ := newBackupFixture(t)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	done := make(chan struct{})
	go func() {
		defer close(done)
		service.Run(ctx)
	}()
	defer func() {
		cancel()
		<-done
	}()
	poll := time.NewTicker(10 * time.Millisecond)
	defer poll.Stop()
	for ctx.Err() == nil {
		status, err := service.Status(ctx)
		if err != nil || status.State == "error" {
			t.Fatalf("backup diário: %+v %v", status, err)
		}
		if status.State == "verified" {
			assertScalar(t, service.db, `SELECT count(*) FROM backup_runs WHERE slot LIKE 'day-%' AND state='verified'`, 1)
			return
		}
		select {
		case <-ctx.Done():
		case <-poll.C:
		}
	}
	t.Fatal("o worker não executou o slot diário")
}

func TestInterruptedBackupRemovesStagingAndCanRetry(t *testing.T) {
	service, _ := newBackupFixture(t)
	open := service.storage.Open
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	service.storage.Open = func(ctx context.Context, object Object) (io.ReadCloser, error) {
		cancel()
		return open(ctx, object)
	}
	first, err := service.Backup(ctx)
	if err == nil || first.State != "error" {
		t.Fatalf("backup interrompido foi confirmado: %+v %v", first, err)
	}
	for _, dir := range []string{service.config.LocalDir, service.config.ExternalDir} {
		entries, err := os.ReadDir(dir)
		if err != nil || len(entries) != 0 {
			t.Fatalf("backup interrompido deixou arquivos parciais: %d %v", len(entries), err)
		}
	}
	stale := filepath.Join(service.config.LocalDir, ".snapshot-123")
	if err := os.Mkdir(stale, 0o700); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-5 * time.Hour)
	if err := os.Chtimes(stale, old, old); err != nil {
		t.Fatal(err)
	}
	service.storage.Open = open
	if next, err := service.Backup(t.Context()); err != nil || next.State != "verified" {
		t.Fatalf("nova tentativa após interrupção: %+v %v", next, err)
	}
	if _, err := os.Stat(stale); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("snapshot interrompido permaneceu no destino local: %v", err)
	}
}

func acceptSynthetic(context.Context, *sql.DB) error { return nil }
