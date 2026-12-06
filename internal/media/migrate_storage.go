package media

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"strings"
)

type movedAsset struct {
	id, source string
}

// CopyToBackend runs with the site stopped. Existing copies are verified before being adopted.
func (s *Service) CopyToBackend(ctx context.Context, target string) (int, error) {
	if s.db == nil || s.identities[target] == "" {
		return 0, errors.New("configure o backend de destino antes de migrar a mídia")
	}
	unlock := s.LockSnapshot()
	defer unlock()
	inventory, err := Inventory(ctx, s.db)
	if err != nil {
		return 0, err
	}
	var assets []movedAsset
	for _, obj := range inventory {
		if obj.Backend != target && !strings.HasSuffix(obj.Key, "-mini") {
			assets = append(assets, movedAsset{id: obj.Key, source: obj.Backend})
		}
	}
	if len(assets) == 0 {
		return 0, nil
	}
	var missing []Object
	for _, source := range inventory {
		if source.Backend == target {
			continue
		}
		destination := source
		destination.Backend = target
		if err := s.verifyObject(ctx, destination); err != nil {
			if !missingObject(err) {
				return 0, fmt.Errorf("conferir objeto de destino em %s: %w", target, err)
			}
			missing = append(missing, source)
		}
	}
	if err := s.stageCopies(ctx, assets, target); err != nil {
		return 0, err
	}
	for _, obj := range missing {
		if err := s.migrateObject(ctx, obj, target); err != nil {
			return 0, fmt.Errorf("cópia de objeto de %s para %s: %w", obj.Backend, target, err)
		}
	}
	if err := s.cutover(ctx, assets, target); err != nil {
		return 0, err
	}
	return len(assets), nil
}

func (s *Service) bindBackend(ctx context.Context, tx *sql.Tx, name string) error {
	result, err := tx.ExecContext(ctx, `INSERT INTO media_backends(name,identity) VALUES(?,?)
		ON CONFLICT(name) DO UPDATE SET identity=excluded.identity
		WHERE media_backends.identity=excluded.identity OR (
			NOT EXISTS (SELECT 1 FROM media_assets a WHERE a.backend=excluded.name AND a.deleted_at IS NULL)
			AND NOT EXISTS (SELECT 1 FROM media_asset_copies c WHERE c.backend=excluded.name)
		)`, name, s.identities[name])
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return errors.New("identidade do backend de mídia mudou")
	}
	return nil
}

func (s *Service) stageCopies(ctx context.Context, assets []movedAsset, target string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.bindBackend(ctx, tx, target); err != nil {
		return err
	}
	for _, a := range assets {
		if _, err := tx.ExecContext(ctx, "INSERT INTO media_asset_copies(asset_id,backend) VALUES(?,?) ON CONFLICT DO NOTHING", a.id, target); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Service) migrateObject(ctx context.Context, source Object, target string) error {
	destination := source
	destination.Backend = target
	from, err := s.OpenObject(ctx, source)
	if err != nil {
		return err
	}
	defer from.Close()
	if err := s.PutObject(ctx, destination, from); err != nil {
		return err
	}
	return s.verifyObject(ctx, destination)
}

func missingObject(err error) bool {
	var response interface{ HTTPStatusCode() int }
	return errors.Is(err, fs.ErrNotExist) || errors.As(err, &response) && response.HTTPStatusCode() == http.StatusNotFound
}

func (s *Service) verifyObject(ctx context.Context, obj Object) error {
	body, err := s.OpenObject(ctx, obj)
	if err != nil {
		return err
	}
	defer body.Close()
	digest := sha256.New()
	if err := copyExact(ctx, digest, body, obj.Bytes); err != nil {
		return err
	}
	if hex.EncodeToString(digest.Sum(nil)) != obj.SHA256 {
		return errors.New("objeto existente não corresponde ao hash do inventário")
	}
	return nil
}

func (s *Service) cutover(ctx context.Context, assets []movedAsset, target string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, a := range assets {
		change, err := tx.ExecContext(ctx, "UPDATE media_assets SET backend=? WHERE id=? AND backend=? AND revoked_at IS NULL", target, a.id, a.source)
		if err != nil {
			return err
		}
		n, err := change.RowsAffected()
		if err != nil {
			return err
		}
		if n != 1 {
			return errors.New("o inventário mudou durante a manutenção")
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO media_asset_copies(asset_id,backend) VALUES(?,?) ON CONFLICT DO NOTHING", a.id, a.source); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM media_asset_copies WHERE asset_id=? AND backend=?", a.id, target); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Service) copyBackends(ctx context.Context, assetID string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT backend FROM media_asset_copies WHERE asset_id=?", assetID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var backends []string
	for rows.Next() {
		var backend string
		if err := rows.Scan(&backend); err != nil {
			return nil, err
		}
		backends = append(backends, backend)
	}
	return backends, rows.Err()
}

func (s *Service) eraseAsset(ctx context.Context, a asset) error {
	backends, err := s.copyBackends(ctx, a.id)
	if err != nil {
		return err
	}
	for _, backend := range append(backends, a.backend) {
		a.backend = backend
		err = errors.Join(err, s.DeleteObject(ctx, a.object(false)))
		if a.thumbnailBytes > 0 {
			err = errors.Join(err, s.DeleteObject(ctx, a.object(true)))
		}
	}
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "DELETE FROM media_asset_copies WHERE asset_id=?", a.id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE media_assets SET deleted_at=unixepoch(), request_id=NULL,
		publication=0, download=0, card=0, approved_by=NULL WHERE id=?`, a.id); err != nil {
		return err
	}
	return tx.Commit()
}
