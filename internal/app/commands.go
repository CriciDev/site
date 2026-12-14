package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"cricidev/site/internal/backup"
	"cricidev/site/internal/content"
	"cricidev/site/internal/media"
)

func Command(ctx context.Context, args []string) error {
	if len(args) == 1 {
		switch args[0] {
		case "health":
			return healthCheck(ctx)
		case "backup":
			return runBackup(ctx)
		}
	}
	if len(args) == 3 && args[0] == "restore" {
		return runRestore(ctx, args[1], args[2])
	}
	if len(args) == 2 && args[0] == "media-migrate" && (args[1] == "local" || args[1] == "s3") {
		return migrateMedia(ctx, args[1])
	}
	return errors.New("uso: site [health | backup | restore ARQUIVO BANCO_DESTINO | media-migrate local|s3]")
}

func migrateMedia(ctx context.Context, target string) error {
	dbPath := env("DB_PATH", "data/cricidev.db")
	if _, err := os.Stat(dbPath); err != nil {
		return err
	}
	cfg, err := loadBackupConfig()
	if err != nil {
		return err
	}
	db, _, closeState, err := openStateWithBackup(ctx, dbPath, cfg)
	if err != nil {
		return err
	}
	defer closeState()
	files, err := media.New(ctx, db, mediaConfig(dbPath))
	if err != nil {
		return err
	}
	count, err := files.CopyToBackend(ctx, target)
	if err == nil && cfg != nil {
		err = cfg.Authority.Sync(ctx, db)
	}
	if err == nil {
		fmt.Printf("%d registros conferidos e migrados para %s.\n", count, target)
	}
	return err
}

func healthCheck(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, displayURL(env("ADDR", ":8080"))+"/health", nil)
	if err != nil {
		return err
	}
	client := &http.Client{
		Timeout: 3 * time.Second, Transport: &http.Transport{},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("health retornou HTTP %d", res.StatusCode)
	}
	return nil
}

func runBackup(ctx context.Context) error {
	cfg, err := loadBackupConfig()
	if err != nil {
		return err
	}
	if cfg == nil {
		return errors.New("configure os diretórios de backup e a chave externa")
	}
	dbPath := env("DB_PATH", "data/cricidev.db")
	if _, err := os.Stat(dbPath); err != nil {
		return err
	}
	db, _, closeState, err := openStateWithBackup(ctx, dbPath, cfg)
	if err != nil {
		return err
	}
	defer closeState()
	files, err := media.New(ctx, db, mediaConfig(dbPath))
	if err != nil {
		return err
	}
	svc, err := backup.New(db, backup.MediaStorage(files), *cfg)
	if err != nil {
		return err
	}
	info, err := svc.Backup(ctx)
	if err == nil {
		fmt.Printf("Cópia externa verificada: %s, %d bytes\n", info.Name, info.Bytes)
	}
	return err
}

func runRestore(ctx context.Context, archive, target string) error {
	current, err := filepath.Abs(env("DB_PATH", "data/cricidev.db"))
	if err != nil {
		return err
	}
	newPath, err := filepath.Abs(target)
	if err != nil {
		return err
	}
	if filepath.Dir(newPath) == filepath.Dir(current) {
		return errors.New("use um diretório separado para o banco e os objetos da restauração")
	}
	key := os.Getenv("BACKUP_KEY")
	authority, err := backup.OpenAuthority(ctx, os.Getenv("BACKUP_EXTERNAL_DIR"), key)
	if err != nil {
		return err
	}
	defer authority.Close()
	if err := authority.CheckLocalPaths(filepath.Dir(newPath)); err != nil {
		return err
	}
	targetMedia := mediaConfig(newPath)
	targetMedia.LocalDir = env("RESTORE_MEDIA_DIR", filepath.Join(filepath.Dir(newPath), "media"))
	if err := authority.CheckLocalPaths(targetMedia.LocalDir); err != nil {
		return err
	}
	if targetMedia.S3Bucket != "" || targetMedia.Backend == "s3" {
		targetMedia.S3Bucket = env("RESTORE_MEDIA_S3_BUCKET", targetMedia.S3Bucket)
		targetMedia.S3Prefix = env("RESTORE_MEDIA_S3_PREFIX", targetMedia.S3Prefix)
		targetMedia.S3Endpoint = env("RESTORE_MEDIA_S3_ENDPOINT", targetMedia.S3Endpoint)
		active := mediaConfig(current)
		if targetMedia.S3Bucket == active.S3Bucket && targetMedia.S3Prefix == active.S3Prefix && targetMedia.S3Endpoint == active.S3Endpoint {
			return errors.New("configure um bucket ou prefixo S3 separado para a restauração")
		}
	}
	files, err := media.New(ctx, nil, targetMedia)
	if err != nil {
		return err
	}
	ctx = content.WithReferenceOrigin(ctx, os.Getenv("PUBLIC_URL"))
	info, err := backup.Restore(ctx, archive, newPath, key, backup.MediaStorage(files), authority.Reconcile)
	if err == nil {
		fmt.Printf("Arquivo %s restaurado com schema %d. Abra o ambiente isolado para conferir os fluxos.\n", info.Name, info.SchemaVersion)
	}
	return err
}
