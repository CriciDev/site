package backup

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"modernc.org/sqlite"
)

type authorityConnector struct {
	driver  *sqlite.Driver
	address string
}

func (c authorityConnector) Driver() driver.Driver { return c.driver }

func (c authorityConnector) Connect(ctx context.Context) (driver.Conn, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return c.driver.Open(c.address)
}

func (a *Authority) OpenDB(address string) *sql.DB {
	d := new(sqlite.Driver)
	d.RegisterConnectionHook(func(conn sqlite.ExecQuerierContext, _ string) error {
		hooks, ok := conn.(sqlite.HookRegisterer)
		if !ok {
			return errors.New("SQLite sem verificação de geração para recuperação")
		}
		var generation int64
		var watchErr error
		hooks.RegisterPreUpdateHook(func(update sqlite.SQLitePreUpdateData) {
			if update.DatabaseName != "main" || update.TableName != "backup_recovery" {
				return
			}
			var previous, next [1]any
			oldErr, newErr := update.Old(previous[:]...), update.New(next[:]...)
			if newErr != nil {
				watchErr = newErr
			} else if oldErr == nil {
				oldValue, oldOK := previous[0].(int64)
				newValue, newOK := next[0].(int64)
				if !oldOK || !newOK || newValue < oldValue {
					watchErr = errors.New("geração local da recuperação inválida")
					return
				}
				if newValue > oldValue {
					generation = max(generation, newValue)
				}
			}
		})
		hooks.RegisterCommitHook(func() int32 {
			defer func() { generation, watchErr = 0, nil }()
			if watchErr != nil || (generation != 0 && a.markPending(generation) != nil) {
				return 1
			}
			return 0
		})
		hooks.RegisterRollbackHook(func() { generation, watchErr = 0, nil })
		return nil
	})
	db := sql.OpenDB(authorityConnector{driver: d, address: address})
	db.SetMaxOpenConns(1)
	return db
}

