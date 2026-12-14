package media

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

type Config struct {
	Backend, LocalDir, S3Endpoint, S3Region, S3Bucket, S3Prefix string
	S3AccessKey, S3SecretKey, S3SessionToken                    string
}

type objectStorage interface {
	put(context.Context, string, io.ReadSeeker, int64) error
	open(context.Context, string) (io.ReadCloser, error)
	remove(context.Context, string) error
}

type localStorage string

func (d localStorage) put(ctx context.Context, key string, body io.ReadSeeker, size int64) error {
	if !validObjectKey(key) && key != storageProbeKey {
		return fs.ErrInvalid
	}
	root, err := os.OpenRoot(string(d))
	if err != nil {
		return err
	}
	defer root.Close()

	id, err := randomID()
	if err != nil {
		return err
	}
	temp := ".pending-" + id
	file, err := root.OpenFile(temp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer root.Remove(temp)
	defer file.Close()

	if err := copyExact(ctx, file, body, size); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	if err := root.Link(temp, key); err != nil {
		return err
	}
	dir, err := root.Open(".")
	if err == nil {
		err = dir.Sync()
		err = errors.Join(err, dir.Close())
	}
	if err != nil {
		_ = root.Remove(key)
	}
	return err
}

func (d localStorage) open(_ context.Context, key string) (io.ReadCloser, error) {
	if !validObjectKey(key) && key != storageProbeKey {
		return nil, fs.ErrInvalid
	}
	root, err := os.OpenRoot(string(d))
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return root.Open(key)
}

func (d localStorage) remove(_ context.Context, key string) error {
	if !validObjectKey(key) && key != storageProbeKey {
		return fs.ErrInvalid
	}
	root, err := os.OpenRoot(string(d))
	if err != nil {
		return err
	}
	defer root.Close()
	err = root.Remove(key)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	dir, err := root.Open(".")
	if err != nil {
		return err
	}
	return errors.Join(dir.Sync(), dir.Close())
}

type s3Storage struct {
	client         *s3.Client
	bucket, prefix string
}

var bucketName = regexp.MustCompile("^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$")

func newS3(cfg Config) (s3Storage, string, error) {
	store := s3Storage{bucket: cfg.S3Bucket, prefix: strings.Trim(cfg.S3Prefix, "/")}
	if !bucketName.MatchString(store.bucket) || strings.Contains(store.bucket, "..") {
		return store, "", errors.New("nome de bucket de mídia inválido")
	}
	if store.prefix != "" && (!fs.ValidPath(store.prefix) || store.prefix == ".") {
		return store, "", errors.New("prefixo de bucket de mídia inválido")
	}
	if cfg.S3Region == "" || cfg.S3AccessKey == "" || cfg.S3SecretKey == "" {
		return store, "", errors.New("região e credenciais S3 de mídia devem ser configuradas")
	}
	opts := s3.Options{
		Region: cfg.S3Region, UsePathStyle: cfg.S3Endpoint != "" || strings.Contains(store.bucket, "."),
		Credentials: aws.NewCredentialsCache(aws.CredentialsProviderFunc(func(context.Context) (aws.Credentials, error) {
			return aws.Credentials{AccessKeyID: cfg.S3AccessKey, SecretAccessKey: cfg.S3SecretKey, SessionToken: cfg.S3SessionToken}, nil
		})),
		RequestChecksumCalculation: aws.RequestChecksumCalculationWhenRequired,
		ResponseChecksumValidation: aws.ResponseChecksumValidationWhenRequired,
		HTTPClient: &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}},
	}
	endpoint := strings.TrimRight(cfg.S3Endpoint, "/")
	if endpoint != "" {
		u, err := url.Parse(endpoint)
		if err != nil || u.Host == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
			return store, "", errors.New("endpoint S3 inválido")
		}
		local := u.Hostname() == "localhost" || net.ParseIP(u.Hostname()).IsLoopback()
		if u.Scheme != "https" && !(local && u.Scheme == "http") {
			return store, "", errors.New("endpoint S3 requer HTTPS")
		}
		opts.BaseEndpoint = &endpoint
	}
	store.client = s3.New(opts)
	identity := hashString(strings.Join([]string{endpoint, cfg.S3Region, store.bucket, store.prefix}, "\n"))
	return store, identity, nil
}

