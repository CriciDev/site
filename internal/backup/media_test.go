package backup

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"

	schema "cricidev/site/db"
	"cricidev/site/internal/media"
	"cricidev/site/internal/testlab"
)

func TestBackupAndRestoreThroughMediaBackends(t *testing.T) {
	for _, backend := range []string{"local", "s3"} {
		t.Run(backend, func(t *testing.T) {
			ctx := t.Context()
			path := filepath.Join(t.TempDir(), "live.sqlite")
			db, err := openSQLite(ctx, path, "rwc")
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			legacy, err := os.ReadFile("../../db/schema.sql")
			if err != nil {
				t.Fatal(err)
			}
			mustExec(t, db, string(legacy))
			if err := schema.Apply(ctx, db); err != nil {
				t.Fatal(err)
			}
			config := media.Config{Backend: backend, LocalDir: t.TempDir()}
			if backend == "s3" && os.Getenv("CRICIDEV_LAB_S3_ENDPOINT") != "" {
				real := testlab.S3(t)
				config.S3Endpoint, config.S3Region, config.S3Bucket = real.Endpoint, real.Region, real.Bucket
				config.S3AccessKey, config.S3SecretKey, config.S3Prefix = real.ID, real.Secret, real.Prefix
			} else if backend == "s3" {
				server := fakeS3(t)
				config.S3Endpoint, config.S3Region, config.S3Bucket = server.URL, "us-east-1", "media-fixture"
				config.S3AccessKey, config.S3SecretKey, config.S3Prefix = "key-test", "secret-test", "source"
			}
			source, err := media.New(ctx, db, config)
			if err != nil {
				t.Fatal(err)
			}
			input := []byte("%PDF-1.7\nArquivo sintético para verificar restauração\n%%EOF\n")
			sum := sha256.Sum256(input)
			object := media.Object{Backend: backend, Key: "a1b2c3d4e5f6a1b2c3d4e5f6a1b2c3d4", SHA256: hex.EncodeToString(sum[:]), Bytes: int64(len(input))}
			mustExec(t, db, `INSERT INTO media_backends VALUES (?, 'fixture')`, object.Backend)
			mustExec(t, db, `INSERT INTO media_assets(id,backend,kind,byte_size,sha256,publication,download,card,created_at,approved_at)
				VALUES (?,?,'pdf',?,?,1,0,0,1,1)`, object.Key, object.Backend, object.Bytes, object.SHA256)
			if err := source.PutObject(ctx, object, bytes.NewReader(input)); err != nil {
				t.Fatal(err)
			}
			if err := source.RebindRestoredDB(ctx, db); err != nil {
				t.Fatal(err)
			}
			external := t.TempDir()
			service, err := New(db, MediaStorage(source), Config{LocalDir: t.TempDir(), ExternalDir: external, Key: testKey})
			if err != nil {
				t.Fatal(err)
			}
			copy, err := service.Backup(ctx)
			if err != nil {
				t.Fatal(err)
			}
			authority, err := ReadOnlyDB(ctx, path)
			if err != nil {
				t.Fatal(err)
			}
			defer authority.Close()
			archive := filepath.Join(external, copy.Name)
			if _, err := Restore(ctx, archive, filepath.Join(t.TempDir(), "forbidden.sqlite"), testKey, MediaStorage(source), Reconcile(authority)); err == nil || errors.Is(err, os.ErrExist) {
				t.Fatalf("restore must reject using the source media namespace before writes, got %v", err)
			}
			config.LocalDir, config.S3Prefix = t.TempDir(), config.S3Prefix+"-restore"
			target, err := media.New(ctx, nil, config)
			if err != nil {
				t.Fatal(err)
			}
			restoredPath := filepath.Join(t.TempDir(), "restored.sqlite")
			if _, err := Restore(ctx, archive, restoredPath, testKey, MediaStorage(target), Reconcile(authority)); err != nil {
				t.Fatal(err)
			}
			restored, err := ReadOnlyDB(ctx, restoredPath)
			if err != nil {
				t.Fatal(err)
			}
			defer restored.Close()
			reopened, err := media.New(ctx, restored, config)
			if err != nil {
				t.Fatal(err)
			}
			body, err := reopened.OpenObject(ctx, object)
			if err != nil {
				t.Fatal(err)
			}
			defer body.Close()
			if err := copyVerified(ctx, io.Discard, body, Object(object).contentDigest()); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func fakeS3(t *testing.T) *httptest.Server {
	t.Helper()
	var mutex sync.Mutex
	objects := make(map[string][]byte)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mutex.Lock()
		defer mutex.Unlock()
		file, found := objects[r.URL.Path]
		switch r.Method {
		case http.MethodPut:
			if found && r.Header.Get("If-None-Match") == "*" {
				w.WriteHeader(http.StatusPreconditionFailed)
				return
			}
			data, err := io.ReadAll(r.Body)
			if err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			objects[r.URL.Path] = data
			w.WriteHeader(http.StatusOK)
		case http.MethodGet:
			if !found {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			_, _ = w.Write(file)
		case http.MethodDelete:
			delete(objects, r.URL.Path)
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	t.Cleanup(server.Close)
	return server
}
