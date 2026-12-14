package backup

import (
	"context"
	"crypto/cipher"
	"database/sql"
	"errors"
	"log"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"time"
	_ "time/tzdata"
)

const archivePrefix = "cricidev-"
const archiveSuffix = ".crdb"
const archiveTime = "20060102T150405.000000000Z"
const stageMaintenance = "retenção de cópias e temporários"

var ErrBusy = errors.New("backup em andamento")

type Config struct {
	LocalDir      string
	ExternalDir   string
	Key           string
	AppVersion    string
	Hour          int
	RetentionDays int
	Authority     *Authority
}

type Info struct {
	Name          string
	State         string
	Stage         string
	Bytes         int64
	StartedAt     time.Time
	FinishedAt    time.Time
	AppVersion    string
	SchemaVersion int64
}

type Service struct {
	db       *sql.DB
	storage  Storage
	config   Config
	aead     cipher.AEAD
	location *time.Location
	external os.FileInfo
}

func New(db *sql.DB, storage Storage, cfg Config) (*Service, error) {
	if db == nil || storage.Lock == nil || storage.Inventory == nil || storage.Open == nil {
		return nil, errors.New("inventário de backup indisponível")
	}
	if cfg.LocalDir == "" || cfg.ExternalDir == "" || cfg.Hour < 0 || cfg.Hour > 23 || cfg.RetentionDays < 0 || cfg.RetentionDays > 3650 {
		return nil, errors.New("diretórios, horário ou retenção de backup inválidos")
	}
	aead, err := backupCipher(cfg.Key)
	if err != nil {
		return nil, err
	}
	cfg.Key = ""
	cfg.LocalDir, err = prepareDir(cfg.LocalDir)
	if err != nil {
		return nil, err
	}
	// The external mount must already exist. An absent mount must not become a local folder.
	cfg.ExternalDir, err = realDir(cfg.ExternalDir)
	if err != nil {
		return nil, err
	}
	local, err := os.Stat(cfg.LocalDir)
	if err != nil {
		return nil, err
	}
	external, err := os.Stat(cfg.ExternalDir)
	if err != nil {
		return nil, err
	}
	if os.SameFile(local, external) || under(cfg.LocalDir, cfg.ExternalDir) || under(cfg.ExternalDir, cfg.LocalDir) {
		return nil, errors.New("os destinos de backup precisam ser independentes")
	}
	if cfg.AppVersion == "" {
		cfg.AppVersion = buildVersion()
	}
	zone, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		return nil, err
	}
	return &Service{db: db, storage: storage, config: cfg, aead: aead, location: zone, external: external}, nil
}

