package app

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	migrations "cricidev/site/db"
	"cricidev/site/internal/media"
	"cricidev/site/internal/server"
)

func TestPublicPlatformAndPrivateIntake(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db, stats, err := openState(ctx, filepath.Join(dir, "site.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	platform, err := newPlatform(ctx, db, config{publicURL: "http://localhost:8080", media: media.Config{LocalDir: filepath.Join(dir, "media")}})
	if err != nil {
		t.Fatal(err)
	}
	handler := server.New(stats, platform).Handler()
	for path, expected := range map[string]string{
		"/": "Código,", "/eventos": "Eventos", "/galeria": "Galeria", "/retrospectiva/2026": "Retrospectiva",
		"/projetos": "Criciúma Devs", "/ecossistema": "Ecossistema", "/conhecimento": "Conhecimento",
		"/colaboradores": "Colaboradores", "/vagas": "Em construção", "/sobre": "Sobre o Criciúma Devs",
		"/apoie": "Apoie", "/contato": "Contato", "/conduta": "Fazer uma denúncia privada",
		"/privacidade": "Enviar uma solicitação de privacidade", "/eventos/palestrar": "Sua palestra pode ser o nosso próximo evento",
		"/eventos/sugerir": "Sugerir", "/galeria/enviar": "Galeria", "/projetos/sugerir": "Projeto",
		"/conduta/denunciar": "relato sobre conduta", "/privacidade/solicitar": "privacidade", "/health": `"status":"ok"`,
		"/robots.txt": "Disallow: /admin", "/sitemap.xml": "<loc>http://localhost:8080/eventos</loc>",
	} {
		response := request(t, handler, http.MethodGet, path, nil)
		if response.Code != http.StatusOK || !strings.Contains(strings.ToLower(response.Body.String()), strings.ToLower(expected)) {
			t.Errorf("GET %s: status %d ou título inesperado, esperado %q", path, response.Code, expected)
		}
	}
	home := request(t, handler, http.MethodGet, "/", nil)
	if strings.Contains(home.Body.String(), "contrib.rocks") || !strings.Contains(home.Body.String(), "chat.whatsapp.com") {
		t.Fatal("esperava convite oficial e tela sem widget de terceiros")
	}
	jobs := request(t, handler, http.MethodGet, "/vagas", nil)
	for _, repo := range []string{"https://github.com/CriciDev/vagas-backend", "https://github.com/CriciDev/vagas-frontend"} {
		if !strings.Contains(jobs.Body.String(), repo) {
			t.Errorf("faltou link de contribuição %s", repo)
		}
	}
	missing := request(t, handler, http.MethodGet, "/eventos/rascunho", nil)
	if missing.Code != http.StatusNotFound {
		t.Errorf("rota de evento inexistente: HTTP %d", missing.Code)
	}
	protected := request(t, handler, http.MethodGet, "/admin/solicitacoes/1", nil)
	if protected.Code != http.StatusSeeOther || !strings.HasPrefix(protected.Header().Get("Location"), "/admin/login") ||
		!strings.Contains(protected.Header().Get("Cache-Control"), "no-store") {
		t.Errorf("solicitação privada sem sessão: HTTP %d %v", protected.Code, protected.Header())
	}
	if head := request(t, handler, http.MethodHead, "/eventos/palestrar", nil); head.Code != http.StatusOK {
		t.Errorf("HEAD da proposta pública: HTTP %d", head.Code)
	}
	if method := request(t, handler, http.MethodPost, "/vagas", nil); method.Code != http.StatusMethodNotAllowed || method.Header().Get("Allow") != "GET, HEAD" {
		t.Errorf("método inválido na página de vagas: HTTP %d %v", method.Code, method.Header())
	}
	bad := request(t, handler, http.MethodPost, "/eventos/palestrar", url.Values{"title": {"Insuficiente"}})
	if bad.Code != http.StatusUnprocessableEntity {
		t.Errorf("proposta incompleta: HTTP %d", bad.Code)
	}
	proposal := request(t, handler, http.MethodPost, "/eventos/palestrar", url.Values{
		"name": {"Pessoa de teste"}, "contact": {"palestra@example.test"}, "title": {"Ideia sintética de teste"},
		"description": {"Descrição privada para demonstrar o fluxo de recebimento."},
	})
	if proposal.Code != http.StatusSeeOther || proposal.Header().Get("Location") != "/eventos/palestrar?enviado=1" {
		t.Fatalf("envio de palestra: HTTP %d %s", proposal.Code, proposal.Header().Get("Location"))
	}
	var stored int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM admin_requests`).Scan(&stored); err != nil || stored != 1 {
		t.Fatalf("solicitação esperada no SQLite: %d, %v", stored, err)
	}
	for _, path := range []string{"/", "/eventos", "/sitemap.xml", "/eventos/palestrar?enviado=1"} {
		public := request(t, handler, http.MethodGet, path, nil)
		if strings.Contains(public.Body.String(), "palestra@example.test") || strings.Contains(public.Body.String(), "Ideia sintética de teste") {
			t.Errorf("GET %s expôs dados de uma proposta privada", path)
		}
	}
	theme := request(t, handler, http.MethodPost, "/tema", url.Values{"theme": {"light"}, "return_to": {"/eventos?mes=2026-12"}})
	if theme.Code != http.StatusSeeOther || theme.Header().Get("Location") != "/eventos?mes=2026-12" || len(theme.Result().Cookies()) != 1 {
		t.Fatalf("preferência do tema: HTTP %d %v", theme.Code, theme.Header())
	}
	light := httptest.NewRequest(http.MethodGet, "http://localhost:8080/sobre", nil)
	light.AddCookie(theme.Result().Cookies()[0])
	result := httptest.NewRecorder()
	handler.ServeHTTP(result, light)
	if !strings.Contains(result.Body.String(), `data-theme="light"`) {
		t.Fatal("tema claro não persistiu em outra página")
	}
	redirect := request(t, handler, http.MethodPost, "/tema", url.Values{"theme": {"dark"}, "return_to": {"/%2fexample.test"}})
	if redirect.Header().Get("Location") != "/" {
		t.Errorf("destino de tema inválido foi aceito: %s", redirect.Header().Get("Location"))
	}
}

func TestStateUpgradeKeepsLegacyEvents(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "legacy.db")
	legacy, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	// The analytics schema matches the legacy main branch at 6dcb3f5.
	if err := migrations.ApplyLegacy(ctx, legacy); err != nil {
		t.Fatal(err)
	}
	if _, err := legacy.ExecContext(ctx, `INSERT INTO sessions(id,path,started_at,last_seen_at) VALUES
		('legacy','/','2026-12-01T12:00:00Z','2026-12-01T12:00:01Z');
		INSERT INTO events(id,type,session_id,path,target,created_at) VALUES
		('legacy-view','pageview','legacy','/',NULL,'2026-12-01T12:00:01Z'),
		('legacy-click','click','legacy','/','whatsapp','2026-12-01T12:00:02Z');`); err != nil {
		t.Fatal(err)
	}
	if err := legacy.Close(); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		db, _, err := openState(ctx, path)
		if err != nil {
			t.Fatal(err)
		}
		var events, categories, references int
		err = db.QueryRowContext(ctx, `SELECT
			(SELECT count(*) FROM events JOIN sessions ON sessions.id = events.session_id WHERE sessions.id = 'legacy'),
			(SELECT count(*) FROM content_documents WHERE kind = 'category' AND public_revision_id IS NOT NULL),
			(SELECT count(*) FROM pragma_foreign_key_check)`).Scan(&events, &categories, &references)
		_ = db.Close()
		if err != nil || events != 2 || categories != 6 || references != 0 {
			t.Fatalf("upgrade repetível: %d eventos legados, %d categorias, %d referências quebradas, %v", events, categories, references, err)
		}
	}
}

func TestFailedMigrationCanRetryWithoutDroppingLegacyData(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "legacy.db")
	conn, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if err := migrations.ApplyLegacy(ctx, conn); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, `INSERT INTO sessions(id,path,started_at,last_seen_at) VALUES ('legacy','/','2026-12-05T03:00:00Z','2026-12-05T03:00:00Z');
		CREATE INDEX idx_events_created_julian ON events (created_at);`); err != nil {
		t.Fatal(err)
	}
	if err := migrations.Apply(ctx, conn); err == nil || !strings.Contains(err.Error(), "008_analytics_sequence") {
		t.Fatalf("esperava rollback da migração 008, recebi %v", err)
	}
	var applied, sequence int
	if err := conn.QueryRowContext(ctx, `SELECT
		(SELECT count(*) FROM schema_migrations WHERE version=8),
		(SELECT count(*) FROM pragma_table_info('sessions') WHERE name='sequence')`).Scan(&applied, &sequence); err != nil || applied != 0 || sequence != 0 {
		t.Fatalf("migração parcial: aplicado=%d coluna=%d erro=%v", applied, sequence, err)
	}
	if _, err := conn.ExecContext(ctx, `DROP INDEX idx_events_created_julian`); err != nil {
		t.Fatal(err)
	}
	if err := migrations.Apply(ctx, conn); err != nil {
		t.Fatal(err)
	}
	if err := conn.QueryRowContext(ctx, `SELECT sequence FROM sessions WHERE id = 'legacy'`).Scan(&sequence); err != nil || sequence != 0 {
		t.Fatalf("sessão legada após reexecução: sequência %d, erro %v", sequence, err)
	}
}

func request(t *testing.T, handler http.Handler, method, path string, values url.Values) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, "http://localhost:8080"+path, strings.NewReader(values.Encode()))
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Origin", "http://localhost:8080")
	}
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	return res
}
