package catalog

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"cricidev/site/internal/content"
	"cricidev/site/internal/media"
	"cricidev/site/internal/web"
)

func TestCatalogRoutesShowOnlyOfficialPublishedProjects(t *testing.T) {
	conn, store := openCatalog(t)
	tx, err := conn.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	draft, err := store.CreateDraftTx(t.Context(), tx, "project", "Rascunho em moderação", 73)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	site := &web.Site{BaseURL: "https://example.test"}
	mux := http.NewServeMux()
	Register(mux, store, NewCache(conn), site, nil)
	for _, tc := range []struct {
		path       string
		status     int
		want, omit string
	}{
		{"/projetos", 200, "Site da comunidade", draft.Title},
		{"/projetos/site", 200, "Como contribuir", "Rascunho em moderação"},
		{"/projetos/" + draft.Slug, 404, "Esta página não está disponível.", draft.Title},
		{"/conhecimento?tipo=pdf", 200, "Nenhum material encontrado", "Contribuidores no GitHub"},
		{"/ecossistema", 200, "A listagem é gratuita", "Rascunho em moderação"},
		{"/colaboradores", 200, "Ainda não há reconhecimentos publicados.", "Contribuidores no GitHub"},
	} {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", tc.path, nil))
		if w.Code != tc.status || !strings.Contains(w.Body.String(), tc.want) || strings.Contains(w.Body.String(), tc.omit) {
			t.Errorf("%s: status=%d, consta %q=%v, expõe %q=%v", tc.path, w.Code, tc.want, strings.Contains(w.Body.String(), tc.want), tc.omit, strings.Contains(w.Body.String(), tc.omit))
		}
	}
}

func TestCatalogRendersCuratedRecordsAndHidesUnlicensedMaterials(t *testing.T) {
	conn, store := openCatalog(t)
	_, err := conn.Exec(`
		INSERT INTO content_documents (id,kind,slug) VALUES
			(41,'ecosystem','empresa-de-teste'),
			(42,'contributor','colaborador-de-teste'),
			(43,'material','tutorial-de-teste'),
			(44,'material','material-sem-autorizacao');
		INSERT INTO content_revisions (document_id,title,fields_json,state) VALUES
			(41,'Empresa de teste','{"regional":"true","type":"empresa","city":"Criciúma","category":"Software","url":"https://empresa.example","summary":"Descrição de teste"}','published'),
			(42,'Colaborador de teste','{"authorized":"true","type":"tecnica","role":"Mantenedor","summary":"Revisão de código"}','published'),
			(43,'Tutorial de teste','{"publication":"true","kind":"tutorial","topic":"Go","author":"Equipe de teste","url":"https://tutoriais.example/go","date":"2026-12-04"}','published'),
			(44,'Material sem autorização','{"publication":"false","kind":"tutorial","topic":"Go","author":"Sem autorização","url":"https://tutoriais.example/privado","date":"2026-12-04"}','published');
		UPDATE content_documents
		SET current_revision_id=(SELECT id FROM content_revisions WHERE document_id=content_documents.id),
		    public_revision_id=(SELECT id FROM content_revisions WHERE document_id=content_documents.id)
		WHERE id BETWEEN 41 AND 44;
	`)
	if err != nil {
		t.Fatal(err)
	}
	mediaService, err := media.New(t.Context(), conn, media.Config{LocalDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	site := &web.Site{BaseURL: "https://example.test"}
	mux := http.NewServeMux()
	Register(mux, store, NewCache(conn), site, mediaService)
	for _, tc := range []struct{ path, want, omit string }{
		{"/ecossistema?tipo=empresa&cidade=Crici%C3%BAma", "Empresa de teste", "Nenhum cadastro encontrado"},
		{"/ecossistema?tipo=comunidade", "Nenhum cadastro encontrado", "Empresa de teste"},
		{"/colaboradores", "Mantenedor", "Ainda não há reconhecimentos"},
		{"/conhecimento?tipo=tutorial&tema=Go&q=teste", "material-tutorial-de-teste", "Material sem autorização"},
	} {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", tc.path, nil))
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), tc.want) || strings.Contains(w.Body.String(), tc.omit) {
			t.Errorf("%s: status=%d, consta %q=%v, expõe %q=%v", tc.path, w.Code, tc.want, strings.Contains(w.Body.String(), tc.want), tc.omit, strings.Contains(w.Body.String(), tc.omit))
		}
	}
}

func TestEditorialValidationAndRepositoryAllowlist(t *testing.T) {
	for _, input := range []string{
		"https://example.test/x", "../name", "org/..", "org/repo/child",
		"org/repo?foo=bar", "org/repo.git", "org/%2fother",
	} {
		if _, err := repositories(input); err == nil {
			t.Fatalf("aceitou endereço inválido: %s", input)
		}
	}
	repos, err := repositories("CriciDev/site\ncricidev/SITE\nCriciDev/vagas-frontend")
	if err != nil || !reflect.DeepEqual(repos, []string{"CriciDev/site", "CriciDev/vagas-frontend"}) {
		t.Fatalf("repositórios normalizados = %v, erro = %v", repos, err)
	}
	doc := content.Document{Fields: map[string]string{"repositories": "CriciDev/site"}}
	if err := validateProject(t.Context(), doc, false); err != nil {
		t.Fatal(err)
	}
	if err := validateProject(t.Context(), doc, true); err == nil {
		t.Fatal("publicação sem adoção oficial")
	}
	doc.Fields["official"] = "true"
	if err := validateProject(t.Context(), doc, true); err != nil {
		t.Fatal(err)
	}
	doc.Slug = "sugerir"
	if err := validateProject(t.Context(), doc, false); err == nil {
		t.Fatal("proposta ocupou o caminho reservado ao formulário")
	}
	if err := validateContributor(t.Context(), doc, true); err == nil {
		t.Fatal("reconhecimento sem autorização")
	}
}

func TestKnowledgeSearchCombinesFilters(t *testing.T) {
	doc := content.Document{Title: "Criação de testes", Fields: map[string]string{
		"kind": "tutorial", "topic": "Go", "author": "Equipe editorial",
	}}
	if !matchesMaterial(doc, knowledgeView{Type: "tutorial", Topic: "Go", Search: "TESTES editorial"}) {
		t.Fatal("busca por termos combinados não retornou título e autor")
	}
	if matchesMaterial(doc, knowledgeView{Type: "pdf", Topic: "Go", Search: "testes"}) {
		t.Fatal("filtro de tipo ignorado")
	}
}
