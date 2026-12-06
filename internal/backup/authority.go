package backup

import (
	"context"
	"crypto/cipher"
	"database/sql"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"
)

const recoveryState = "cricidev-recovery.crds"
const recoveryPending = "cricidev-recovery.pending"
const authorityLimit = 32 << 20

type recoveryClock struct {
	generation int64
	instance   string
	enrolled   bool
}

type Authority struct {
	dir     string
	mount   os.FileInfo
	lock    *sql.DB
	aead    cipher.AEAD
	changed chan struct{}
	mu      sync.Mutex
	current recoveryClock
	pending int64
	dirtyAt time.Time
	armed   bool
	failed  bool
}

// OpenAuthority reserves the live external volume for a writer or a restore.
func OpenAuthority(ctx context.Context, externalDir, key string) (*Authority, error) {
	aead, err := backupCipher(key)
	if err != nil {
		return nil, err
	}
	dir, err := realDir(externalDir)
	if externalDir == "" || err != nil {
		return nil, errors.New("volume externo da recuperação indisponível")
	}
	mount, err := os.Stat(dir)
	if err != nil {
		return nil, errors.New("volume externo da recuperação indisponível")
	}
	path := filepath.Join(dir, "cricidev-recovery.lock")
	if info, err := os.Lstat(path); (err == nil && !info.Mode().IsRegular()) || (err != nil && !errors.Is(err, os.ErrNotExist)) {
		return nil, errors.New("arquivo de bloqueio da recuperação indisponível")
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, errors.New("arquivo de bloqueio da recuperação indisponível")
	}
	if err := file.Close(); err != nil {
		return nil, err
	}
	lock, err := openSQLite(ctx, path, "rw")
	if err != nil {
		return nil, errors.New("bloqueio do volume externo indisponível")
	}
	if _, err := lock.ExecContext(ctx, "BEGIN EXCLUSIVE"); err != nil {
		lock.Close()
		return nil, errors.New("volume da recuperação está em uso; pare o processo que o mantém aberto")
	}
	return &Authority{dir: dir, mount: mount, lock: lock, aead: aead, changed: make(chan struct{}, 1)}, nil
}

func (a *Authority) Close() error { return a.lock.Close() }

func (a *Authority) CheckLocalPaths(paths ...string) error {
	for _, path := range paths {
		if path == "" {
			continue
		}
		absolute, err := filepath.Abs(path)
		if err != nil {
			return err
		}
		for ancestor := absolute; ; ancestor = filepath.Dir(ancestor) {
			resolved, err := filepath.EvalSymlinks(ancestor)
			if err == nil {
				suffix, err := filepath.Rel(ancestor, absolute)
				if err != nil {
					return err
				}
				resolved = filepath.Join(resolved, suffix)
				if under(a.dir, resolved) || under(resolved, a.dir) {
					return errors.New("o volume externo da recuperação precisa ficar fora dos diretórios locais")
				}
				break
			}
			if !errors.Is(err, os.ErrNotExist) || ancestor == filepath.Dir(ancestor) {
				return err
			}
		}
	}
	return nil
}

func (a *Authority) checkMount() error {
	info, err := os.Stat(a.dir)
	if err != nil || !os.SameFile(info, a.mount) {
		return errors.New("volume externo da recuperação indisponível")
	}
	return nil
}

func (a *Authority) read(name string, limit int64) ([]byte, error) {
	if err := a.checkMount(); err != nil {
		return nil, err
	}
	path := filepath.Join(a.dir, name)
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > limit+int64(a.aead.Overhead()) {
		return nil, errors.New("tamanho ou tipo de arquivo inválido para a autoridade externa")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return nil, errors.New("arquivo da autoridade externa mudou durante a leitura")
	}
	sealed, err := io.ReadAll(io.LimitReader(file, limit+int64(a.aead.Overhead())+1))
	if err != nil || int64(len(sealed)) != info.Size() {
		return nil, errors.New("leitura incompleta da autoridade externa")
	}
	plain, err := a.aead.Open(sealed[:0], nil, sealed, []byte(name))
	if err != nil {
		return nil, errors.New("autoridade externa com autenticação inválida")
	}
	return plain, nil
}

func (a *Authority) write(name string, plain []byte) error {
	if err := a.checkMount(); err != nil {
		return err
	}
	work, err := os.CreateTemp(a.dir, ".authority-")
	if err != nil {
		return err
	}
	defer os.Remove(work.Name())
	_, err = work.Write(a.aead.Seal(nil, nil, plain, []byte(name)))
	if err := errors.Join(err, syncClose(work)); err != nil {
		return err
	}
	if err := os.Rename(work.Name(), filepath.Join(a.dir, name)); err != nil {
		return err
	}
	return a.syncDir()
}

func (a *Authority) syncDir() error {
	dir, err := os.Open(a.dir)
	if err != nil {
		return err
	}
	return syncClose(dir)
}

func (a *Authority) markPending(generation int64) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.armed {
		return nil
	}
	if generation <= a.current.generation {
		a.failed = true
		return errors.New("geração local da recuperação retrocedeu")
	}
	if err := a.write(recoveryPending, strconv.AppendInt(nil, generation, 10)); err != nil {
		a.failed = true
		return err
	}
	a.pending = generation
	if a.dirtyAt.IsZero() {
		a.dirtyAt = time.Now()
	}
	select {
	case a.changed <- struct{}{}:
	default:
	}
	return nil
}

func (a *Authority) Check() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkMount(); err != nil {
		return err
	}
	if a.failed || (!a.dirtyAt.IsZero() && time.Since(a.dirtyAt) >= time.Minute) {
		return errors.New("sincronização da autoridade externa com falha")
	}
	stamp, _, err := a.readState()
	if err != nil {
		return err
	}
	if stamp.instance != a.current.instance || stamp.generation != a.current.generation {
		return errors.New("a autoridade externa diverge da geração ativa")
	}
	return nil
}

func (a *Authority) run(ctx context.Context, db *sql.DB) {
	retry := time.NewTicker(15 * time.Second)
	defer retry.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-a.changed:
		case <-retry.C:
		}
		a.mu.Lock()
		needed := a.pending != 0
		a.mu.Unlock()
		if needed && a.Sync(ctx, db) != nil {
			a.mu.Lock()
			a.failed = true
			a.mu.Unlock()
		}
	}
}