func (s *Service) Run(ctx context.Context) {
	ticker := time.NewTicker(15 * time.Minute)
	defer ticker.Stop()
	for ctx.Err() == nil {
		now := time.Now().In(s.location)
		day := now
		if now.Hour() < s.config.Hour {
			day = now.AddDate(0, 0, -1)
		}
		info, err := s.run(ctx, "day-"+day.Format(time.DateOnly), now)
		if err != nil && ctx.Err() == nil {
			log.Printf("backup diário com falha na etapa %s", info.Stage)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *Service) RunAuthority(ctx context.Context) {
	if s.config.Authority != nil {
		s.config.Authority.run(ctx, s.db)
	}
}

func (s *Service) CheckAuthority(ctx context.Context) error {
	if s.config.Authority != nil {
		if err := s.config.Authority.Check(); err != nil {
			return err
		}
	}
	info, err := s.Status(ctx)
	if err == nil && info.Stage == stageMaintenance {
		err = errors.New("a manutenção dos arquivos de backup falhou")
	}
	return err
}

func (s *Service) Backup(ctx context.Context) (Info, error) {
	now := time.Now()
	info, err := s.run(ctx, "manual-"+now.UTC().Format(archiveTime), now)
	if err == nil && info.State == "" {
		return Info{}, ErrBusy
	}
	return info, err
}

func (s *Service) Status(ctx context.Context) (Info, error) {
	var info Info
	var started, finished int64
	err := s.db.QueryRowContext(ctx, `SELECT archive, state, stage, bytes, started_at, finished_at FROM backup_runs ORDER BY started_at DESC, rowid DESC LIMIT 1`).
		Scan(&info.Name, &info.State, &info.Stage, &info.Bytes, &started, &finished)
	if errors.Is(err, sql.ErrNoRows) {
		return Info{}, nil
	}
	if err == nil {
		info.StartedAt = time.Unix(started, 0)
		if finished != 0 {
			info.FinishedAt = time.Unix(finished, 0)
		}
	}
	return info, err
}

func (s *Service) run(ctx context.Context, slot string, now time.Time) (Info, error) {
	name := archivePrefix + now.UTC().Format(archiveTime) + archiveSuffix
	claimed, err := s.claim(ctx, slot, name, now.Unix())
	if err != nil {
		return Info{Stage: "agendamento"}, err
	}
	if !claimed {
		return Info{}, nil
	}
	job, cancel := context.WithTimeout(ctx, 3*time.Hour)
	defer cancel()
	info := Info{Name: name, State: "error", StartedAt: now, Stage: "snapshot"}
	maintenanceErr := pruneInterrupted(job, s.config.LocalDir, now.Add(-4*time.Hour))
	temporary, err := capture(job, s.db, s.storage, s.config.AppVersion, s.aead, s.config.LocalDir, now)
	if err == nil {
		defer os.Remove(temporary)
		info.Stage = "cópia externa"
		info.Bytes, err = s.copyArchive(job, temporary, name)
	}
	if err == nil {
		info.State = "verified"
		info.Stage = "verificado"
		if s.config.RetentionDays > 0 {
			maintenanceErr = errors.Join(maintenanceErr, s.prune(job, now.AddDate(0, 0, -s.config.RetentionDays)))
		}
		if maintenanceErr != nil {
			info.Stage = stageMaintenance
			err = errors.New("cópia externa verificada; a manutenção dos arquivos falhou")
		}
	}
	info.FinishedAt = time.Now()
	update, stop := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer stop()
	_, recordErr := s.db.ExecContext(update, `UPDATE backup_runs SET state=?, finished_at=?, retry_at=?, bytes=?, stage=? WHERE slot=? AND archive=?`,
		info.State, info.FinishedAt.Unix(), info.FinishedAt.Add(30*time.Minute).Unix(), info.Bytes, info.Stage, slot, name)
	if err != nil || recordErr != nil {
		return info, errors.Join(err, recordErr)
	}
	return info, nil
}

func (s *Service) claim(ctx context.Context, slot, name string, now int64) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE backup_runs SET state='error', stage='execução interrompida', finished_at=? WHERE state='running' AND retry_at<=?`, now, now); err != nil {
		return false, err
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO backup_runs(slot, state, started_at, retry_at, attempts, archive, stage)
	SELECT ?, 'running', ?, ?, 1, ?, 'snapshot' WHERE NOT EXISTS (SELECT 1 FROM backup_runs WHERE state='running')
	ON CONFLICT(slot) DO UPDATE SET state='running', started_at=excluded.started_at, retry_at=excluded.retry_at,
	  finished_at=0, attempts=backup_runs.attempts+1, archive=excluded.archive, bytes=0, stage='snapshot'
	WHERE backup_runs.state='error' AND backup_runs.retry_at<=? AND backup_runs.attempts<4`, slot, now, now+int64(4*time.Hour/time.Second), name, now)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	return rows == 1, tx.Commit()
}

