package app

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	migrations "cricidev/site/db"
	"cricidev/site/internal/agenda"
	"cricidev/site/internal/analytics"
	"cricidev/site/internal/auth"
	"cricidev/site/internal/backup"
	"cricidev/site/internal/catalog"
	"cricidev/site/internal/content"
	"cricidev/site/internal/mail"
	"cricidev/site/internal/media"
	"cricidev/site/internal/recap"
	"cricidev/site/internal/requests"
	"cricidev/site/internal/server"
	"cricidev/site/internal/web"
)

type config struct {
	publicURL string
	noIndex   bool
	auth      auth.Config
	media     media.Config
	mail      mail.Config
	backup    *backup.Config
}

func loadConfig(dbPath string) (cfg config, err error) {
	public := strings.TrimRight(env("PUBLIC_URL", "https://criciumadevs.com.br"), "/")
	u, err := url.Parse(public)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery {
		return cfg, errors.New("PUBLIC_URL deve conter somente a origem pública")
	}
	ip := net.ParseIP(u.Hostname())
	local := strings.EqualFold(u.Hostname(), "localhost") || (ip != nil && ip.IsLoopback())
	if u.Scheme != "https" && !(u.Scheme == "http" && local) {
		return cfg, errors.New("PUBLIC_URL requer HTTPS, exceto em loopback para desenvolvimento")
	}
	cfg.publicURL = public
	cfg.noIndex = os.Getenv("SITE_NOINDEX") == "1"
	cfg.auth.ClientID = os.Getenv("GITHUB_CLIENT_ID")
	cfg.auth.ClientSecret = os.Getenv("GITHUB_CLIENT_SECRET")
	for _, raw := range csvEnv("GITHUB_BOOTSTRAP_IDS") {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			return cfg, errors.New("GITHUB_BOOTSTRAP_IDS aceita somente IDs numéricos positivos")
		}
		cfg.auth.BootstrapIDs = append(cfg.auth.BootstrapIDs, id)
	}
	cfg.media = mediaConfig(dbPath)
	cfg.mail = mail.Config{
		Key: os.Getenv("SMTP_MASTER_KEY"), AllowedHosts: csvEnv("SMTP_ALLOWED_HOSTS"),
		AllowedPrivateHosts: csvEnv("SMTP_PRIVATE_RELAY_HOSTS"), TestRecipients: csvEnv("SMTP_TEST_RECIPIENTS"),
	}
	cfg.backup, err = loadBackupConfig()
	return cfg, err
}

func mediaConfig(dbPath string) media.Config {
	return media.Config{
		Backend: os.Getenv("MEDIA_BACKEND"), LocalDir: env("MEDIA_DIR", filepath.Join(filepath.Dir(dbPath), "media")),
		S3Endpoint: os.Getenv("MEDIA_S3_ENDPOINT"), S3Region: os.Getenv("MEDIA_S3_REGION"),
		S3Bucket: os.Getenv("MEDIA_S3_BUCKET"), S3Prefix: os.Getenv("MEDIA_S3_PREFIX"),
		S3AccessKey: os.Getenv("MEDIA_S3_ACCESS_KEY"), S3SecretKey: os.Getenv("MEDIA_S3_SECRET_KEY"),
		S3SessionToken: os.Getenv("MEDIA_S3_SESSION_TOKEN"),
	}
}

func loadBackupConfig() (*backup.Config, error) {
	local, external, key := os.Getenv("BACKUP_LOCAL_DIR"), os.Getenv("BACKUP_EXTERNAL_DIR"), os.Getenv("BACKUP_KEY")
	if local == "" && external == "" && key == "" {
		return nil, nil
	}
	if local == "" || external == "" || key == "" {
		return nil, errors.New("configure os destinos local e externo e BACKUP_KEY para ativar a recuperação")
	}
	hour, err := strconv.Atoi(env("BACKUP_HOUR", "3"))
	if err != nil || hour < 0 || hour > 23 {
		return nil, errors.New("BACKUP_HOUR deve ser um inteiro entre 0 e 23")
	}
	retention, err := strconv.Atoi(env("BACKUP_RETENTION_DAYS", "0"))
	if err != nil || retention < 0 || retention > 3650 {
		return nil, errors.New("BACKUP_RETENTION_DAYS deve ser um inteiro entre 0 e 3650")
	}
	return &backup.Config{LocalDir: local, ExternalDir: external, Key: key, AppVersion: appVersion(), Hour: hour, RetentionDays: retention}, nil
}

func csvEnv(key string) []string {
	var values []string
	for _, part := range strings.Split(os.Getenv(key), ",") {
		if value := strings.TrimSpace(part); value != "" {
			values = append(values, value)
		}
	}
	return values
}

