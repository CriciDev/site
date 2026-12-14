package media

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"cricidev/site/internal/content"
)

func publishFixture(t *testing.T, f mediaFixture, kind, title string, fields map[string]string) content.Document {
	t.Helper()
	ctx := t.Context()
	tx, err := f.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	d, err := f.store.CreateDraftTxWithFields(ctx, tx, kind, title, fields, 701)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	form := url.Values{"csrf": {f.csrf}, "action": {"publish"}, "revision": {strconv.FormatInt(d.Revision, 10)}, "title": {title}}
	for field, value := range fields {
		form.Set("field_"+field, value)
	}
	f.form(t, adminDocURL(kind, d.ID), form, http.StatusSeeOther)
	d, err = f.store.PublicID(ctx, kind, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func removeFixture(t *testing.T, f mediaFixture, d content.Document, action string) {
	t.Helper()
	f.form(t, adminDocURL(d.Kind, d.ID), url.Values{
		"csrf": {f.csrf}, "action": {action}, "revision": {strconv.FormatInt(d.Revision, 10)}, "confirm": {"REMOVER"},
	}, http.StatusSeeOther)
}

func TestPermanentRemovalPreservesOnlyLiveSharedMedia(t *testing.T) {
	f := mediaTestFixture(t)
	ctx := t.Context()
	event := publishFixture(t, f, "event", "Oficina de teste", nil)
	source := testPNG(t)
	f.send(t, testUpload(t, source, event.Slug, testOrigin), http.StatusSeeOther)
	var id string
	if err := f.db.QueryRowContext(ctx, "SELECT id FROM media_assets").Scan(&id); err != nil {
		t.Fatal(err)
	}
	f.exec(t, "UPDATE media_assets SET approved_at=unixepoch(), approved_by=701 WHERE id=?", id)
	fields := map[string]string{
		"kind": "photo", "event": event.Slug, "date": "2026-12-05", "asset": id, "alt": "Imagem fictícia",
		"publication": "true", "download": "true", "card": "true",
	}
	first := publishFixture(t, f, "media", "Registro a retirar", fields)
	second := publishFixture(t, f, "media", "Publicação com autorização própria", fields)
	paths := []string{"", "/foto", "/miniatura", "/baixar"}
	for _, path := range paths {
		f.send(t, httptest.NewRequest(http.MethodGet, testOrigin+mediaURL(first.Slug)+path, nil), http.StatusOK)
	}
	bundle := testOrigin + "/galeria/evento/" + event.Slug + "/fotos.zip"
	f.send(t, httptest.NewRequest(http.MethodGet, bundle, nil), http.StatusOK)
	f.exec(t, `UPDATE content_revisions SET fields_json=json_set(fields_json, '$.cover', ?)
		WHERE document_id=?`, first.Slug, event.ID)
	removeFixture(t, f, first, "remove")

	for _, path := range paths {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			f.send(t, httptest.NewRequest(method, testOrigin+mediaURL(first.Slug)+path, nil), http.StatusNotFound)
		}
	}
	f.send(t, httptest.NewRequest(http.MethodGet, testOrigin+mediaURL(second.Slug)+"/foto", nil), http.StatusOK)
	after, err := f.store.PublicID(ctx, event.Kind, event.ID)
	if err != nil || after.Fields["cover"] != "" {
		t.Fatalf("referência da capa excluída permanece no evento: %v (%v)", after.Fields, err)
	}
	if f.send(t, httptest.NewRequest(http.MethodGet, bundle, nil), http.StatusOK).Body.Len() == 0 {
		t.Fatal("o ZIP perdeu o segundo arquivo autorizado")
	}

	removeFixture(t, f, second, "unpublish")
	if err := f.service.CleanupRevoked(ctx); err != nil {
		t.Fatal(err)
	}
	retained, err := lookupAsset(ctx, f.db, id)
	if err != nil || retained.revokedAt.Valid {
		t.Fatalf("a despublicação editorial revogou um arquivo: %v (%v)", retained.revokedAt, err)
	}
	var archived content.Document
	archived.ID, archived.Kind = second.ID, second.Kind
	if err := f.db.QueryRowContext(ctx, "SELECT current_revision_id FROM content_documents WHERE id=?", second.ID).Scan(&archived.Revision); err != nil {
		t.Fatal(err)
	}
	removeFixture(t, f, archived, "remove")
	f.send(t, httptest.NewRequest(http.MethodGet, bundle, nil), http.StatusNotFound)
	f.send(t, testUpload(t, source, event.Slug, testOrigin), http.StatusUnprocessableEntity)
	if err := f.service.CleanupRevoked(ctx); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{id, id + "-mini"} {
		if err := f.service.verifyObject(ctx, Object{Backend: "local", Key: key}); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("objeto retirado permanece no volume: %v", err)
		}
	}
	tx, err := f.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := f.store.CreateDraftTxWithFields(ctx, tx, "media", "Tentativa de reuso", fields, 701); err == nil {
		t.Fatal("um novo rascunho aceitou um arquivo removido")
	}
}

