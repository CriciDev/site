package recap

import (
	"context"
	"database/sql"
	"encoding/json"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cricidev/site/internal/content"
	"cricidev/site/internal/web"
	_ "modernc.org/sqlite"
)

func TestRetrospectiveUsesDatedPublicRecordsAndFilters(t *testing.T) {
	db, mux := testRecap(t, &mediaFixture{})
	insertRecord(t, db, "event", "evento-realizado", "Encontro realizado", "", true, map[string]string{
		"start": "2024-12-31T22:00", "end": "2024-12-31T23:30", "status": "completed",
	})
	insertRecord(t, db, "event", "evento-cancelado", "Evento cancelado", "", true, map[string]string{
		"start": "2024-11-10T19:00", "end": "2024-11-10T20:00", "status": "canceled",
	})
	insertRecord(t, db, "media", "foto", "Foto do encontro", "", true, map[string]string{
		"date": "2024-11-10", "kind": "photo", "publication": "true", "alt": "Pessoas reunidas",
	})
	insertRecord(t, db, "media", "foto-privada", "Contato privado", "", false, map[string]string{
		"date": "2024-11-10", "kind": "photo", "publication": "true",
	})
	insertRecord(t, db, "media", "foto-revogada", "Foto tirada do ar", "", true, map[string]string{
		"date": "2024-11-10", "kind": "photo", "publication": "false",
	})
	insertRecord(t, db, "project", "projeto-datado", "Projeto com data de publicação", "2025-01-01T00:00:00Z", true, nil)
	insertRecord(t, db, "project", "projeto-sem-data", "Projeto antigo sem data", "", true, nil)

	res := get(t, mux, "/retrospectiva/2024", http.StatusOK)
	body := res.Body.String()
	for _, expected := range []string{"Encontro realizado", "Foto do encontro", "Projeto com data de publicação", "Pessoas reunidas", "1</strong>"} {
		if !strings.Contains(body, expected) {
			t.Errorf("retrospectiva de 2024 deveria mostrar %q", expected)
		}
	}
	for _, excluded := range []string{"Evento cancelado", "Contato privado", "Foto tirada do ar", "Projeto antigo sem data"} {
		if strings.Contains(body, excluded) {
			t.Errorf("retrospectiva deveria omitir %q", excluded)
		}
	}

	res = get(t, mux, "/retrospectiva/2024?tipo=foto", http.StatusOK)
	if strings.Contains(res.Body.String(), "Encontro realizado") || !strings.Contains(res.Body.String(), "Foto do encontro") {
		t.Fatal("o filtro de fotos deve funcionar por GET sem JavaScript")
	}
	if res.Header().Get("X-Robots-Tag") == "" {
		t.Fatal("variantes com filtro não devem ser indexadas")
	}
	res = get(t, mux, "/retrospectiva", http.StatusFound)
	if res.Header().Get("Location") != "/retrospectiva/2024" {
		t.Fatalf("o índice deveria apontar para o ano público mais recente, foi para %q", res.Header().Get("Location"))
	}
	res = get(t, mux, "/retrospectiva/2023", http.StatusOK)
	if !strings.Contains(res.Body.String(), "Ainda não há registros publicados") || strings.Contains(res.Body.String(), "Baixar card") {
		t.Fatal("ano sem registros precisa de um estado vazio sem download de card")
	}
	get(t, mux, "/retrospectiva/202x", http.StatusNotFound)
	get(t, mux, "/compartilhar/retrospectiva/2023.png", http.StatusNotFound)
}

