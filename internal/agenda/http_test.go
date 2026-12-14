package agenda

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"cricidev/site/db"
	"cricidev/site/internal/auth"
	"cricidev/site/internal/content"
	"cricidev/site/internal/web"

	_ "modernc.org/sqlite"
)

func openTestAgenda(t *testing.T) *sql.DB {
	t.Helper()
	conn, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = conn.Close() })
	legacy, err := os.ReadFile("../../db/schema.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(t.Context(), string(legacy)); err != nil {
		t.Fatal(err)
	}
	if err := db.Apply(t.Context(), conn); err != nil {
		t.Fatal(err)
	}
	return conn
}

func TestPublicAgendaHTTP(t *testing.T) {
	conn := openTestAgenda(t)
	if _, err := conn.ExecContext(t.Context(), "UPDATE content_revisions SET fields_json=? WHERE id=(SELECT public_revision_id FROM content_documents WHERE kind='category' AND slug='meetup')",
		"{\"inactive\":\"true\"}"); err != nil {
		t.Fatal(err)
	}
	fixtureEvent(t, conn, "encontro-publicado", "Encontro publicado", "2025-12-05", completed, true)
	fixtureEvent(t, conn, "encontro-cancelado", "Encontro cancelado", "2025-12-05", canceled, true)
	fixtureEvent(t, conn, "proximo-encontro", "Próximo encontro", time.Now().In(localZone).AddDate(0, 1, 0).Format(time.DateOnly), scheduled, true)
	fixtureEvent(t, conn, "rascunho-privado", "Rascunho privado", "2025-12-05", scheduled, false)
	mux := http.NewServeMux()
	Register(mux, content.New(conn, Kinds()), &web.Site{BaseURL: "https://comunidade.example"}, nil)
	for _, test := range []struct {
		name, path string
		status     int
		htmx       bool
		present    []string
		absent     []string
	}{
		{"agenda", "/eventos", 200, false, []string{"Próximo encontro", "Encontro publicado", "Encontro cancelado", "/eventos/palestrar"}, []string{"Rascunho privado"}},
		{"filtro", "/eventos?periodo=realizados&categoria=meetup", 200, true, []string{"agendaResultados", "Encontro publicado", "Meetup (histórico)"}, []string{"Próximo encontro", "Encontro cancelado", "<html"}},
		{"calendário", "/eventos?visualizacao=calendario&mes=2025-12", 200, false, []string{"dezembro de 2025", "encontro-publicado", "mes=2026-01"}, []string{"Rascunho privado"}},
		{"mês inválido", "/eventos?visualizacao=calendario&mes=2025-13", 400, false, []string{"mês válido"}, nil},
		{"detalhe público", "/eventos/encontro-publicado", 200, false, []string{"Criciúma Devs", "Realizado", "calendario.ics", "/retrospectiva/2025", "application/ld+json"}, []string{"data-track=\"registration\""}},
		{"inscrição externa", "/eventos/proximo-encontro", 200, false, []string{"https://comunidade.example/teste", "data-track=\"registration\"", "Sala de teste"}, nil},
		{"rascunho", "/eventos/rascunho-privado", 404, false, []string{"Evento não encontrado"}, nil},
		{"calendário de rascunho", "/eventos/rascunho-privado/calendario.ics", 404, false, nil, []string{"BEGIN:VCALENDAR"}},
		{"cancelamento iCalendar", "/eventos/encontro-cancelado/calendario.ics", 200, false, []string{"BEGIN:VCALENDAR", "STATUS:CANCELLED"}, nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, test.path, nil)
			if test.htmx {
				req.Header.Set("HX-Request", "true")
			}
			res := httptest.NewRecorder()
			mux.ServeHTTP(res, req)
			if res.Code != test.status {
				t.Fatalf("status = %d, esperado %d", res.Code, test.status)
			}
			for _, wanted := range test.present {
				if !strings.Contains(res.Body.String(), wanted) {
					t.Errorf("faltou %q no corpo", wanted)
				}
			}
			for _, unwanted := range test.absent {
				if strings.Contains(res.Body.String(), unwanted) {
					t.Errorf("encontrou %q no corpo", unwanted)
				}
			}
			if test.name == "cancelamento iCalendar" && res.Header().Get("Content-Type") != "text/calendar; charset=utf-8" {
				t.Errorf("tipo MIME do .ics = %q", res.Header().Get("Content-Type"))
			}
		})
	}
}

