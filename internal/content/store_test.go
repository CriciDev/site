package content

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"cricidev/site/internal/auth"
	_ "modernc.org/sqlite"
)

func testDB(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	db.SetMaxOpenConns(1)
	if _, err := db.Exec("PRAGMA foreign_keys=ON"); err != nil {
		t.Fatal(err)
	}
	return db
}

func testStore(t *testing.T, kinds ...Kind) *Store {
	t.Helper()
	db := testDB(t, ":memory:")
	schema, err := os.ReadFile("../../db/migrations/002_content.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(schema)); err != nil {
		t.Fatal(err)
	}
	return New(db, kinds)
}

func draft(t *testing.T, store *Store, kind, title string) Document {
	t.Helper()
	tx, err := store.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	d, err := store.CreateDraftTx(t.Context(), tx, kind, title, 22)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	return d
}

func latest(t *testing.T, store *Store, d Document) Document {
	t.Helper()
	d, err := current(t.Context(), store.db, d.Kind, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func revise(t *testing.T, store *Store, d Document, action, title string, fields map[string]string) Document {
	t.Helper()
	if err := store.update(t.Context(), d.Kind, d.ID, d.Revision, 22, change{Action: action, Title: title, Fields: fields}); err != nil {
		t.Fatal(err)
	}
	return latest(t, store, d)
}

func TestEditorialWorkflowKeepsLiveSnapshotAndCreatesNewRestoration(t *testing.T) {
	store := testStore(t, Kind{Key: "event", Fields: []Field{
		{Key: "date", Label: "Data", Type: "date", Required: true},
	}, Duplicate: func(_ map[string]string) map[string]string { return nil }})
	d := draft(t, store, "event", "Edição aberta")
	if d.Slug != "edicao-aberta" {
		t.Fatalf("unexpected slug: %s", d.Slug)
	}
	fields := map[string]string{"date": "2026-11-30"}
	d = revise(t, store, d, "review", "Primeira edição", fields)
	if d.State != Review {
		t.Fatalf("expected review, got %s", d.State)
	}
	if _, err := store.Public(t.Context(), d.Kind, d.Slug); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("review appeared in public repository: %v", err)
	}
	pub := revise(t, store, d, "publish", "Primeira edição", fields)
	d = revise(t, store, pub, "save", "Novo rascunho", map[string]string{})
	live, err := store.PublicID(t.Context(), pub.Kind, pub.ID)
	if err != nil || live.Title != pub.Title || live.Revision != pub.Revision || live.PublishedAt.IsZero() {
		t.Fatalf("changed live revision: %+v (%v)", live, err)
	}
	if err := store.update(t.Context(), pub.Kind, pub.ID, pub.Revision, 22, change{Action: "unpublish"}); !errors.Is(err, errStale) {
		t.Fatalf("stale action was not recognized: %v", err)
	}
	if err := store.update(t.Context(), d.Kind, d.ID, d.Revision, 22, change{Action: "restore", RestoreFrom: pub.Revision}); err != nil {
		t.Fatal(err)
	}
	restored := latest(t, store, d)
	if restored.State != Draft || restored.Revision <= d.Revision || restored.Title != live.Title {
		t.Fatalf("expected a new draft from the published snapshot: %+v", restored)
	}
	copy, err := store.duplicate(t.Context(), pub.Kind, pub.ID, restored.Revision, 22, true)
	if err != nil || copy.State != Draft || copy.Slug == pub.Slug || copy.Fields["date"] != "" {
		t.Fatalf("incorrect draft duplication: %+v (%v)", copy, err)
	}
}

func TestReferenceValidationAndCategoryHistory(t *testing.T) {
	store := testStore(t, Kind{Key: "category"}, Kind{Key: "event", Fields: []Field{{Key: "category"}},
		Validate: func(ctx context.Context, d Document, publish bool) error {
			if !publish {
				return nil
			}
			_, err := Reference(ctx, "category", d.Fields["category"])
			return err
		},
	})
	category := draft(t, store, "category", "Meetup")
	event := draft(t, store, "event", "Encontro")
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	publish := change{Action: "publish", Title: event.Title, Fields: map[string]string{"category": category.Slug}}
	err := store.update(ctx, event.Kind, event.ID, event.Revision, 22, publish)
	var validation fieldError
	if !errors.As(err, &validation) {
		t.Fatalf("expected rejection of an unpublished reference: %v", err)
	}
	category = revise(t, store, category, "publish", category.Title, nil)
	if err := store.update(ctx, event.Kind, event.ID, event.Revision, 22, publish); err != nil {
		t.Fatal(err)
	}
	if err := store.update(ctx, category.Kind, category.ID, category.Revision, 22, change{Action: "unpublish"}); !errors.As(err, &validation) {
		t.Fatalf("expected block on withdrawing an in-use category: %v", err)
	}
}

func TestRemovalsFollowAnOlderBackup(t *testing.T) {
	media := Kind{Key: "media", Fields: []Field{{Key: "card", Type: "checkbox"}, {Key: "download", Type: "checkbox"}}}
	store := testStore(t, media)
	d := draft(t, store, "media", "Foto de teste")
	d = revise(t, store, d, "publish", d.Title, map[string]string{"card": "true", "download": "true"})
	path := filepath.Join(t.TempDir(), "backup.db")
	if _, err := store.db.Exec("VACUUM INTO ?", path); err != nil {
		t.Fatal(err)
	}
	restored := New(testDB(t, path), []Kind{media})
	apply := func() {
		t.Helper()
		ledger, err := ReadRemovals(t.Context(), store.db)
		if err != nil {
			t.Fatal(err)
		}
		tx, err := restored.db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		if err := ApplyRemovals(t.Context(), tx, ledger); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}
	revoked := revise(t, store, d, "publish", d.Title, nil)
	old, err := revision(t.Context(), store.db, d.Kind, d.ID, d.Revision)
	if err != nil || old.Fields["card"] != "false" || old.Fields["download"] != "false" {
		t.Fatalf("revocation did not scrub the prior revision: %+v (%v)", old, err)
	}
	apply()
	live, err := restored.Public(t.Context(), d.Kind, d.Slug)
	if err != nil || live.Fields["card"] != "false" || live.Fields["download"] != "false" {
		t.Fatalf("backup revived revoked rights: %+v (%v)", live, err)
	}
	if err := store.remove(t.Context(), d.Kind, d.ID, revoked.Revision, 22); err != nil {
		t.Fatal(err)
	}
	apply()
	apply()
	if _, err := restored.Public(t.Context(), d.Kind, d.Slug); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("removed media revived in older backup: %v", err)
	}
	var unsanitized int
	err = restored.db.QueryRow("SELECT count(*) FROM content_revisions WHERE document_id=? AND (title=? OR fields_json<>'{}')", d.ID, d.Title).Scan(&unsanitized)
	if err != nil || unsanitized != 0 {
		t.Fatalf("private data remains in older revisions: %d (%v)", unsanitized, err)
	}
	tx, err := restored.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	_, err = restored.createDraft(t.Context(), tx, Document{Kind: d.Kind, Title: d.Title, Slug: d.Slug}, 22, "create")
	var invalid fieldError
	if !errors.As(err, &invalid) {
		t.Fatalf("removed slug can be reclaimed: %v", err)
	}
}

