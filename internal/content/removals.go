package content

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"strconv"
	"strings"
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
	if err := removeDocument(ctx, tx, d, actor, time.Now()); err != nil {
		return err
	}
	return tx.Commit()
}

func removeDocument(ctx context.Context, tx *sql.Tx, d Document, actor int64, at time.Time) error {
	hash := slugHash(d.Slug)
	if err := writeRemoval(ctx, tx, Removal{Kind: d.Kind, SlugHash: hash, Scope: "document", RemovedAt: at}); err != nil {
		return err
	}
	if err := redactDocument(ctx, tx, d, actor, at); err != nil {
		return err
	}
	return redactReferences(ctx, tx, map[string]map[string]bool{d.Kind: {hash: true}})
}

func redactDocument(ctx context.Context, tx *sql.Tx, d Document, actor int64, at time.Time) error {
	d.Title, d.Fields, d.State = "Conteúdo removido", map[string]string{}, "removed"
	if err := appendRevision(ctx, tx, &d, actor, "remove", "", nil); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE content_documents SET slug=?, removed_at=?, current_revision_id=?, public_revision_id=NULL, first_published_at=NULL WHERE id=?`,
		"~removido-"+strconv.FormatInt(d.ID, 10), at.UTC().Format(sqlTime), d.Revision, d.ID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE content_revisions SET title=?,fields_json='{}' WHERE document_id=?`, d.Title, d.ID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE content_audit SET reason='' WHERE document_id=?", d.ID); err != nil {
		return err
	}
	return nil
}

type revisionReference struct {
	target, source, field string
}

var revisionReferences = []revisionReference{
	{"media", "event", "cover"},
	{"media", "ecosystem", "image"},
	{"media", "contributor", "image"},
	{"media", "partner", "image"},
	{"event", "media", "event"},
	{"event", "material", "event"},
	{"event", "contributor", "event"},
	{"project", "contributor", "project"},
	{"category", "event", "category"},
	{"contributor", "project", "maintainers"},
	{"material", "project", "materials"},
	{"", "milestone", "url"},
}

func redactReferences(ctx context.Context, tx *sql.Tx, removed map[string]map[string]bool) error {
	if len(removed) == 0 {
		return nil
	}
	for _, reference := range revisionReferences {
		if reference.target != "" && len(removed[reference.target]) == 0 {
			continue
		}
		path := "$." + reference.field
		rows, err := tx.QueryContext(ctx, `SELECT r.id, json_extract(r.fields_json, ?)
			FROM content_revisions r JOIN content_documents d ON d.id=r.document_id
			WHERE d.kind=? AND coalesce(json_extract(r.fields_json, ?), '')<>''`, path, reference.source, path)
		if err != nil {
			return err
		}
		type revisionUpdate struct {
			id    int64
			value string
		}
		var updates []revisionUpdate
		for rows.Next() {
			var id int64
			var value string
			if err := rows.Scan(&id, &value); err != nil {
				rows.Close()
				return err
			}
			lines := strings.Split(value, "\n")
			kept := lines[:0]
			for _, line := range lines {
				target, slug := reference.destination(ctx, line)
				if !removed[target][slugHash(slug)] {
					kept = append(kept, line)
				}
			}
			if len(kept) != len(lines) {
				updates = append(updates, revisionUpdate{id, strings.TrimSpace(strings.Join(kept, "\n"))})
			}
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		for _, update := range updates {
			if _, err := tx.ExecContext(ctx, `UPDATE content_revisions SET fields_json =
				CASE WHEN ? = 'image' THEN json_set(fields_json, ?, '', '$.image_authorized', 'false')
					ELSE json_set(fields_json, ?, ?) END WHERE id=?`,
				reference.field, path, path, update.value, update.id); err != nil {
				return err
			}
		}
	}
	return nil
}

func checkRemovedReferences(ctx context.Context, tx *sql.Tx, d Document) error {
	for _, reference := range revisionReferences {
		if reference.source != d.Kind {
			continue
		}
		for line := range strings.SplitSeq(d.Fields[reference.field], "\n") {
			target, slug := reference.destination(ctx, line)
			if !validSlug(slug) {
				continue
			}
			var removed bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS (
				SELECT 1 FROM content_removals WHERE kind=? AND slug_hash=? AND scope='document'
			)`, target, slugHash(slug)).Scan(&removed); err != nil {
				return err
			}
			if removed {
				return fieldError("A referência foi removida. Selecione um registro disponível.")
			}
		}
	}
	return nil
}

// ApplyAssetRevocation removes editorial data that still points to a revoked file.
func ApplyAssetRevocation(ctx context.Context, tx *sql.Tx, id string, actor int64, at time.Time) error {
	docs, err := listDocuments(ctx, tx, currentDocuments+`
		WHERE d.removed_at IS NULL AND d.kind IN ('media', 'material') AND EXISTS (
			SELECT 1 FROM content_revisions r WHERE r.id IN (d.current_revision_id, d.public_revision_id)
			AND json_extract(r.fields_json, '$.asset')=?
		)`, id)
	if err != nil {
		return err
	}
	for _, d := range docs {
		live, err := public(ctx, tx, "d.id", d.Kind, d.ID)
		switch {
		case err == nil && live.Fields["asset"] != id:
			// The revoked asset affected only the draft. Keep the unaffected live edition.
			previous := live.Revision
			live.State = Draft
			if err := appendRevision(ctx, tx, &live, actor, "restore", "", previous); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE content_documents SET current_revision_id=? WHERE id=?`, live.Revision, d.ID); err != nil {
				return err
			}
		case err == nil || err == sql.ErrNoRows:
			if err := removeDocument(ctx, tx, d, actor, at); err != nil {
				return err
			}
		default:
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE content_audit SET reason='' WHERE revision_id IN (
		SELECT id FROM content_revisions WHERE json_extract(fields_json, '$.asset')=?
	)`, id); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE content_revisions SET title='Conteúdo removido', fields_json='{}', state='removed'
		WHERE json_extract(fields_json, '$.asset')=?`, id)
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
	removed := make(map[string]map[string]bool)
	for _, removal := range removals {
		if err := writeRemoval(ctx, tx, removal); err != nil {
			return err
		}
		key := key{removal.Kind, removal.SlugHash}
		records[key] = append(records[key], removal)
		if removal.Scope == "document" {
			if removed[removal.Kind] == nil {
				removed[removal.Kind] = make(map[string]bool)
			}
			removed[removal.Kind][removal.SlugHash] = true
		}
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
	return redactReferences(ctx, tx, removed)
}
