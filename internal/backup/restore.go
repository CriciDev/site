package backup

import (
	"archive/tar"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"time"
)

func Restore(ctx context.Context, archivePath, targetDBPath, key string, storage Storage, reconcile func(context.Context, *sql.DB) error) (info Info, resultErr error) {
	if reconcile == nil || storage.Open == nil || storage.Inventory == nil || storage.Isolate == nil || storage.Put == nil || storage.Delete == nil || storage.Rebind == nil {
		return Info{}, errors.New("restauração requer destino isolado e fonte autorizada de exclusões")
	}
	aead, err := backupCipher(key)
	if err != nil {
		return Info{}, err
	}
	if targetDBPath == "" || archivePath == "" {
		return Info{}, errors.New("informe o backup e um banco de destino novo")
	}
	dir, err := prepareDir(filepath.Dir(targetDBPath))
	if err != nil {
		return Info{}, err
	}
	target := filepath.Join(dir, filepath.Base(targetDBPath))
	if err := ensureNewDB(target); err != nil {
		return Info{}, err
	}
	work, err := os.MkdirTemp(dir, ".restore-")
	if err != nil {
		return Info{}, err
	}
	defer os.RemoveAll(work)
	sealed, err := os.Open(archivePath)
	if err != nil {
		return Info{}, err
	}
	defer sealed.Close()
	plain, err := newSealedReader(contextReader{ctx: ctx, r: sealed}, aead)
	if err != nil {
		return Info{}, err
	}
	archive := tar.NewReader(plain)
	record, err := readManifest(archive)
	if err != nil {
		return Info{}, err
	}
	info = Info{Name: filepath.Base(archivePath), State: "error", Stage: "restauração", Bytes: record.Database.Bytes,
		StartedAt: record.CreatedAt, AppVersion: record.AppVersion, SchemaVersion: record.SchemaVersion}
	temporaryDB := filepath.Join(work, "site.sqlite")
	if err := extractDatabase(ctx, temporaryDB, archive, record.Database); err != nil {
		return info, err
	}
	snapshot, err := openSQLite(ctx, temporaryDB, "rw")
	if err != nil {
		return info, err
	}
	defer snapshot.Close()
	if err := verifySnapshot(ctx, snapshot, record, storage); err != nil {
		return info, err
	}
	var journal string
	if err := snapshot.QueryRowContext(ctx, `PRAGMA journal_mode=DELETE`).Scan(&journal); err != nil {
		return info, err
	}
	if journal != "delete" {
		return info, errors.New("não foi possível isolar o journal da restauração")
	}
	if err := reconcile(ctx, snapshot); err != nil {
		return info, err
	}
	if err := storage.Isolate(ctx, snapshot); err != nil {
		return info, err
	}
	needed, err := storage.Inventory(ctx, snapshot)
	if err != nil {
		return info, err
	}
	keep := make(map[Object]struct{}, len(needed))
	for _, object := range needed {
		keep[object] = struct{}{}
	}
	var created []Object
	defer func() {
		if resultErr != nil {
			cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Minute)
			defer cancel()
			for _, object := range created {
				resultErr = errors.Join(resultErr, storage.Delete(cleanup, object))
			}
		}
	}()
	for i, object := range record.Objects {
		if err := checkEntry(archive, objectEntry(i), object.Bytes); err != nil {
			return info, err
		}
		if _, retained := keep[object]; !retained {
			if err := copyVerified(ctx, io.Discard, archive, object.contentDigest()); err != nil {
				return info, err
			}
			continue
		}
		if err := storage.Put(ctx, object, archive); err != nil {
			return info, err
		}
		created = append(created, object)
		delete(keep, object)
		uploaded, err := storage.Open(ctx, object)
		if err != nil {
			return info, err
		}
		if err := errors.Join(copyVerified(ctx, io.Discard, uploaded, object.contentDigest()), uploaded.Close()); err != nil {
			return info, err
		}
	}
	if len(keep) > 0 {
		return info, errors.New("inventário restaurado contém mídia ausente do backup")
	}
	if _, err := archive.Next(); err != io.EOF {
		return info, errors.New("o backup contém dados além do manifesto")
	}
	if _, err := io.ReadFull(plain, make([]byte, 1)); err != io.EOF {
		return info, errors.New("fim autenticado do backup indisponível")
	}
	if err := storage.Rebind(ctx, snapshot); err != nil {
		return info, err
	}
	if err := integrity(ctx, snapshot); err != nil {
		return info, err
	}
	if err := snapshot.Close(); err != nil {
		return info, err
	}
	if err := ensureNewDB(target); err != nil {
		return info, err
	}
	if err := linkNew(temporaryDB, target); err != nil {
		return info, err
	}
	info.State = "verified"
	info.Stage = "restaurado"
	info.FinishedAt = time.Now()
	return info, nil
}

func ReadOnlyDB(ctx context.Context, path string) (*sql.DB, error) {
	if path == "" {
		return nil, errors.New("informe o SQLite autoritativo de exclusões")
	}
	db, err := openSQLite(ctx, path, "ro")
	if err != nil {
		return nil, err
	}
	if err := integrity(ctx, db); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func ensureNewDB(target string) error {
	for _, suffix := range []string{"", "-shm", "-wal", "-journal"} {
		if _, err := os.Lstat(target + suffix); !errors.Is(err, os.ErrNotExist) {
			return errors.New("o destino de restauração já existe ou está indisponível")
		}
	}
	return nil
}

func readManifest(archive *tar.Reader) (manifest, error) {
	header, err := archive.Next()
	if err != nil || header.Typeflag != tar.TypeReg || header.Name != "manifest.json" || header.Size > maxManifestSize {
		return manifest{}, errors.New("manifesto ausente ou inválido")
	}
	data, err := io.ReadAll(archive)
	if err != nil {
		return manifest{}, err
	}
	var record manifest
	if err := json.Unmarshal(data, &record); err != nil || !record.Database.valid() || record.CreatedAt.IsZero() {
		return manifest{}, errors.New("manifesto inválido")
	}
	return record, validateObjects(record.Objects)
}

func checkEntry(archive *tar.Reader, name string, size int64) error {
	header, err := archive.Next()
	if err != nil || header.Typeflag != tar.TypeReg || header.Name != name || header.Size != size {
		return errors.New("arquivo divergente do manifesto")
	}
	return nil
}

func extractDatabase(ctx context.Context, path string, archive *tar.Reader, expected digest) error {
	if err := checkEntry(archive, "site.sqlite", expected.Bytes); err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	return errors.Join(copyVerified(ctx, file, archive, expected), syncClose(file))
}

func verifySnapshot(ctx context.Context, db *sql.DB, record manifest, storage Storage) error {
	version, err := schemaVersion(ctx, db)
	if err != nil || version != record.SchemaVersion {
		return errors.Join(errors.New("versão de schema divergente do manifesto"), err)
	}
	if err := integrity(ctx, db); err != nil {
		return err
	}
	objects, err := storage.Inventory(ctx, db)
	if err != nil {
		return err
	}
	slices.SortFunc(objects, compareObjects)
	if !slices.Equal(record.Objects, objects) {
		return errors.New("inventário divergente do SQLite restaurado")
	}
	return nil
}