func (s *Service) copyArchive(ctx context.Context, temporary, name string) (int64, error) {
	local := filepath.Join(s.config.LocalDir, name)
	if err := linkNew(temporary, local); err != nil {
		return 0, err
	}
	sealed, err := os.Open(local)
	if err != nil {
		return 0, err
	}
	defer sealed.Close()
	expected, err := digestFile(ctx, local)
	if err != nil {
		return 0, err
	}
	if err := s.checkExternal(); err != nil {
		return 0, err
	}
	if err := pruneInterrupted(ctx, s.config.ExternalDir, time.Now().Add(-4*time.Hour)); err != nil {
		return 0, err
	}
	copyFile, err := os.CreateTemp(s.config.ExternalDir, ".backup-")
	if err != nil {
		return 0, err
	}
	defer os.Remove(copyFile.Name())
	if err := errors.Join(copyVerified(ctx, copyFile, sealed, expected), syncClose(copyFile)); err != nil {
		return 0, err
	}
	external := filepath.Join(s.config.ExternalDir, name)
	if err := linkNew(copyFile.Name(), external); err != nil {
		return 0, err
	}
	observed, err := digestFile(ctx, external)
	if err != nil || observed != expected {
		return 0, errors.Join(errors.New("falha na verificação da cópia externa"), err, os.Remove(external))
	}
	return expected.Bytes, nil
}

func (s *Service) checkExternal() error {
	current, err := os.Stat(s.config.ExternalDir)
	if err != nil || !os.SameFile(s.external, current) {
		return errors.Join(errors.New("o destino externo mudou ou foi desmontado"), err)
	}
	return nil
}

func (s *Service) prune(ctx context.Context, before time.Time) error {
	if err := s.checkExternal(); err != nil {
		return err
	}
	return errors.Join(prune(ctx, s.config.LocalDir, before), prune(ctx, s.config.ExternalDir, before))
}

func linkNew(source, destination string) error {
	if err := os.Link(source, destination); err != nil {
		return err
	}
	dir, err := os.Open(filepath.Dir(destination))
	if err != nil {
		return errors.Join(err, os.Remove(destination))
	}
	if err := syncClose(dir); err != nil {
		return errors.Join(err, os.Remove(destination))
	}
	return nil
}

func prune(ctx context.Context, dir string, before time.Time) error {
	items, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, item := range items {
		if err := ctx.Err(); err != nil {
			return err
		}
		name := item.Name()
		if !item.Type().IsRegular() || !strings.HasPrefix(name, archivePrefix) || !strings.HasSuffix(name, archiveSuffix) {
			continue
		}
		created, err := time.Parse(archiveTime, strings.TrimSuffix(strings.TrimPrefix(name, archivePrefix), archiveSuffix))
		if err == nil && created.Before(before) {
			if err := os.Remove(filepath.Join(dir, name)); err != nil {
				return err
			}
		}
	}
	return nil
}

func pruneInterrupted(ctx context.Context, dir string, before time.Time) error {
	const archiveTemp = ".backup-"
	const snapshotTemp = ".snapshot-"
	items, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, item := range items {
		if err := ctx.Err(); err != nil {
			return err
		}
		name := item.Name()
		prefix := archiveTemp
		if item.IsDir() {
			prefix = snapshotTemp
		} else if !item.Type().IsRegular() {
			continue
		}
		suffix, matches := strings.CutPrefix(name, prefix)
		if !matches || suffix == "" || strings.Trim(suffix, "0123456789") != "" {
			continue
		}
		info, err := item.Info()
		if err != nil {
			return err
		}
		if info.ModTime().Before(before) {
			if err := os.RemoveAll(filepath.Join(dir, name)); err != nil {
				return err
			}
		}
	}
	return nil
}

func prepareDir(path string) (string, error) {
	if err := os.MkdirAll(path, 0o700); err != nil {
		return "", err
	}
	return realDir(path)
}

func realDir(path string) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", errors.New("destino de backup precisa ser um diretório")
	}
	return resolved, nil
}

func under(parent, child string) bool {
	rel, err := filepath.Rel(parent, child)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator))
}

func buildVersion() string {
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, setting := range info.Settings {
			if setting.Key == "vcs.revision" {
				return setting.Value
			}
		}
		return info.Main.Version
	}
	return "desenvolvimento"
}