func TestOrganizerPublishesCancelsAndDuplicatesEvent(t *testing.T) {
	conn := openTestAgenda(t)
	site := &web.Site{BaseURL: "http://127.0.0.1:8080"}
	gate, err := auth.New(t.Context(), conn, site, auth.Config{
		ClientID: "fixture", ClientSecret: "fixture", BootstrapIDs: []int64{1},
	})
	if err != nil {
		t.Fatal(err)
	}
	token := base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{13}, 32))
	csrf := base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{17}, 32))
	digest := sha256.Sum256([]byte(token))
	expires := time.Now().Add(time.Hour).Unix()
	if _, err := conn.ExecContext(t.Context(), "INSERT INTO admins(github_id,role,active) VALUES(2,?,1)", auth.Organizer); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(t.Context(), "INSERT INTO sessions_admin(token_hash,github_id,csrf,expires_at,idle_until) VALUES(?,2,?,?,?)", digest[:], csrf, expires, expires); err != nil {
		t.Fatal(err)
	}
	store := content.New(conn, Kinds())
	mux := http.NewServeMux()
	content.Register(mux, store, gate, site)
	Register(mux, store, site, nil)
	post := func(path string, fields url.Values, expected int) *httptest.ResponseRecorder {
		t.Helper()
		fields.Set("csrf", csrf)
		request := httptest.NewRequest(http.MethodPost, site.BaseURL+path, strings.NewReader(fields.Encode()))
		request.Header.Set("Origin", site.BaseURL)
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		request.AddCookie(&http.Cookie{Name: "cricidev_admin_session", Value: token})
		result := httptest.NewRecorder()
		mux.ServeHTTP(result, request)
		if result.Code != expected {
			t.Fatalf("POST %s retornou %d, esperado %d; contém erro editorial: %t",
				path, result.Code, expected, strings.Contains(result.Body.String(), "noticeError"))
		}
		return result
	}
	editInfo := func(kind, slug string) (string, string) {
		t.Helper()
		var id, version int64
		if err := conn.QueryRowContext(t.Context(), "SELECT id,current_revision_id FROM content_documents WHERE kind=? AND slug=?", kind, slug).Scan(&id, &version); err != nil {
			t.Fatal(err)
		}
		return "/admin/conteudo/" + kind + "/" + strconv.FormatInt(id, 10), strconv.FormatInt(version, 10)
	}
	categoryEdit, categoryRevision := editInfo("category", "meetup")
	post("/admin/conteudo/event", url.Values{"title": {"Encontro de teste"}, "slug": {"encontro-de-teste"}}, http.StatusSeeOther)
	eventEdit, draftRevision := editInfo("event", "encontro-de-teste")
	date := time.Now().In(localZone).AddDate(0, 1, 0).Format(time.DateOnly)
	form := url.Values{
		"action": {"publish"}, "revision": {draftRevision}, "title": {"Encontro de teste"},
		"field_status": {scheduled}, "field_category": {"meetup"}, "field_summary": {"Encontro criado pelo CMS."},
		"field_start": {date + "T18:00"}, "field_end": {date + "T20:00"},
		"field_origin": {"official"}, "field_organizer": {"Criciúma Devs"}, "field_format": {"onsite"},
		"field_place": {"Sala de teste"}, "field_admission": {"free"}, "field_program": {"18:15 | Oficina"},
		"field_speakers": {"Palestrante de teste"},
	}
	post(eventEdit, form, http.StatusUnprocessableEntity)
	form.Set("field_speaker_rights", "true")
	post(eventEdit, form, http.StatusSeeOther)
	doc, err := store.Public(t.Context(), "event", "encontro-de-teste")
	if err != nil {
		t.Fatal(err)
	}
	post(categoryEdit, url.Values{
		"action": {"publish"}, "revision": {categoryRevision}, "title": {"Meetup"}, "field_inactive": {"true"},
	}, http.StatusSeeOther)
	form.Set("revision", strconv.FormatInt(doc.Revision, 10))
	form.Set("field_status", canceled)
	post(eventEdit, form, http.StatusSeeOther)
	cal := httptest.NewRecorder()
	mux.ServeHTTP(cal, httptest.NewRequest(http.MethodGet, "/eventos/encontro-de-teste/calendario.ics", nil))
	if cal.Code != http.StatusOK || !strings.Contains(cal.Body.String(), "STATUS:CANCELLED") {
		t.Fatalf("cancelamento público não chegou ao calendário, status %d", cal.Code)
	}
	_, draftRevision = editInfo("event", "encontro-de-teste")
	copyPath := post(eventEdit, url.Values{"action": {"duplicate-public"}, "revision": {draftRevision}}, http.StatusSeeOther).Header().Get("Location")
	var published int
	var fields string
	if err := conn.QueryRowContext(t.Context(), "SELECT d.public_revision_id IS NOT NULL,v.fields_json FROM content_documents d JOIN content_revisions v ON d.current_revision_id=v.id WHERE d.kind='event' AND d.slug<>'encontro-de-teste'").
		Scan(&published, &fields); err != nil {
		t.Fatal(err)
	}
	var duplicate map[string]string
	if err := json.Unmarshal([]byte(fields), &duplicate); err != nil {
		t.Fatal(err)
	}
	if copyPath == eventEdit || published != 0 || duplicate["start"] != "" || duplicate["program"] != "" ||
		duplicate["category"] != "meetup" || duplicate["status"] != scheduled {
		t.Fatalf("a duplicação não produziu uma edição independente em rascunho: %q, %v", copyPath, duplicate)
	}
}

func fixtureEvent(t *testing.T, conn *sql.DB, slug, title, date, status string, visible bool) {
	t.Helper()
	ctx := t.Context()
	fields, err := json.Marshal(map[string]string{
		"summary": "Dados sintéticos de teste.", "category": "meetup", "start": date + "T18:00",
		"end": date + "T20:00", "format": "onsite", "place": "Sala de teste", "origin": "official",
		"organizer": "Criciúma Devs", "admission": "free", "status": status, "registration": "https://comunidade.example/teste",
	})
	if err != nil {
		t.Fatal(err)
	}
	var id, revisionID int64
	if err := conn.QueryRowContext(ctx, "INSERT INTO content_documents(kind, slug) VALUES('event', ?) RETURNING id", slug).Scan(&id); err != nil {
		t.Fatal(err)
	}
	state := content.Draft
	if visible {
		state = content.Published
	}
	if err := conn.QueryRowContext(ctx, "INSERT INTO content_revisions(document_id,title,fields_json,state) VALUES(?,?,?,?) RETURNING id",
		id, title, string(fields), state).Scan(&revisionID); err != nil {
		t.Fatal(err)
	}
	var published any
	if visible {
		published = revisionID
	}
	if _, err := conn.ExecContext(ctx, "UPDATE content_documents SET current_revision_id=?,public_revision_id=? WHERE id=?", revisionID, published, id); err != nil {
		t.Fatal(err)
	}
}
