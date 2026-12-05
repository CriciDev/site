package content

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"strconv"
	"time"
)

const sqlTime = "2006-01-02T15:04:05.000Z"

type Removal struct {
	Kind, SlugHash, Scope string
	RemovedAt             time.Time
}

func slugHash(slug string) string {
	sum := sha256.Sum256([]byte(slug))
	return hex.EncodeToString(sum[:])
}

func (s *Store) remove(ctx context.Context, kind string, id, expected, actor int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	d, err := current(ctx, tx, kind, id)
	if err != nil {
		return err
	}
	if d.Revision != expected {
		return errStale
	}
	if err := protectCategory(ctx, tx, d); err != nil {
		return err
	}
	at := time.Now().UTC()
	if err := writeRemoval(ctx, tx, Removal{Kind: kind, SlugHash: slugHash(d.Slug), Scope: "document", RemovedAt: at}); err != nil {
		return err
	}
	if err := redactDocument(ctx, tx, d, actor, at); err != nil {
		return err
	}
	return tx.Commit()
}

func redactDocument(ctx context.Context, tx *sql.Tx, d Document, actor int64, at time.Time) error {
	d.Title, d.Fields, d.State = "Conteúdo removido", map[string]string{}, "removed"
	if err := appendRevision(ctx, tx, &d, actor, "remove", "", nil); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE content_revisions SET title=?,fields_json='{}' WHERE document_id=?`, d.Title, d.ID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE content_audit SET reason='' WHERE document_id=?", d.ID); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `
		UPDATE content_documents SET slug=?, removed_at=?, current_revision_id=?, public_revision_id=NULL, first_published_at=NULL WHERE id=?`,
		"~removido-"+strconv.FormatInt(d.ID, 10), at.UTC().Format(sqlTime), d.Revision, d.ID)
	return err
}

func applyMediaRevocations(ctx context.Context, tx *sql.Tx, d Document) error {
	if d.Kind != "media" {
		return nil
	}
	for _, scope := range []string{"download", "card"} {
		if d.Fields[scope] != "false" {
			continue
		}
		var allowed bool
		if err := tx.QueryRowContext(ctx, `
			SELECT EXISTS (SELECT 1 FROM content_revisions
			WHERE document_id=? AND state='published' AND json_extract(fields_json, ?)='true')`,
			d.ID, "$."+scope).Scan(&allowed); err != nil {
			return err
		}
		if !allowed {
			continue
		}
		record := Removal{Kind: d.Kind, SlugHash: slugHash(d.Slug), Scope: scope, RemovedAt: d.UpdatedAt}
		if err := writeRemoval(ctx, tx, record); err != nil {
			return err
		}
		if err := redactRights(ctx, tx, d.ID, record); err != nil {
			return err
		}
	}
	return nil
}

func redactRights(ctx context.Context, tx *sql.Tx, id int64, record Removal) error {
	path := "$." + record.Scope
	_, err := tx.ExecContext(ctx, `
		UPDATE content_revisions SET fields_json=json_set(fields_json, ?, 'false')
		WHERE document_id=? AND created_at<=? AND json_extract(fields_json, ?)='true'`,
		path, id, record.RemovedAt.UTC().Format(sqlTime), path)
	return err
}

func writeRemoval(ctx context.Context, tx *sql.Tx, removal Removal) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO content_removals(kind,slug_hash,scope,removed_at) VALUES(?,?,?,?)
		ON CONFLICT(kind,slug_hash,scope) DO UPDATE SET removed_at=MAX(removed_at,excluded.removed_at)`,
		removal.Kind, removal.SlugHash, removal.Scope, removal.RemovedAt.UTC().Format(sqlTime))
	return err
}

// ReadRemovals reads only the records necessary to reapply removals to older backups.
func ReadRemovals(ctx context.Context, db *sql.DB) ([]Removal, error) {
	rows, err := db.QueryContext(ctx, "SELECT kind,slug_hash,scope,removed_at FROM content_removals ORDER BY kind,slug_hash,scope")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var removals []Removal
	for rows.Next() {
		var removal Removal
		var at string
		if err := rows.Scan(&removal.Kind, &removal.SlugHash, &removal.Scope, &at); err != nil {
			return nil, err
		}
		removal.RemovedAt, err = time.Parse(sqlTime, at)
		if err != nil {
			return nil, err
		}
		removals = append(removals, removal)
	}
	return removals, rows.Err()
}

// ApplyRemovals never reintroduces a public snapshot that predates a removal.
func ApplyRemovals(ctx context.Context, tx *sql.Tx, removals []Removal) error {
	if len(removals) == 0 {
		return nil
	}
	type key struct{ kind, slugHash string }
	records := make(map[key][]Removal)
	for _, removal := range removals {
		if err := writeRemoval(ctx, tx, removal); err != nil {
			return err
		}
		key := key{removal.Kind, removal.SlugHash}
		records[key] = append(records[key], removal)
	}
	docs, err := listDocuments(ctx, tx, currentDocuments+" WHERE d.removed_at IS NULL")
	if err != nil {
		return err
	}
	for _, document := range docs {
		for _, record := range records[key{document.Kind, slugHash(document.Slug)}] {
			switch record.Scope {
			case "document":
				if err := redactDocument(ctx, tx, document, 0, record.RemovedAt); err != nil {
					return err
				}
			case "card", "download":
				if err := redactRights(ctx, tx, document.ID, record); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