type failingErase struct{ objectStorage }

func (f failingErase) remove(context.Context, string) error {
	return errors.New("armazenamento indisponível no teste")
}

func TestCleanupRetriesObjectsAndRemovesOnlyStaleTemporaries(t *testing.T) {
	f := mediaTestFixture(t)
	ctx := t.Context()
	f.send(t, testUpload(t, testPNG(t), "", testOrigin), http.StatusSeeOther)
	var id string
	if err := f.db.QueryRowContext(ctx, "SELECT id FROM media_assets").Scan(&id); err != nil {
		t.Fatal(err)
	}
	f.exec(t, "DELETE FROM admin_requests")
	var revoked, request, deleted sql.NullInt64
	if err := f.db.QueryRowContext(ctx, "SELECT revoked_at,request_id,deleted_at FROM media_assets WHERE id=?", id).Scan(&revoked, &request, &deleted); err != nil || !revoked.Valid || request.Valid || deleted.Valid {
		t.Fatalf("quarentena não foi desvinculada ao apagar o pedido: %v %v %v (%v)", revoked, request, deleted, err)
	}

	old := time.Now().Add(-25 * time.Hour)
	stale := filepath.Join(f.service.localDir, ".event-zip-12345")
	fresh := filepath.Join(f.service.localDir, ".restore-12345")
	other := filepath.Join(f.service.localDir, "leia-me")
	for _, path := range []string{stale, fresh, other} {
		if err := os.WriteFile(path, []byte("fixture"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range []string{stale, other} {
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatal(err)
		}
	}
	original := f.service.stores["local"]
	f.service.stores["local"] = failingErase{original}
	if err := f.service.CleanupRevoked(ctx); err == nil {
		t.Fatal("a falha física deixou de ser sinalizada para nova tentativa")
	}
	if _, err := os.Stat(stale); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("arquivo temporário interrompido não removido: %v", err)
	}
	for _, path := range []string{fresh, other} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("a limpeza removeu antecipadamente %s: %v", filepath.Base(path), err)
		}
	}
	admin := httptest.NewRequest(http.MethodGet, testOrigin+"/admin/midia/quarentena/"+id, nil)
	admin.AddCookie(f.cookie)
	f.send(t, admin, http.StatusNotFound)
	f.service.stores["local"] = original
	if err := f.service.CleanupRevoked(ctx); err != nil {
		t.Fatal(err)
	}
	if err := f.db.QueryRowContext(ctx, "SELECT deleted_at FROM media_assets WHERE id=?", id).Scan(&deleted); err != nil || !deleted.Valid {
		t.Fatalf("descarte físico ausente após tentativa: %v (%v)", deleted, err)
	}
	if _, err := os.Stat(filepath.Join(f.service.localDir, id+"-mini")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("miniatura não descartada: %v", err)
	}
}