func TestCardRechecksRightsAndPublication(t *testing.T) {
	fixture := &mediaFixture{allowed: true}
	db, mux := testRecap(t, fixture)
	insertRecord(t, db, "event", "evento", "Encontro de programação", "", true, map[string]string{
		"start": "2024-11-10T19:00", "end": "2024-11-10T20:30", "status": "completed", "cover": "foto",
	})
	insertRecord(t, db, "media", "foto", "Foto da comunidade", "", true, map[string]string{
		"date": "2024-11-10", "kind": "photo", "publication": "true", "card": "true", "event": "evento",
	})

	const cardPath = "/compartilhar/eventos/evento.png"
	cardResponse := get(t, mux, cardPath, http.StatusOK)
	photoPixel := decodeCard(t, cardResponse)
	if photoPixel != (color.NRGBA{R: 220, G: 58, B: 155, A: 255}) {
		t.Fatalf("card aprovado não inclui a foto, pixel %v", photoPixel)
	}
	if decodeCard(t, get(t, mux, "/compartilhar/retrospectiva/2024.png", http.StatusOK)) != photoPixel {
		t.Fatal("card da retrospectiva deveria usar o registro autorizado do ano")
	}
	fixture.revokeWhileRendering = true
	if decodeCard(t, get(t, mux, cardPath, http.StatusOK)) == photoPixel {
		t.Fatal("card reteve a foto após revogação ocorrida durante a renderização")
	}
	if !strings.Contains(get(t, mux, "/retrospectiva/2024", http.StatusOK).Body.String(), "Foto da comunidade") {
		t.Fatal("revogar uso no card não deve despublicar a foto autorizada")
	}

	_, err := db.Exec("UPDATE content_documents SET public_revision_id=NULL WHERE slug='foto'")
	if err != nil {
		t.Fatal(err)
	}
	get(t, mux, "/compartilhar/galeria/foto.png", http.StatusNotFound)
	get(t, mux, "/compartilhar/eventos/evento.svg", http.StatusNotFound)
}

func testRecap(t *testing.T, media Media) (*sql.DB, *http.ServeMux) {
	t.Helper()
	sqlite, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "recap.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlite.Close() })
	sqlite.SetMaxOpenConns(1)
	schema, err := os.ReadFile("../../db/migrations/002_content.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sqlite.Exec("PRAGMA foreign_keys = ON; " + string(schema)); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	Register(mux, content.New(sqlite, Kinds()), &web.Site{BaseURL: "https://criciumadevs.example"}, media)
	return sqlite, mux
}

func insertRecord(t *testing.T, db *sql.DB, kind, slug, title, publishedAt string, public bool, fields map[string]string) {
	t.Helper()
	id := fixtureID(t, db, "INSERT INTO content_documents(kind,slug,first_published_at) VALUES(?,?,NULLIF(?,''))", kind, slug, publishedAt)
	if fields == nil {
		fields = map[string]string{}
	}
	fieldsJSON, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	state := "draft"
	if public {
		state = "published"
	}
	revision := fixtureID(t, db, "INSERT INTO content_revisions(document_id,title,fields_json,state) VALUES(?,?,?,?)", id, title, string(fieldsJSON), state)
	var publicRevision any
	if public {
		publicRevision = revision
	}
	_, err = db.Exec("UPDATE content_documents SET current_revision_id=?, public_revision_id=? WHERE id=?", revision, publicRevision, id)
	if err != nil {
		t.Fatal(err)
	}
}

func fixtureID(t *testing.T, db *sql.DB, query string, args ...any) int64 {
	t.Helper()
	result, err := db.Exec(query, args...)
	if err != nil {
		t.Fatal(err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

type mediaFixture struct {
	allowed, revokeWhileRendering bool
}

func (f *mediaFixture) Visible(_ context.Context, doc content.Document) (bool, error) {
	return doc.Fields["publication"] == "true", nil
}

func (f *mediaFixture) CardAllowed(_ context.Context, _ content.Document) (bool, error) {
	return f.allowed, nil
}

func (f *mediaFixture) CardPhoto(_ context.Context, _ content.Document) (image.Image, error) {
	if !f.allowed {
		return nil, sql.ErrNoRows
	}
	img := image.NewRGBA(image.Rect(0, 0, 20, 40))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.NRGBA{R: 220, G: 58, B: 155, A: 255}), image.Point{}, draw.Src)
	if f.revokeWhileRendering {
		f.allowed = false
	}
	return img, nil
}

func get(t *testing.T, mux http.Handler, path string, status int) *httptest.ResponseRecorder {
	t.Helper()
	res := httptest.NewRecorder()
	mux.ServeHTTP(res, httptest.NewRequest(http.MethodGet, path, nil))
	if res.Code != status {
		t.Fatalf("GET %s retornou %d, esperado %d", path, res.Code, status)
	}
	return res
}

func decodeCard(t *testing.T, res *httptest.ResponseRecorder) color.NRGBA {
	t.Helper()
	if res.Header().Get("Cache-Control") != "no-store" || res.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("resposta de card não pode ser guardada: %v", res.Header())
	}
	img, err := png.Decode(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Size() != (image.Point{X: cardWidth, Y: cardHeight}) {
		t.Fatalf("dimensões de card incorretas: %v", img.Bounds())
	}
	return color.NRGBAModel.Convert(img.At(910, 300)).(color.NRGBA)
}
