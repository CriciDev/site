package backup

import (
	"archive/tar"
	"cmp"
	"context"
	"crypto/cipher"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"time"
)

const maxManifestSize = 16 << 20

type Object struct {
	Backend string `json:"backend"`
	Key     string `json:"key"`
	SHA256  string `json:"sha256"`
	Bytes   int64  `json:"bytes"`
}

type Storage struct {
	Inventory func(context.Context, *sql.DB) ([]Object, error)
	Lock      func() func()
	Isolate   func(context.Context, *sql.DB) error
	Open      func(context.Context, Object) (io.ReadCloser, error)
	Put       func(context.Context, Object, io.Reader) error
	Delete    func(context.Context, Object) error
	Rebind    func(context.Context, *sql.DB) error
}

type digest struct {
	Bytes  int64  `json:"bytes"`
	SHA256 string `json:"sha256"`
}

type manifest struct {
	AppVersion    string    `json:"app_version"`
	SchemaVersion int64     `json:"schema_version"`
	CreatedAt     time.Time `json:"created_at"`
	Database      digest    `json:"database"`
	Objects       []Object  `json:"objects"`
}

func capture(ctx context.Context, db *sql.DB, storage Storage, version string, aead cipher.AEAD, dir string, now time.Time) (string, error) {
	work, err := os.MkdirTemp(dir, ".snapshot-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(work)
	unlock := storage.Lock()
	defer unlock()

	path := filepath.Join(work, "site.sqlite")
	if _, err := db.ExecContext(ctx, `VACUUM INTO ?`, path); err != nil {
		return "", err
	}
	snapshot, err := openSQLite(ctx, path, "ro")
	if err != nil {
		return "", err
	}
	defer snapshot.Close()
	versionNumber, err := schemaVersion(ctx, snapshot)
	if err != nil {
		return "", err
	}
	if err := integrity(ctx, snapshot); err != nil {
		return "", err
	}
	objects, err := storage.Inventory(ctx, snapshot)
	if err != nil {
		return "", err
	}
	slices.SortFunc(objects, compareObjects)
	if err := validateObjects(objects); err != nil {
		return "", err
	}
	databaseDigest, err := digestFile(ctx, path)
	if err != nil {
		return "", err
	}
	record := manifest{AppVersion: version, SchemaVersion: versionNumber, CreatedAt: now.UTC(), Database: databaseDigest, Objects: objects}
	sealed, err := os.CreateTemp(dir, ".backup-")
	if err != nil {
		return "", err
	}
	if err := writeArchive(ctx, sealed, aead, path, record, storage); err != nil {
		sealed.Close()
		os.Remove(sealed.Name())
		return "", err
	}
	if err := syncClose(sealed); err != nil {
		os.Remove(sealed.Name())
		return "", err
	}
	return sealed.Name(), nil
}

func writeArchive(ctx context.Context, out io.Writer, aead cipher.AEAD, dbPath string, record manifest, storage Storage) error {
	sealed, err := newSealedWriter(out, aead)
	if err != nil {
		return err
	}
	archive := tar.NewWriter(sealed)
	data, err := json.Marshal(record)
	if err != nil || len(data) > maxManifestSize {
		return errors.New("manifesto acima do limite")
	}
	if err := tarHeader(archive, "manifest.json", int64(len(data))); err != nil {
		return err
	}
	if _, err := archive.Write(data); err != nil {
		return err
	}
	dbFile, err := os.Open(dbPath)
	if err != nil {
		return err
	}
	defer dbFile.Close()
	if err := tarHeader(archive, "site.sqlite", record.Database.Bytes); err != nil {
		return err
	}
	if err := copyVerified(ctx, archive, dbFile, record.Database); err != nil {
		return err
	}
	for i, object := range record.Objects {
		if err := tarHeader(archive, objectEntry(i), object.Bytes); err != nil {
			return err
		}
		body, err := storage.Open(ctx, object)
		if err != nil {
			return err
		}
		err = errors.Join(copyVerified(ctx, archive, body, object.contentDigest()), body.Close())
		if err != nil {
			return err
		}
	}
	if err := archive.Close(); err != nil {
		return err
	}
	return sealed.Close()
}

func tarHeader(out *tar.Writer, name string, size int64) error {
	return out.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: size, Typeflag: tar.TypeReg})
}

func objectEntry(i int) string {
	return fmt.Sprintf("media/%08d", i)
}

func compareObjects(a, b Object) int {
	if a.Backend != b.Backend {
		return cmp.Compare(a.Backend, b.Backend)
	}
	return cmp.Compare(a.Key, b.Key)
}

func validateObjects(objects []Object) error {
	for i, object := range objects {
		if object.Key == "" || object.Backend == "" || !object.contentDigest().valid() ||
			(i > 0 && compareObjects(objects[i-1], object) >= 0) {
			return errors.New("inventário de mídias inválido")
		}
	}
	return nil
}

func (o Object) contentDigest() digest {
	return digest{Bytes: o.Bytes, SHA256: o.SHA256}
}

func (d digest) valid() bool {
	decoded, err := hex.DecodeString(d.SHA256)
	return err == nil && len(decoded) == sha256.Size && d.Bytes >= 0
}

func copyVerified(ctx context.Context, dst io.Writer, input io.Reader, expected digest) error {
	hash := sha256.New()
	n, err := io.Copy(io.MultiWriter(dst, hash), contextReader{ctx: ctx, r: input})
	if err != nil {
		return err
	}
	if n != expected.Bytes || hex.EncodeToString(hash.Sum(nil)) != expected.SHA256 {
		return errors.New("tamanho ou SHA-256 divergente")
	}
	return nil
}

func digestFile(ctx context.Context, path string) (digest, error) {
	file, err := os.Open(path)
	if err != nil {
		return digest{}, err
	}
	defer file.Close()
	hash := sha256.New()
	n, err := io.Copy(hash, contextReader{ctx: ctx, r: file})
	return digest{Bytes: n, SHA256: hex.EncodeToString(hash.Sum(nil))}, err
}

type contextReader struct {
	ctx context.Context
	r   io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.r.Read(p)
}

func syncClose(file *os.File) error {
	return errors.Join(file.Sync(), file.Close())
}

func openSQLite(ctx context.Context, path, mode string) (*sql.DB, error) {
	address, err := sqliteAddress(path, mode)
	if err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", address)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.ExecContext(ctx, `PRAGMA foreign_keys = ON`); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func sqliteAddress(path, mode string) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	address := url.URL{Scheme: "file", Path: filepath.ToSlash(absolute), RawQuery: "mode=" + mode}
	return address.String(), nil
}

func schemaVersion(ctx context.Context, db *sql.DB) (int64, error) {
	var version int64
	err := db.QueryRowContext(ctx, `SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&version)
	return version, err
}

func integrity(ctx context.Context, db *sql.DB) error {
	var output string
	if err := db.QueryRowContext(ctx, `PRAGMA integrity_check`).Scan(&output); err != nil {
		return err
	}
	if output != "ok" {
		return errors.New("SQLite falhou no teste de integridade")
	}
	rows, err := db.QueryContext(ctx, `PRAGMA foreign_key_check`)
	if err != nil {
		return err
	}
	defer rows.Close()
	if rows.Next() {
		return errors.New("SQLite contém referências inválidas")
	}
	return rows.Err()
}
