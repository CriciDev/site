package content

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

type change struct {
	Action, Title, Reason string
	Fields                map[string]string
	RestoreFrom           int64
	EventMaterialOnly     bool
}

var errMaterialScope = errors.New("A publicação e a revisão pelo organizador exigem vínculo do material a um evento.")

func (s *Store) update(ctx context.Context, kind string, id, expected, actor int64, input change) error {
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
	var reason string
	var restoredFrom any
	switch input.Action {
	case "save", "review", "publish":
		d.Title, d.Fields = input.Title, input.Fields
		d.State = Draft
		if input.Action == "review" {
			d.State = Review
		}
		if input.Action == "publish" {
			d.State = Published
		}
		if err := s.validate(ctx, tx, &d, d.State != Draft); err != nil {
			return err
		}
	case "return":
		if d.State != Review {
			return fieldError("O conteúdo não está em revisão.")
		}
		reason = strings.TrimSpace(input.Reason)
		if reason == "" || !validText(reason, 600, false) {
			return fieldError("Informe o motivo da devolução em até 600 caracteres.")
		}
		d.State = Draft
	case "unpublish":
		if _, err := public(ctx, tx, "d.id", d.Kind, d.ID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return fieldError("Este conteúdo ainda não foi publicado.")
			}
			return err
		}
		if err := protectCategory(ctx, tx, d); err != nil {
			return err
		}
		d.State = Archived
	case "restore":
		d, err = revision(ctx, tx, kind, id, input.RestoreFrom)
		if err != nil {
			return err
		}
		if d.State == "removed" {
			return fieldError("Esta revisão foi removida definitivamente.")
		}
		d.State = Draft
		if err := s.validate(ctx, tx, &d, true); err != nil {
			return err
		}
		restoredFrom = d.Revision
	default:
		return fieldError("Ação desconhecida.")
	}
	if err := checkRemovedReferences(ctx, tx, d); err != nil {
		return err
	}
	if input.EventMaterialOnly {
		if err := checkMaterialScope(ctx, tx, d, input.Action); err != nil {
			return err
		}
	}
	if err := appendRevision(ctx, tx, &d, actor, input.Action, reason, restoredFrom); err != nil {
		return err
	}
	if d.State == Published {
		if err := applyMediaRevocations(ctx, tx, d); err != nil {
			return err
		}
	}
	res, err := tx.ExecContext(ctx, `
		UPDATE content_documents SET current_revision_id=?,
			public_revision_id=CASE ? WHEN 'published' THEN ? WHEN 'archived' THEN NULL ELSE public_revision_id END,
			first_published_at=CASE WHEN ?='published' THEN COALESCE(first_published_at,?) ELSE first_published_at END
		WHERE id=? AND current_revision_id=? AND removed_at IS NULL`,
		d.Revision, d.State, d.Revision, d.State, d.UpdatedAt.UTC().Format(sqlTime), id, expected)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n != 1 {
		return errStale
	}
	return tx.Commit()
}

func checkMaterialScope(ctx context.Context, tx *sql.Tx, d Document, action string) error {
	switch action {
	case "publish", "restore", "return", "unpublish":
		if action != "unpublish" && d.Fields["event"] == "" {
			return errMaterialScope
		}
		previous, err := public(ctx, tx, "d.id", d.Kind, d.ID)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if previous.ID != 0 && previous.Fields["event"] == "" {
			return errMaterialScope
		}
	}
	return nil
}

func protectCategory(ctx context.Context, tx *sql.Tx, d Document) error {
	if d.Kind != "category" {
		return nil
	}
	var used bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS (
		SELECT 1 FROM content_documents e JOIN content_revisions r ON r.id=e.public_revision_id
		WHERE e.kind='event' AND e.removed_at IS NULL AND json_extract(r.fields_json,'$.category')=?
	)`, d.Slug).Scan(&used)
	if err == nil && used {
		return fieldError("Esta categoria aparece no histórico. Marque-a como inativa para impedir novas associações.")
	}
	return err
}

func revision(ctx context.Context, db Queries, kind string, id, revisionID int64) (Document, error) {
	return readDocument(db.QueryRowContext(ctx, "SELECT "+documentColumns+`
		FROM content_documents d JOIN content_revisions v ON v.document_id=d.id
		WHERE d.kind=? AND d.id=? AND v.id=? AND d.removed_at IS NULL`, kind, id, revisionID))
}

type auditEntry struct {
	Revision, Actor      int64
	Action, Reason, Date string
}

func (s *Store) history(ctx context.Context, id int64) ([]auditEntry, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT v.id,v.author_id,COALESCE(a.action,'publish'),COALESCE(a.reason,''),v.created_at
		FROM content_revisions v LEFT JOIN content_audit a ON a.revision_id=v.id
		WHERE v.document_id=? ORDER BY v.id DESC`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var entries []auditEntry
	for rows.Next() {
		var entry auditEntry
		var date string
		if err := rows.Scan(&entry.Revision, &entry.Actor, &entry.Action, &entry.Reason, &date); err != nil {
			return nil, err
		}
		created, err := time.Parse(time.RFC3339Nano, date)
		if err != nil {
			return nil, err
		}
		entry.Date = created.UTC().Format("02/01/2006 15:04") + " UTC"
		entries = append(entries, entry)
	}
	return entries, rows.Err()
}

func (s *Store) duplicate(ctx context.Context, kind string, id, expected, actor int64, usePublic bool) (Document, error) {
	spec, ok := s.kinds[kind]
	if !ok || spec.Duplicate == nil {
		return Document{}, fieldError("Este tipo de conteúdo não admite duplicação.")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Document{}, err
	}
	defer tx.Rollback()
	source, err := current(ctx, tx, kind, id)
	if err != nil {
		return Document{}, err
	}
	if source.Revision != expected {
		return Document{}, errStale
	}
	if usePublic {
		source, err = public(ctx, tx, "d.id", kind, id)
		if err != nil {
			return Document{}, err
		}
	}
	title := []rune(source.Title)
	copy, err := s.createDraft(ctx, tx, Document{
		Kind: kind, Title: "Cópia de " + string(title[:min(len(title), 171)]),
		Fields: spec.Duplicate(source.Fields),
	}, actor, "duplicate")
	if err != nil {
		return Document{}, err
	}
	return copy, tx.Commit()
}