func TestRemovingProjectReferencesScrubsPublishedDraftAndHistory(t *testing.T) {
	store := testStore(t, Kind{Key: "project", Fields: []Field{
		{Key: "maintainers", Type: "textarea"}, {Key: "materials", Type: "textarea"},
	}}, Kind{Key: "contributor"}, Kind{Key: "material"})
	ctx := t.Context()
	contributor := draft(t, store, "contributor", "Pessoa retirada")
	material := draft(t, store, "material", "Material retirado")
	project := draft(t, store, "project", "Projeto oficial")
	oldFields := map[string]string{
		"maintainers": "pessoa-mantida\n  " + contributor.Slug + " \n" + contributor.Slug + "-outra",
		"materials":   material.Slug + "\nmaterial-mantido",
	}
	published := revise(t, store, project, "publish", project.Title, oldFields)
	current := revise(t, store, published, "save", "Rascunho editorial", oldFields)

	if err := store.remove(ctx, contributor.Kind, contributor.ID, contributor.Revision, 22); err != nil {
		t.Fatal(err)
	}
	if err := store.remove(ctx, material.Kind, material.ID, material.Revision, 22); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{published.Revision, current.Revision} {
		snapshot, err := revision(ctx, store.db, project.Kind, project.ID, id)
		if err != nil || snapshot.Fields["maintainers"] != "pessoa-mantida\n"+contributor.Slug+"-outra" ||
			snapshot.Fields["materials"] != "material-mantido" {
			t.Fatalf("vínculos da revisão %d ficaram incorretos: %v (%v)", id, snapshot.Fields, err)
		}
	}
	err := store.update(ctx, project.Kind, project.ID, current.Revision, 22, change{
		Action: "save", Title: current.Title, Fields: oldFields,
	})
	var invalid fieldError
	if !errors.As(err, &invalid) {
		t.Fatalf("formulário antigo gravou slugs removidos: %v", err)
	}
	if err := store.update(ctx, project.Kind, project.ID, current.Revision, 22, change{
		Action: "restore", RestoreFrom: published.Revision,
	}); err != nil {
		t.Fatal(err)
	}
	if restored := latest(t, store, project); restored.Fields["materials"] != "material-mantido" {
		t.Fatalf("restauração trouxe vínculo removido: %v", restored.Fields)
	}
}