type queryRow interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func readRecoveryClock(ctx context.Context, conn queryRow) (recoveryClock, error) {
	var stamp recoveryClock
	var exists bool
	if err := conn.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM sqlite_schema WHERE type='table' AND name='backup_recovery')`).Scan(&exists); err != nil || !exists {
		return stamp, err
	}
	err := conn.QueryRowContext(ctx, `SELECT generation, instance_id, enrolled FROM backup_recovery WHERE singleton=1`).
		Scan(&stamp.generation, &stamp.instance, &stamp.enrolled)
	if err == nil && (len(stamp.instance) != 32 || stamp.generation < 0) {
		err = errors.New("identidade ou geração da recuperação inválida")
	}
	return stamp, err
}

func RequireUnenrolled(ctx context.Context, db *sql.DB) error {
	stamp, err := readRecoveryClock(ctx, db)
	if err == nil && stamp.enrolled {
		err = errors.New("o banco está vinculado à recuperação; configure novamente o volume e a chave externos")
	}
	return err
}

func (a *Authority) readState() (recoveryClock, []byte, error) {
	const headerSize = 40
	data, err := a.read(recoveryState, authorityLimit+headerSize)
	if err != nil {
		return recoveryClock{}, nil, err
	}
	if len(data) < headerSize {
		return recoveryClock{}, nil, errors.New("autoridade externa sem identidade")
	}
	stamp := recoveryClock{instance: string(data[:32]), generation: int64(binary.BigEndian.Uint64(data[32:headerSize]))}
	if _, err := hex.DecodeString(stamp.instance); err != nil || stamp.generation < 0 {
		return recoveryClock{}, nil, errors.New("identidade ou geração da autoridade externa inválida")
	}
	return stamp, data[headerSize:], nil
}

// Prepare checks the live database before the first possible write, including migration.
func (a *Authority) Prepare(ctx context.Context, db *sql.DB) error {
	local, err := readRecoveryClock(ctx, db)
	if err != nil {
		return err
	}
	state, _, stateErr := a.readState()
	intent, intentErr := a.read(recoveryPending, 20)
	if intentErr != nil && !errors.Is(intentErr, os.ErrNotExist) {
		return intentErr
	}
	if errors.Is(stateErr, os.ErrNotExist) && !local.enrolled && errors.Is(intentErr, os.ErrNotExist) {
		return nil
	}
	if stateErr != nil || state.instance != local.instance {
		return errors.New("a base local não corresponde à autoridade externa de recuperação")
	}
	if intentErr == nil {
		pending, err := strconv.ParseInt(string(intent), 10, 64)
		if err != nil || pending < state.generation || local.generation != pending {
			return errors.New("a base local não confirma a última mudança da autoridade externa")
		}
		a.pending, a.dirtyAt = pending, time.Now()
	} else if local.generation != state.generation {
		return errors.New("a geração do banco local diverge da autoridade externa de recuperação")
	}
	a.current, a.armed = state, true
	return nil
}

// Sync holds the sole primary connection until the external projection is durable.
func (a *Authority) Sync(ctx context.Context, db *sql.DB) error {
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	a.mu.Lock()
	defer a.mu.Unlock()
	stamp, err := readRecoveryClock(ctx, conn)
	if err != nil {
		return err
	}
	if a.armed && a.pending == 0 {
		return a.checkMount()
	}
	if stamp.instance == "" || (a.armed && (stamp.instance != a.current.instance || stamp.generation != a.pending)) {
		return errors.New("a alteração marcada na autoridade externa não está confirmada no banco local")
	}
	path, err := databasePath(ctx, conn)
	if err != nil {
		return err
	}
	image, err := projectAuthority(ctx, path)
	if err != nil {
		return err
	}
	header := binary.BigEndian.AppendUint64([]byte(stamp.instance), uint64(stamp.generation))
	if err := a.write(recoveryState, append(header, image...)); err != nil {
		return err
	}
	if !stamp.enrolled {
		if _, err := conn.ExecContext(ctx, `UPDATE backup_recovery SET enrolled=1`); err != nil {
			return err
		}
		stamp.enrolled = true
	}
	if a.pending != 0 {
		if err := os.Remove(filepath.Join(a.dir, recoveryPending)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if err := a.syncDir(); err != nil {
			return err
		}
	}
	a.current, a.armed = stamp, true
	a.pending, a.dirtyAt, a.failed = 0, time.Time{}, false
	return nil
}

func databasePath(ctx context.Context, conn queryRow) (string, error) {
	var seq int
	var schema, path string
	if err := conn.QueryRowContext(ctx, `PRAGMA database_list`).Scan(&seq, &schema, &path); err != nil {
		return "", err
	}
	if schema != "main" || path == "" {
		return "", errors.New("a recuperação requer um arquivo SQLite")
	}
	return path, nil
}

func projectAuthority(ctx context.Context, source string) ([]byte, error) {
	address, err := sqliteAddress(source, "ro")
	if err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		return nil, err
	}
	defer db.Close()
	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, `ATTACH DATABASE ? AS source`, address); err != nil {
		return nil, err
	}
	if _, err := conn.ExecContext(ctx, authorityProjection); err != nil {
		return nil, err
	}
	var image []byte
	if err := conn.Raw(func(raw any) error {
		var err error
		image, err = raw.(interface{ Serialize() ([]byte, error) }).Serialize()
		return err
	}); err != nil {
		return nil, err
	}
	if len(image) > authorityLimit {
		return nil, errors.New("autoridade externa acima do limite de recuperação")
	}
	return image, nil
}

const authorityProjection = `
CREATE TABLE main.backup_recovery AS SELECT * FROM source.backup_recovery;
CREATE TABLE main.admins AS SELECT github_id, role, active, restricted, revision FROM source.admins;
CREATE TABLE main.content_documents AS SELECT id, kind, public_revision_id FROM source.content_documents;
CREATE INDEX main.authority_documents_revision ON content_documents(id,kind,public_revision_id);
CREATE TABLE main.content_removals AS SELECT kind, slug_hash, scope, removed_at FROM source.content_removals;
CREATE TABLE main.media_assets AS SELECT id, revoked_at FROM source.media_assets WHERE revoked_at IS NOT NULL;
CREATE TABLE main.media_erasure_fingerprints AS SELECT sha256, removed_at FROM source.media_erasure_fingerprints;
CREATE TABLE main.admin_requests AS SELECT id, uid, type, assignee_id, status, closed_at, hold_until FROM source.admin_requests;
CREATE INDEX main.authority_requests_uid ON admin_requests(uid,type);
CREATE TABLE main.request_conflicts AS SELECT request_id, github_id FROM source.request_conflicts;
CREATE TABLE main.request_erasure_log AS SELECT request_uid, erased_at FROM source.request_erasure_log;
CREATE TABLE main.retention_policies AS SELECT category, days FROM source.retention_policies;
CREATE TABLE main.retention_cutoffs AS SELECT category, before_at FROM source.retention_cutoffs;
CREATE TABLE main.retention_revision_erasure AS SELECT revision_id, created_at, erased_at FROM source.retention_revision_erasure;
CREATE TABLE main.backup_runs AS SELECT archive FROM source.backup_runs WHERE state='verified';
`
