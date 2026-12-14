package catalog

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"cricidev/site/db"
	"cricidev/site/internal/content"

	_ "modernc.org/sqlite"
)

func openCatalog(t *testing.T) (*sql.DB, *content.Store) {
	t.Helper()
	conn, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = conn.Close() })
	if _, err := conn.Exec("PRAGMA foreign_keys = ON"); err != nil {
		t.Fatal(err)
	}
	analyticsSchema, err := os.ReadFile("../../db/schema.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(string(analyticsSchema)); err != nil {
		t.Fatal(err)
	}
	if err := db.Apply(t.Context(), conn); err != nil {
		t.Fatal(err)
	}
	return conn, content.New(conn, Kinds())
}

func TestGitHubCacheDailyFallbackAndVisibility(t *testing.T) {
	conn, store := openCatalog(t)
	var requests atomic.Int64
	var mode atomic.Int32
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Method != http.MethodGet || r.Header.Get("Authorization") != "" {
			t.Error("integração deve fazer apenas GET anônimo")
		}
		switch strings.TrimPrefix(r.URL.Path, "/repos/CriciDev/site") {
		case "":
			switch mode.Load() {
			case 1:
				http.Error(w, "indisponível", http.StatusBadGateway)
			case 2:
				fmt.Fprint(w, `{"full_name":"CriciDev/site","private":true,"visibility":"private","has_issues":true}`)
			default:
				fmt.Fprint(w, `{"full_name":"CriciDev/site","private":false,"visibility":"public","description":"Site","stargazers_count":4,"has_issues":true}`)
			}
		case "/languages":
			fmt.Fprint(w, `{"CSS":70,"Go":100}`)
		case "/contributors":
			w.Header().Set("Link", `<https://api.github.com/repos/CriciDev/site/contributors?page=3&per_page=1>; rel="last"`)
			fmt.Fprint(w, `[{"login":"github-person","email":"privado@example.test"}]`)
		case "/issues":
			fmt.Fprint(w, `[
				{"number":1,"title":"Documentar o ambiente","state":"open"},
				{"number":2,"title":"Este item é PR","state":"open","pull_request":{}},
				{"number":3,"title":"Issue fechada","state":"closed"}]`)
		case "/commits":
			fmt.Fprint(w, `[{"sha":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","commit":{
				"message":"Melhorias na documentação\nMensagem completa",
				"committer":{"name":"Nome não necessário","email":"autor@example.test","date":"2026-12-03T16:00:00Z"}}}]`)
		case "/pulls":
			fmt.Fprint(w, `[{"number":2,"title":"Ajuste em revisão","updated_at":"2026-12-04T00:00:00Z"}]`)
		default:
			t.Errorf("rota inesperada: %s", r.URL)
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(mock.Close)

	cache := NewCache(conn)
	cache.api.base = mock.URL
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	cache.now = func() time.Time { return now }
	ctx := t.Context()
	names := []string{"CriciDev/site"}
	if err := cache.refresh(ctx, names); err != nil {
		t.Fatal(err)
	}
	updated := now
	initialRequests := requests.Load()
	view, err := cache.snapshot(ctx, names[0])
	if err != nil || view.Stale || !view.Updated.Equal(updated) || view.Stars != 4 ||
		!reflect.DeepEqual(view.Languages, []string{"Go", "CSS"}) ||
		len(view.Issues) != 1 || view.Issues[0].Number != 1 ||
		len(view.Activity) != 2 || view.Activity[0].Type != "Pull request" || view.Activity[1].Title != "Melhorias na documentação" ||
		view.Contributors == nil || *view.Contributors != 3 {
		t.Fatalf("snapshot inesperado: %+v, erro=%v", view, err)
	}
	var payload string
	if err := conn.QueryRow("SELECT payload_json FROM github_public_cache").Scan(&payload); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(payload, "@example.test") || strings.Contains(payload, "github-person") {
		t.Fatal("snapshot guardou informações de pessoas que não são necessárias")
	}
	if err := cache.refresh(ctx, names); err != nil || requests.Load() != initialRequests {
		t.Fatalf("job repetiu consulta no mesmo dia: %v, chamadas=%d", err, requests.Load())
	}

	mode.Store(1)
	now = now.Add(24 * time.Hour)
	if err := cache.refresh(ctx, names); err == nil {
		t.Fatal("falha transitória não registrada")
	}
	stale, err := cache.snapshot(ctx, names[0])
	if err != nil || !stale.Stale || !stale.Updated.Equal(updated) || stale.Stars != 4 {
		t.Fatalf("última cópia indisponível: %+v, %v", stale, err)
	}
	if err := cache.refresh(ctx, names); err != nil || requests.Load() != initialRequests+1 {
		t.Fatalf("job ignorou intervalo de nova tentativa: %v, chamadas=%d", err, requests.Load())
	}
	if err := cache.CheckRefresh(ctx, store); err != nil {
		t.Fatalf("uma falha transitória não deveria gerar alerta: %v", err)
	}
	now = now.Add(13 * time.Hour)
	if err := cache.CheckRefresh(ctx, store); err == nil {
		t.Fatal("cache com falha e sem atualização há mais de 36 horas deveria gerar alerta")
	}

	mode.Store(2)
	if err := cache.refresh(ctx, names); err != nil || requests.Load() != initialRequests+2 {
		t.Fatalf("consultou endpoints de repositório privado: %v, chamadas=%d", err, requests.Load())
	}
	if _, err := cache.snapshot(ctx, names[0]); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("cópia de repositório privado ainda visível: %v", err)
	}
	if err := conn.QueryRow("SELECT payload_json FROM github_public_cache").Scan(&payload); err != nil || payload != "" {
		t.Fatalf("cópia de repositório privado não eliminada: %q, %v", payload, err)
	}
	if err := cache.CheckRefresh(ctx, store); err != nil {
		t.Fatalf("repositório privado deve sair do cache e dos alertas: %v", err)
	}
}