func appVersion() string {
	if version := os.Getenv("APP_VERSION"); version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, setting := range info.Settings {
			if setting.Key == "vcs.revision" {
				return setting.Value
			}
		}
		return info.Main.Version
	}
	return "development"
}

func openState(ctx context.Context, path string) (*sql.DB, *analytics.Store, error) {
	return openStateDB(ctx, path, nil)
}

func openStateWithBackup(ctx context.Context, path string, cfg *backup.Config) (*sql.DB, *analytics.Store, func(), error) {
	var authority *backup.Authority
	var err error
	if cfg != nil {
		authority, err = backup.OpenAuthority(ctx, cfg.ExternalDir, cfg.Key)
		if err != nil {
			return nil, nil, nil, err
		}
		if err := authority.CheckLocalPaths(filepath.Dir(path), path, mediaConfig(path).LocalDir, cfg.LocalDir); err != nil {
			_ = authority.Close()
			return nil, nil, nil, err
		}
	}
	db, store, err := openStateDB(ctx, path, authority)
	if err != nil {
		if authority != nil {
			_ = authority.Close()
		}
		return nil, nil, nil, err
	}
	if authority != nil {
		cfg.Authority = authority
	}
	return db, store, func() {
		if authority != nil {
			flush, stop := context.WithTimeout(context.Background(), 15*time.Second)
			if err := authority.Sync(flush, db); err != nil {
				log.Print("falha ao sincronizar a autoridade externa na parada")
			}
			stop()
		}
		_ = db.Close()
		if authority != nil {
			_ = authority.Close()
		}
	}, nil
}

func openStateDB(ctx context.Context, path string, authority *backup.Authority) (*sql.DB, *analytics.Store, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, nil, err
	}
	if err := os.MkdirAll(filepath.Dir(absolute), 0o700); err != nil {
		return nil, nil, err
	}
	file, err := os.OpenFile(absolute, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, nil, err
	}
	if err := file.Close(); err != nil {
		return nil, nil, err
	}
	uri := url.URL{Scheme: "file", Path: "/" + strings.TrimPrefix(filepath.ToSlash(absolute), "/")}
	params := url.Values{"_pragma": {"foreign_keys(1)", "busy_timeout(5000)", "secure_delete(1)"}}
	uri.RawQuery = params.Encode()
	var db *sql.DB
	if authority == nil {
		db, err = sql.Open("sqlite", uri.String())
	} else {
		db = authority.OpenDB(uri.String())
	}
	if err != nil {
		return nil, nil, err
	}
	db.SetMaxOpenConns(1)
	if authority == nil {
		err = backup.RequireUnenrolled(ctx, db)
	} else {
		err = authority.Prepare(ctx, db)
	}
	if err != nil {
		_ = db.Close()
		return nil, nil, err
	}
	store := analytics.NewStore(db)
	if err := store.Migrate(ctx); err != nil {
		_ = db.Close()
		return nil, nil, err
	}
	if err := migrations.Apply(ctx, db); err != nil {
		_ = db.Close()
		return nil, nil, err
	}
	if authority != nil {
		if err := authority.Sync(ctx, db); err != nil {
			_ = db.Close()
			return nil, nil, err
		}
	}
	return db, store, nil
}

func newPlatform(ctx context.Context, db *sql.DB, cfg config) (*server.Platform, error) {
	files, err := media.New(ctx, db, cfg.media)
	if err != nil {
		return nil, err
	}
	kinds := append(server.SiteKinds(), agenda.Kinds()...)
	kinds = append(kinds, files.Kinds()...)
	kinds = append(kinds, catalog.Kinds()...)
	kinds = append(kinds, recap.Kinds()...)
	editorial := content.New(db, kinds)
	site := &web.Site{BaseURL: cfg.publicURL, NoIndex: cfg.noIndex, Settings: server.SiteLinks(editorial)}
	gate, err := auth.New(ctx, db, site, cfg.auth)
	if err != nil {
		return nil, err
	}
	inbox := requests.New(db)
	smtp, err := mail.New(db, site, cfg.mail, inbox.RecipientAllowed)
	if err != nil {
		return nil, err
	}
	platform := &server.Platform{
		Site: site, Content: editorial, Auth: gate, Media: files, Requests: inbox, Catalog: catalog.NewCache(db), Mail: smtp,
	}
	if cfg.backup != nil {
		platform.Backup, err = backup.New(db, backup.MediaStorage(files), *cfg.backup)
		if err != nil {
			return nil, err
		}
	}
	return platform, nil
}
