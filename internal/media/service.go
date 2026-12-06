package media

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"cricidev/site/internal/content"
)

const (
	maxPhotoMB = 10
	maxPDFMB   = 20
	maxPhotos  = 10
	maxTotalMB = 50
)

type Service struct {
	db               *sql.DB
	localDir, active string
	stores           map[string]objectStorage
	identities       map[string]string
	writes           sync.Mutex
	slots            chan struct{}
	rateMutex        sync.Mutex
	rate             map[string]submissionRate
}

func New(ctx context.Context, db *sql.DB, cfg Config) (*Service, error) {
	if cfg.LocalDir == "" {
		cfg.LocalDir = "data/media"
	}
	if cfg.Backend == "" {
		cfg.Backend = "local"
	}
	if cfg.Backend != "local" && cfg.Backend != "s3" {
		return nil, errors.New("backend de mídia deve ser local ou s3")
	}
	dir, err := filepath.Abs(cfg.LocalDir)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, err
	}
	if assets, err := filepath.EvalSymlinks("assets"); err == nil {
		public, err := filepath.Abs(assets)
		if err != nil {
			return nil, err
		}
		if dir == public || strings.HasPrefix(dir, public+string(filepath.Separator)) {
			return nil, errors.New("armazenamento de mídia não pode ocupar o diretório público de assets")
		}
	}
	svc := &Service{
		db: db, localDir: dir, active: cfg.Backend,
		stores:     map[string]objectStorage{"local": localStorage(dir)},
		identities: map[string]string{"local": hashString(dir)},
		slots:      make(chan struct{}, 2), rate: make(map[string]submissionRate),
	}
	if cfg.Backend == "s3" || cfg.S3Bucket != "" {
		store, identity, err := newS3(cfg)
		if err != nil {
			return nil, err
		}
		svc.stores["s3"] = store
		svc.identities["s3"] = identity
	}
	if db != nil {
		if err := svc.validateBindings(ctx, db); err != nil {
			return nil, err
		}
		if err := svc.repairErasedRevisions(ctx); err != nil {
			return nil, err
		}
	}
	return svc, nil
}

func randomID() (string, error) {
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(id[:]), nil
}

type Object struct {
	Backend string `json:"backend"`
	Key     string `json:"key"`
	SHA256  string `json:"sha256"`
	Bytes   int64  `json:"bytes"`
}

const backedAssets = `revoked_at IS NULL AND (approved_at IS NOT NULL OR EXISTS (SELECT 1 FROM admin_requests r WHERE r.id=media_assets.request_id))`

