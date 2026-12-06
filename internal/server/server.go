package server

import (
	"encoding/json"
	"net/http"
	"os"
	"path"
	"strings"
	"time"

	"cricidev/site/internal/agenda"
	"cricidev/site/internal/analytics"
	"cricidev/site/internal/auth"
	"cricidev/site/internal/backup"
	"cricidev/site/internal/catalog"
	"cricidev/site/internal/content"
	"cricidev/site/internal/mail"
	"cricidev/site/internal/media"
	"cricidev/site/internal/recap"
	"cricidev/site/internal/requests"
	"cricidev/site/internal/web"
)

type Server struct {
	handler http.Handler
}

type Platform struct {
	Site     *web.Site
	Content  *content.Store
	Auth     *auth.Service
	Media    *media.Service
	Requests *requests.Store
	Catalog  *catalog.Cache
	Mail     *mail.Service
	Backup   *backup.Service
}

func New(store *analytics.Store, platform *Platform) *Server {
	mux := http.NewServeMux()
	mux.Handle("GET /assets/", assetServer())
	mux.HandleFunc("/api/events", platformEventsHandler(store))
	mux.HandleFunc("/health", healthHandler(store))
	platform.publicRoutes(mux)
	agenda.Register(mux, platform.Content, platform.Site, platform.Media)
	platform.Media.Register(mux, platform.Content, platform.Site, platform.Auth, platform.Requests)
	catalog.Register(mux, platform.Content, platform.Catalog, platform.Site, platform.Media)
	recap.Register(mux, platform.Content, platform.Site, platform.Media)
	platform.Auth.Register(mux)
	content.Register(mux, platform.Content, platform.Auth, platform.Site)
	requests.Register(mux, platform.Requests, platform.Content, platform.Auth, platform.Site)
	platform.Mail.Register(mux, platform.Auth)
	mux.HandleFunc("GET /admin", platform.Auth.Require(platform.dashboard(store)))
	return &Server{handler: web.SecurityHeaders(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/admin/") {
			r = r.WithContext(content.WithReferenceOrigin(r.Context(), platform.Site.BaseURL))
		}
		mux.ServeHTTP(w, r)
	}))}
}

func (s *Server) Handler() http.Handler { return s.handler }

func assetServer() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/assets/")
		switch path.Ext(name) {
		case ".css", ".js", ".png", ".svg", ".jpg", ".webp", ".woff2":
		default:
			http.NotFound(w, r)
			return
		}
		if strings.HasSuffix(name, ".test.js") {
			http.NotFound(w, r)
			return
		}
		file, err := os.OpenInRoot("assets", name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer file.Close()
		info, err := file.Stat()
		if err != nil || !info.Mode().IsRegular() {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "public, max-age=300")
		http.ServeContent(w, r, path.Base(name), info.ModTime(), file)
	})
}

func healthHandler(store *analytics.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		if err := store.Health(r.Context()); err != nil {
			http.Error(w, "unhealthy", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok", "timestamp": time.Now().UTC()})
	}
}