func TestApplyRemovalsScrubsReferenceWhenTargetIsAbsentFromBackup(t *testing.T) {
	store := testStore(t, Kind{Key: "project", Fields: []Field{{Key: "maintainers", Type: "textarea"}}})
	project := draft(t, store, "project", "Projeto oficial")
	project = revise(t, store, project, "publish", project.Title, map[string]string{"maintainers": "retirada\npermanece"})
	ctx := t.Context()
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if err := ApplyRemovals(ctx, tx, []Removal{{Kind: "contributor", SlugHash: slugHash("retirada"), Scope: "document", RemovedAt: time.Now()}}); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if d := latest(t, store, project); d.Fields["maintainers"] != "permanece" {
		t.Fatalf("vínculo retirado permaneceu na cópia: %v", d.Fields)
	}
}

func TestMilestoneRemovalOnlyScrubsLinksToTheConfiguredSite(t *testing.T) {
	store := testStore(t, Kind{Key: "event"}, Kind{Key: "milestone", Fields: []Field{{Key: "url", Type: "url"}}})
	event := draft(t, store, "event", "Evento retirado")
	firstParty := "https://site.example:443/eventos/" + event.Slug + "?origem=site"
	external := "https://parceiro.example/eventos/" + event.Slug
	first := draft(t, store, "milestone", "Marco interno")
	first = revise(t, store, first, "publish", first.Title, map[string]string{"url": firstParty})
	second := draft(t, store, "milestone", "Marco parceiro")
	second = revise(t, store, second, "publish", second.Title, map[string]string{"url": external})

	ctx := WithReferenceOrigin(t.Context(), "https://site.example")
	if err := store.remove(ctx, event.Kind, event.ID, event.Revision, 22); err != nil {
		t.Fatal(err)
	}
	if d := latest(t, store, first); d.Fields["url"] != "" {
		t.Fatalf("link local removido permaneceu no marco: %v", d.Fields)
	}
	if d := latest(t, store, second); d.Fields["url"] != external {
		t.Fatalf("link do parceiro foi alterado: %v", d.Fields)
	}
	err := store.update(ctx, first.Kind, first.ID, first.Revision, 22, change{
		Action: "save", Title: first.Title, Fields: map[string]string{"url": firstParty},
	})
	var invalid fieldError
	if !errors.As(err, &invalid) {
		t.Fatalf("rascunho gravou link retirado do mesmo site: %v", err)
	}
}

func TestEditorialRolesAndOrganizerMaterialScope(t *testing.T) {
	if canPublish(auth.Editor, "event") || canEdit(auth.Editor, "settings") || canEdit(auth.Editor, "unspecified") ||
		!canEdit(auth.Editor, "news") || !canPublish(auth.Organizer, "event") || canPublish(auth.Organizer, "project") ||
		!canPublish(auth.Admin, "project") {
		t.Fatal("permissions do not match editorial governance")
	}
	store := testStore(t, Kind{Key: "material", Fields: []Field{{Key: "event"}}})
	d := draft(t, store, "material", "Material geral")
	organizer := change{Action: "publish", Title: d.Title, EventMaterialOnly: true}
	if err := store.update(t.Context(), d.Kind, d.ID, d.Revision, 22, organizer); !errors.Is(err, errMaterialScope) {
		t.Fatalf("organizer published general library material: %v", err)
	}
	d = revise(t, store, d, "publish", d.Title, nil)
	organizer.Fields = map[string]string{"event": "meetup"}
	if err := store.update(t.Context(), d.Kind, d.ID, d.Revision, 22, organizer); !errors.Is(err, errMaterialScope) {
		t.Fatalf("organizer republished a general article as event material: %v", err)
	}
}
