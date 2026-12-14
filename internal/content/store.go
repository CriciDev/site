package content

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

const (
	Draft     = "draft"
	Review    = "review"
	Published = "published"
	Archived  = "archived"
)

var errStale = errors.New("O conteúdo mudou enquanto você editava. Reabra a versão atual.")

type Document struct {
	ID                     int64
	Kind, Slug, Title      string
	Fields                 map[string]string
	Revision               int64
	State                  string
	UpdatedAt, PublishedAt time.Time
}

type Option struct {
	Value, Label string
}

type Field struct {
	Key, Label, Type string
	Required         bool
	Options          []Option
	Hint             string
}

type Kind struct {
	Key, Label string
	Fields     []Field
	Validate   func(context.Context, Document, bool) error
	Duplicate  func(map[string]string) map[string]string
}

type Store struct {
	db    *sql.DB
	kinds map[string]Kind
}

func New(db *sql.DB, kinds []Kind) *Store {
	s := &Store{db: db, kinds: make(map[string]Kind, len(kinds))}
	for _, kind := range kinds {
		s.kinds[kind.Key] = kind
	}
	return s
}

type Queries interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

type validationKey struct{}

// ValidationDB lets domain validators read references through the editorial transaction.
func ValidationDB(ctx context.Context) Queries {
	db, _ := ctx.Value(validationKey{}).(Queries)
	return db
}

func Reference(ctx context.Context, kind, slug string) (Document, error) {
	db := ValidationDB(ctx)
	if db == nil {
		return Document{}, errors.New("Referência indisponível.")
	}
	return public(ctx, db, "d.slug", kind, slug)
}

const documentColumns = "d.id, d.kind, d.slug, v.title, v.fields_json, v.id, v.state, v.created_at, d.first_published_at"
const publicDocuments = "SELECT " + documentColumns + " FROM content_documents d JOIN content_revisions v ON v.id=d.public_revision_id"
const currentDocuments = "SELECT " + documentColumns + " FROM content_documents d JOIN content_revisions v ON v.id=d.current_revision_id"

func (s *Store) ListPublic(ctx context.Context, kind string) ([]Document, error) {
	return listDocuments(ctx, s.db, publicDocuments+`
		WHERE d.kind=? AND d.removed_at IS NULL AND v.state='published'
		ORDER BY v.id DESC`, kind)
}

func (s *Store) Public(ctx context.Context, kind, slug string) (Document, error) {
	return public(ctx, s.db, "d.slug", kind, slug)
}

func (s *Store) PublicID(ctx context.Context, kind string, id int64) (Document, error) {
	return public(ctx, s.db, "d.id", kind, id)
}

func public(ctx context.Context, db Queries, column, kind string, value any) (Document, error) {
	return readDocument(db.QueryRowContext(ctx, publicDocuments+`
		WHERE d.kind=? AND d.removed_at IS NULL AND v.state='published' AND `+column+"=?",
		kind, value))
}

func current(ctx context.Context, db Queries, kind string, id int64) (Document, error) {
	return readDocument(db.QueryRowContext(ctx, currentDocuments+" WHERE d.kind=? AND d.id=? AND d.removed_at IS NULL", kind, id))
}

func readDocument(row interface{ Scan(...any) error }) (Document, error) {
	var d Document
	var fields, created string
	var published sql.NullString
	if err := row.Scan(&d.ID, &d.Kind, &d.Slug, &d.Title, &fields, &d.Revision, &d.State, &created, &published); err != nil {
		return d, err
	}
	if err := json.Unmarshal([]byte(fields), &d.Fields); err != nil {
		return d, err
	}
	var err error
	d.UpdatedAt, err = time.Parse(time.RFC3339Nano, created)
	if err == nil && published.Valid {
		d.PublishedAt, err = time.Parse(time.RFC3339Nano, published.String)
	}
	return d, err
}

func listDocuments(ctx context.Context, db Queries, query string, args ...any) ([]Document, error) {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var documents []Document
	for rows.Next() {
		document, err := readDocument(rows)
		if err != nil {
			return nil, err
		}
		documents = append(documents, document)
	}
	return documents, rows.Err()
}

func (s *Store) CreateDraftTx(ctx context.Context, tx *sql.Tx, kind, title string, actor int64) (Document, error) {
	return s.CreateDraftTxWithFields(ctx, tx, kind, title, nil, actor)
}

func (s *Store) CreateDraftTxWithFields(ctx context.Context, tx *sql.Tx, kind, title string, fields map[string]string, actor int64) (Document, error) {
	return s.createDraft(ctx, tx, Document{Kind: kind, Title: title, Fields: fields}, actor, "create")
}

func (s *Store) createDraft(ctx context.Context, tx *sql.Tx, d Document, actor int64, action string) (Document, error) {
	d.State = Draft
	explicitSlug := d.Slug != ""
	if !explicitSlug {
		d.Slug = slugFor(d.Title)
	}
	if !validSlug(d.Slug) {
		return d, fieldError("Use letras minúsculas, números e hífens no endereço.")
	}
	if err := s.validate(ctx, tx, &d, false); err != nil {
		return d, err
	}
	if err := checkRemovedReferences(ctx, tx, d); err != nil {
		return d, err
	}
	err := insertDocument(ctx, tx, &d)
	if errors.Is(err, sql.ErrNoRows) && !explicitSlug {
		d.Slug = strings.TrimRight(d.Slug[:min(len(d.Slug), 85)], "-") + "-" + strings.ToLower(rand.Text())
		if err = s.validate(ctx, tx, &d, false); err == nil {
			err = insertDocument(ctx, tx, &d)
		}
	}
	if errors.Is(err, sql.ErrNoRows) {
		return d, fieldError("Este endereço já está reservado. Use outro.")
	}
	if err != nil {
		return d, err
	}
	if err := appendRevision(ctx, tx, &d, actor, action, "", nil); err != nil {
		return d, err
	}
	_, err = tx.ExecContext(ctx, "UPDATE content_documents SET current_revision_id=? WHERE id=?", d.Revision, d.ID)
	return d, err
}

func insertDocument(ctx context.Context, tx *sql.Tx, d *Document) error {
	return tx.QueryRowContext(ctx, `
		INSERT INTO content_documents(kind,slug)
		SELECT ?,? WHERE NOT EXISTS (SELECT 1 FROM content_removals WHERE kind=? AND slug_hash=? AND scope='document')
		ON CONFLICT(kind,slug) DO NOTHING RETURNING id`,
		d.Kind, d.Slug, d.Kind, slugHash(d.Slug)).Scan(&d.ID)
}

func appendRevision(ctx context.Context, tx *sql.Tx, d *Document, actor int64, action, reason string, restoredFrom any) error {
	fields, err := json.Marshal(d.Fields)
	if err != nil {
		return err
	}
	var created string
	err = tx.QueryRowContext(ctx, `
		INSERT INTO content_revisions(document_id,title,fields_json,state,author_id,restored_from_id)
		VALUES(?,?,?,?,?,?) RETURNING id,created_at`,
		d.ID, d.Title, string(fields), d.State, actor, restoredFrom).Scan(&d.Revision, &created)
	if err != nil {
		return err
	}
	d.UpdatedAt, err = time.Parse(time.RFC3339Nano, created)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO content_audit(document_id,revision_id,action,reason,actor_id) VALUES(?,?,?,?,?)",
		d.ID, d.Revision, action, reason, actor)
	return err
}