func TestRevocationClearsDraftAndDuplicateButKeepsUnrelatedPublicPhoto(t *testing.T) {
	f := mediaTestFixture(t)
	ctx := t.Context()
	f.send(t, testUpload(t, testPNG(t), "", testOrigin), http.StatusSeeOther)
	var originalID, revokedID string
	if err := f.db.QueryRowContext(ctx, "SELECT id FROM media_assets").Scan(&originalID); err != nil {
		t.Fatal(err)
	}
	var newPhoto bytes.Buffer
	if err := png.Encode(&newPhoto, image.NewRGBA(image.Rect(0, 0, 52, 41))); err != nil {
		t.Fatal(err)
	}
	f.send(t, testUpload(t, newPhoto.Bytes(), "", testOrigin), http.StatusSeeOther)
	if err := f.db.QueryRowContext(ctx, "SELECT id FROM media_assets WHERE id<>?", originalID).Scan(&revokedID); err != nil {
		t.Fatal(err)
	}
	f.exec(t, "UPDATE media_assets SET approved_at=unixepoch(), approved_by=701")
	f.send(t, testUpload(t, newPhoto.Bytes(), "", testOrigin), http.StatusSeeOther)
	fields := map[string]string{"kind": "photo", "date": "2026-12-05", "asset": originalID, "alt": "Foto original", "publication": "true"}
	d := publishFixture(t, f, "media", "Registro autorizado", fields)
	form := url.Values{
		"csrf": {f.csrf}, "action": {"save"}, "revision": {strconv.FormatInt(d.Revision, 10)}, "title": {"Título privado descartado"},
	}
	for key, value := range fields {
		form.Set("field_"+key, value)
	}
	form.Set("field_asset", revokedID)
	f.form(t, adminDocURL(d.Kind, d.ID), form, http.StatusSeeOther)
	f.form(t, "/admin/midia/quarentena/"+revokedID+"/revogar", url.Values{"csrf": {f.csrf}, "confirm": {"revogar"}}, http.StatusSeeOther)
	f.send(t, httptest.NewRequest(http.MethodGet, testOrigin+mediaURL(d.Slug)+"/foto", nil), http.StatusOK)
	f.form(t, adminDocURL(d.Kind, d.ID), form, http.StatusConflict)
	var remaining, exposed int
	err := f.db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM media_assets WHERE revoked_at IS NULL),
		(SELECT count(*) FROM content_revisions WHERE title='Título privado descartado' OR json_extract(fields_json, '$.asset')=?)`, revokedID).
		Scan(&remaining, &exposed)
	if err != nil || remaining != 1 || exposed != 0 {
		t.Fatalf("mídia duplicada ou revisão permanece após revogação: %d ativos, %d revisões (%v)", remaining, exposed, err)
	}
}

func TestGalleryPaginatesAndKeepsFilteredNeighbours(t *testing.T) {
	f := mediaTestFixture(t)
	for i := 0; i < pageSize+2; i++ {
		publishFixture(t, f, "media", fmt.Sprintf("Vídeo %02d", i), map[string]string{
			"kind": "video", "date": "2026-12-05", "publication": "true", "url": "https://youtu.be/video-de-teste",
		})
	}
	publishFixture(t, f, "media", "Vídeo de outro ano", map[string]string{
		"kind": "video", "date": "2025-12-05", "publication": "true", "url": "https://youtu.be/video-de-teste",
	})
	filter := "?ano=2026&tipo=video"
	first := f.send(t, httptest.NewRequest(http.MethodGet, testOrigin+"/galeria"+filter, nil), http.StatusOK).Body.String()
	second := f.send(t, httptest.NewRequest(http.MethodGet, testOrigin+"/galeria"+filter+"&pagina=2", nil), http.StatusOK).Body.String()
	if !strings.Contains(first, "Vídeo 11") || strings.Contains(first, "Vídeo 12") ||
		!strings.Contains(second, "Vídeo 12") || strings.Contains(second, "Vídeo de outro ano") {
		t.Fatal("a galeria não limitou as páginas ou mudou a ordenação dos registros")
	}
	detail := f.send(t, httptest.NewRequest(http.MethodGet, testOrigin+mediaURL("video-12")+filter+"&contexto=galeria", nil), http.StatusOK).Body.String()
	for _, link := range []string{mediaURL("video-11"), mediaURL("video-13")} {
		if !strings.Contains(detail, link) {
			t.Fatalf("registro vizinho ausente: %s", link)
		}
	}
	f.send(t, httptest.NewRequest(http.MethodGet, testOrigin+"/galeria"+filter+"&pagina=3", nil), http.StatusNotFound)
}