func (s s3Storage) path(key string) *string {
	if s.prefix == "" {
		return &key
	}
	return aws.String(s.prefix + "/" + key)
}

func (s s3Storage) put(ctx context.Context, key string, body io.ReadSeeker, size int64) error {
	if !validObjectKey(key) && key != storageProbeKey {
		return fs.ErrInvalid
	}
	_, err := s.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket: &s.bucket, Key: s.path(key), Body: body, ContentLength: &size, IfNoneMatch: aws.String("*"),
		ContentType: aws.String("application/octet-stream"),
	})
	return err
}

func (s s3Storage) open(ctx context.Context, key string) (io.ReadCloser, error) {
	if !validObjectKey(key) && key != storageProbeKey {
		return nil, fs.ErrInvalid
	}
	out, err := s.client.GetObject(ctx, &s3.GetObjectInput{Bucket: &s.bucket, Key: s.path(key)})
	if err != nil {
		return nil, err
	}
	return out.Body, nil
}

func (s s3Storage) remove(ctx context.Context, key string) error {
	if !validObjectKey(key) && key != storageProbeKey {
		return fs.ErrInvalid
	}
	_, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: &s.bucket, Key: s.path(key)})
	return err
}

func hashString(s string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(s)))
}

func validObjectKey(key string) bool {
	key = strings.TrimSuffix(key, "-mini")
	return validID(key)
}

func validID(id string) bool {
	if len(id) != 32 || id != strings.ToLower(id) {
		return false
	}
	_, err := hex.DecodeString(id)
	return err == nil
}

type contextReader struct {
	ctx context.Context
	io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.Reader.Read(p)
}

func copyExact(ctx context.Context, target io.Writer, source io.Reader, size int64) error {
	if size <= 0 {
		return fs.ErrInvalid
	}
	n, err := io.Copy(target, io.LimitReader(contextReader{ctx, source}, size+1))
	if err != nil {
		return err
	}
	if n != size {
		return fmt.Errorf("tamanho do objeto diferente do esperado")
	}
	return nil
}

func (s *Service) validateBindings(ctx context.Context, db *sql.DB) error {
	rows, err := db.QueryContext(ctx, `SELECT b.name, b.identity FROM media_backends b WHERE
		EXISTS (SELECT 1 FROM media_assets a WHERE a.backend=b.name AND a.deleted_at IS NULL)
		OR EXISTS (SELECT 1 FROM media_asset_copies c WHERE c.backend=b.name)`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var name, identity string
		if err := rows.Scan(&name, &identity); err != nil {
			return err
		}
		if s.identities[name] != identity {
			return fmt.Errorf("backend de mídia %s mudou com objetos no inventário. Migre ou restaure os objetos antes de alterar a configuração", name)
		}
	}
	return rows.Err()
}

func (s *Service) RebindRestoredDB(ctx context.Context, db *sql.DB) error {
	objects, err := Inventory(ctx, db)
	if err != nil {
		return err
	}
	used := make(map[string]bool)
	for _, obj := range objects {
		if s.identities[obj.Backend] == "" {
			return fmt.Errorf("backend %s do backup não configurado no destino", obj.Backend)
		}
		used[obj.Backend] = true
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "DELETE FROM media_asset_copies"); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE media_assets SET revoked_at=COALESCE(revoked_at,unixepoch()),
		deleted_at=COALESCE(deleted_at,unixepoch()) WHERE NOT (`+backedAssets+`)`); err != nil {
		return err
	}
	for name := range used {
		if _, err := tx.ExecContext(ctx, "UPDATE media_backends SET identity=? WHERE name=?", s.identities[name], name); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Service) CheckRestoreIsolation(ctx context.Context, snapshot *sql.DB) error {
	rows, err := snapshot.QueryContext(ctx, `SELECT DISTINCT b.name,b.identity FROM media_backends b
		JOIN media_assets ON media_assets.backend=b.name WHERE `+backedAssets)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var name, identity string
		if err := rows.Scan(&name, &identity); err != nil {
			return err
		}
		if s.identities[name] == "" || s.identities[name] == identity {
			return fmt.Errorf("configure um destino isolado para o backend de mídia %s", name)
		}
	}
	return rows.Err()
}