func Inventory(ctx context.Context, dbSnapshot *sql.DB) ([]Object, error) {
	rows, err := dbSnapshot.QueryContext(ctx, `SELECT id,backend,byte_size,sha256,thumbnail_bytes,thumbnail_sha256
		FROM media_assets WHERE `+backedAssets+` ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var objects []Object
	for rows.Next() {
		var file Object
		var thumbBytes int64
		var thumbSHA string
		if err := rows.Scan(&file.Key, &file.Backend, &file.Bytes, &file.SHA256, &thumbBytes, &thumbSHA); err != nil {
			return nil, err
		}
		objects = append(objects, file)
		if thumbBytes > 0 {
			objects = append(objects, Object{Key: file.Key + "-mini", Backend: file.Backend, Bytes: thumbBytes, SHA256: thumbSHA})
		}
	}
	return objects, rows.Err()
}

// LockSnapshot keeps immutable object references available while the database snapshot is copied.
func (s *Service) LockSnapshot() func() {
	s.writes.Lock()
	return s.writes.Unlock
}

func (s *Service) OpenObject(ctx context.Context, obj Object) (io.ReadCloser, error) {
	store, ok := s.stores[obj.Backend]
	if !ok {
		return nil, fs.ErrInvalid
	}
	return store.open(ctx, obj.Key)
}

func (s *Service) PutObject(ctx context.Context, obj Object, source io.Reader) error {
	store, ok := s.stores[obj.Backend]
	if !ok || !validObjectKey(obj.Key) || obj.Bytes <= 0 || obj.Bytes > maxPDFMB<<20 {
		return fs.ErrInvalid
	}
	file, err := os.CreateTemp(s.localDir, ".restore-")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	defer file.Close()
	digest := sha256.New()
	if err := copyExact(ctx, io.MultiWriter(file, digest), source, obj.Bytes); err != nil {
		return err
	}
	if hex.EncodeToString(digest.Sum(nil)) != obj.SHA256 {
		return errors.New("hash de mídia não corresponde ao manifesto")
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	return store.put(ctx, obj.Key, file, obj.Bytes)
}

// DeleteObject is used to roll back objects written to an isolated restore destination.
func (s *Service) DeleteObject(ctx context.Context, obj Object) error {
	store, ok := s.stores[obj.Backend]
	if !ok {
		return fs.ErrInvalid
	}
	return store.remove(ctx, obj.Key)
}

type Photo struct {
	URL           string
	Width, Height int
	Download      bool
}

type asset struct {
	id, backend, kind, sha256, thumbnailSHA256     string
	bytes, thumbnailBytes                          int64
	width, height, thumbnailWidth, thumbnailHeight int
	requestID, approvedAt, revokedAt               sql.NullInt64
	publication, download, card                    bool
}

const assetColumns = "id,backend,kind,byte_size,sha256,width,height,thumbnail_bytes,thumbnail_sha256,thumbnail_width,thumbnail_height,request_id,approved_at,revoked_at,publication,download,card"

func readAsset(row interface{ Scan(...any) error }) (asset, error) {
	var a asset
	err := row.Scan(&a.id, &a.backend, &a.kind, &a.bytes, &a.sha256, &a.width, &a.height, &a.thumbnailBytes, &a.thumbnailSHA256, &a.thumbnailWidth, &a.thumbnailHeight,
		&a.requestID, &a.approvedAt, &a.revokedAt, &a.publication, &a.download, &a.card)
	return a, err
}

func lookupAsset(ctx context.Context, db interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, id string) (asset, error) {
	if !validID(id) {
		return asset{}, sql.ErrNoRows
	}
	return readAsset(db.QueryRowContext(ctx, "SELECT "+assetColumns+" FROM media_assets WHERE id=?", id))
}

func (a asset) usable(kind string) bool {
	return a.kind == kind && a.publication && a.approvedAt.Valid && !a.revokedAt.Valid
}

func (a asset) object(thumbnail bool) Object {
	if thumbnail {
		return Object{Backend: a.backend, Key: a.id + "-mini", SHA256: a.thumbnailSHA256, Bytes: a.thumbnailBytes}
	}
	return Object{Backend: a.backend, Key: a.id, SHA256: a.sha256, Bytes: a.bytes}
}

type UploadLimits struct {
	PhotoMB, PDFMB, Photos, TotalMB int
}

func (s *Service) uploadLimits(ctx context.Context) (UploadLimits, error) {
	var l UploadLimits
	err := s.db.QueryRowContext(ctx, "SELECT photo_mb,pdf_mb,photos,total_mb FROM media_upload_limits WHERE id=1").Scan(&l.PhotoMB, &l.PDFMB, &l.Photos, &l.TotalMB)
	if errors.Is(err, sql.ErrNoRows) {
		return UploadLimits{maxPhotoMB, maxPDFMB, maxPhotos, maxTotalMB}, nil
	}
	return l, err
}

func (l UploadLimits) valid() bool {
	return l.PhotoMB >= 1 && l.PhotoMB <= maxPhotoMB && l.PDFMB >= 1 && l.PDFMB <= maxPDFMB &&
		l.Photos >= 1 && l.Photos <= maxPhotos && l.TotalMB >= 1 && l.TotalMB <= maxTotalMB
}

func (s *Service) repairErasedRevisions(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `SELECT a.id, a.revoked_at FROM media_assets a
		WHERE revoked_at IS NOT NULL AND EXISTS (
			SELECT 1 FROM content_revisions r WHERE json_extract(r.fields_json, '$.asset') = a.id
		)`)
	if err != nil {
		return err
	}
	type revocation struct {
		id   string
		unix int64
	}
	var revoked []revocation
	for rows.Next() {
		var asset revocation
		if err := rows.Scan(&asset.id, &asset.unix); err != nil {
			rows.Close()
			return err
		}
		revoked = append(revoked, asset)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, asset := range revoked {
		if err := content.ApplyAssetRevocation(ctx, tx, asset.id, 0, time.Unix(asset.unix, 0)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// CleanupRevoked retries physical erasure independently of scheduled data retention.
func (s *Service) CleanupRevoked(ctx context.Context) error {
	unlock := s.LockSnapshot()
	defer unlock()
	_, stagedErr := s.db.ExecContext(ctx, `UPDATE media_assets SET revoked_at=unixepoch()
		WHERE revoked_at IS NULL AND approved_at IS NULL AND request_id IS NULL AND created_at <= unixepoch()-3600`)
	_, eraseErr := s.cleanupAssets(ctx)
	return errors.Join(stagedErr, eraseErr, s.cleanupTemporaryFiles(ctx))
}

func (s *Service) cleanupTemporaryFiles(ctx context.Context) error {
	root, err := os.OpenRoot(s.localDir)
	if err != nil {
		return err
	}
	defer root.Close()
	f, err := root.Open(".")
	if err != nil {
		return err
	}
	defer f.Close()
	cutoff := time.Now().Add(-24 * time.Hour)
	var failures error
	for ctx.Err() == nil {
		entries, readErr := f.ReadDir(100)
		for _, entry := range entries {
			name := entry.Name()
			if !strings.HasPrefix(name, ".pending-") && !strings.HasPrefix(name, ".event-zip-") && !strings.HasPrefix(name, ".restore-") {
				continue
			}
			info, err := entry.Info()
			switch {
			case errors.Is(err, fs.ErrNotExist):
			case err != nil:
				failures = errors.Join(failures, err)
			case info.Mode().IsRegular() && info.ModTime().Before(cutoff):
				if err := root.Remove(name); !errors.Is(err, fs.ErrNotExist) {
					failures = errors.Join(failures, err)
				}
			}
		}
		if errors.Is(readErr, io.EOF) {
			return failures
		}
		if readErr != nil {
			return errors.Join(failures, readErr)
		}
	}
	return errors.Join(failures, ctx.Err())
}

func (s *Service) cleanupAssets(ctx context.Context) (int, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+assetColumns+` FROM media_assets
		WHERE revoked_at IS NOT NULL AND deleted_at IS NULL ORDER BY delete_attempted_at, revoked_at, id LIMIT 100`)
	if err != nil {
		return 0, err
	}
	var assets []asset
	for rows.Next() {
		a, err := readAsset(rows)
		if err != nil {
			rows.Close()
			return 0, err
		}
		assets = append(assets, a)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, err
	}
	rows.Close()
	var failures error
	cleaned := 0
	for _, a := range assets {
		if _, err := s.db.ExecContext(ctx, `UPDATE media_assets SET delete_attempted_at=unixepoch() WHERE id=?`, a.id); err != nil {
			return cleaned, errors.Join(failures, err)
		}
		if err := s.eraseAsset(ctx, a); err != nil {
			failures = errors.Join(failures, fmt.Errorf("excluir objeto revogado do backend %s: %w", a.backend, err))
			continue
		}
		cleaned++
	}
	return cleaned, failures
}

func (s *Service) PruneQuarantine(ctx context.Context, cutoff time.Time) (int, error) {
	unlock := s.LockSnapshot()
	defer unlock()
	_, err := s.db.ExecContext(ctx, `UPDATE media_assets SET revoked_at=unixepoch()
		WHERE revoked_at IS NULL AND approved_at IS NULL AND
		NOT EXISTS (SELECT 1 FROM admin_requests r WHERE r.id=media_assets.request_id AND r.hold_until > unixepoch()) AND
		(created_at <= ? OR (request_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM admin_requests r WHERE r.id=media_assets.request_id)))`, cutoff.Unix())
	if err != nil {
		return 0, err
	}
	return s.cleanupAssets(ctx)
}
