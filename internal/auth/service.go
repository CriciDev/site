package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"net"
	"net/http"
	"net/url"
	"path"
	"strings"
	"sync"
	"time"

	"cricidev/site/internal/web"
	"github.com/a-h/templ"
)

const (
	Admin     = "admin"
	Organizer = "organizer"
	Editor    = "editor"

	sessionLifetime = 8 * time.Hour
	idleLifetime    = 30 * time.Minute
	attemptLifetime = 10 * time.Minute
	callbackPath    = "/admin/oauth/callback"
)

type User struct {
	ID         int64
	Role       string
	Login      string
	Restricted bool
}

type Config struct {
	ClientID     string
	ClientSecret string
	BootstrapIDs []int64
}

type Service struct {
	db       *sql.DB
	site     *web.Site
	cfg      Config
	client   *http.Client
	origin   string
	redirect string
	secure   bool
	accessMu sync.RWMutex

	mu         sync.Mutex
	attempts   map[string]oauthAttempt
	rateWindow int64
	starts     int
	peerStarts map[string]int
}

type principal struct {
	user User
	csrf string
}

type principalKey struct{}

func Current(r *http.Request) User {
	identity, _ := r.Context().Value(principalKey{}).(principal)
	return identity.user
}

func CSRF(r *http.Request) string {
	identity, _ := r.Context().Value(principalKey{}).(principal)
	return identity.csrf
}

func New(ctx context.Context, db *sql.DB, site *web.Site, cfg Config) (*Service, error) {
	if (cfg.ClientID == "") != (cfg.ClientSecret == "") {
		return nil, errors.New("GitHub OAuth requires both client ID and client secret")
	}
	s := &Service{
		db: db, site: site, cfg: cfg,
		client: &http.Client{
			Timeout: 8 * time.Second,
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		attempts: make(map[string]oauthAttempt),
	}
	if !s.enabled() {
		return s, nil
	}
	callback, err := url.Parse(site.PublicURL(callbackPath))
	if err != nil || callback.User != nil || callback.Hostname() == "" || callback.Path != callbackPath || callback.RawQuery != "" || callback.Fragment != "" {
		return nil, errors.New("GitHub OAuth requires a valid public origin")
	}
	ip := net.ParseIP(callback.Hostname())
	local := strings.EqualFold(callback.Hostname(), "localhost") || (ip != nil && ip.IsLoopback())
	if callback.Scheme != "https" && !(callback.Scheme == "http" && local) {
		return nil, errors.New("GitHub OAuth callback requires HTTPS outside loopback")
	}
	s.secure = callback.Scheme == "https"
	originHost := callback.Host
	if port := callback.Port(); (s.secure && port == "443") || (!s.secure && port == "80") {
		originHost = strings.TrimSuffix(originHost, ":"+port)
	}
	s.origin = callback.Scheme + "://" + originHost
	s.redirect = callback.String()
	if err := s.bootstrap(ctx, cfg.BootstrapIDs); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Service) enabled() bool {
	return s.cfg.ClientID != "" && s.cfg.ClientSecret != ""
}

func (s *Service) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /admin/login", s.login)
	mux.HandleFunc("POST /admin/oauth/start", s.beginOAuth)
	mux.HandleFunc("GET "+callbackPath, s.completeOAuth)
	mux.HandleFunc("POST /admin/sair", s.require(s.logout, true))
	mux.HandleFunc("GET /admin/acessos", s.Require(s.accesses))
	mux.HandleFunc("POST /admin/acessos", s.require(s.saveAccess, true))
	mux.HandleFunc("POST /admin/acessos/filtrar", s.Require(s.accesses))
	mux.HandleFunc("POST /admin/acessos/{id}", s.require(s.saveAccess, true))
}

func (s *Service) render(w http.ResponseWriter, r *http.Request, status int, title string, body templ.Component) {
	privateHeaders(w)
	s.site.Render(w, r, status, web.Meta{Title: title, Admin: true, NoIndex: true}, body)
}

func (s *Service) problem(w http.ResponseWriter, r *http.Request, status int, message string) {
	s.render(w, r, status, "Acesso administrativo", accessMessage(message))
}

func privateHeaders(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "strict-origin")
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
}

func randomToken() string {
	var bytes [32]byte
	rand.Read(bytes[:])
	return base64.RawURLEncoding.EncodeToString(bytes[:])
}

func digest(value string) []byte {
	hash := sha256.Sum256([]byte(value))
	return hash[:]
}

func tokenShape(value string) bool {
	if len(value) != 43 {
		return false
	}
	bytes, err := base64.RawURLEncoding.Strict().DecodeString(value)
	return err == nil && len(bytes) == 32
}

func (s *Service) cookieName(name string) string {
	if s.secure {
		return "__Host-" + name
	}
	return name
}

func (s *Service) cookie(w http.ResponseWriter, name, value string, lifespan time.Duration) {
	http.SetCookie(w, &http.Cookie{
		Name: s.cookieName(name), Value: value, Path: "/", MaxAge: int(lifespan.Seconds()),
		HttpOnly: true, Secure: s.secure, SameSite: http.SameSiteLaxMode,
	})
}

func (s *Service) token(r *http.Request, name string) string {
	cookie, err := r.Cookie(s.cookieName(name))
	if err != nil || !tokenShape(cookie.Value) {
		return ""
	}
	return cookie.Value
}

func (s *Service) localRequest(r *http.Request) bool {
	if site := r.Header.Get("Sec-Fetch-Site"); site == "cross-site" || site == "same-site" {
		return false
	}
	origins := r.Header.Values("Origin")
	return len(origins) == 0 || (len(origins) == 1 && strings.EqualFold(origins[0], s.origin))
}

func safeReturn(destination string) string {
	parsed, err := url.ParseRequestURI(destination)
	if err != nil || parsed.IsAbs() || parsed.Host != "" || parsed.Path != path.Clean(parsed.Path) || strings.ContainsAny(parsed.Path, "\\\r\n\x00") {
		return "/admin"
	}
	if parsed.Path != "/admin" && !strings.HasPrefix(parsed.Path, "/admin/") {
		return "/admin"
	}
	if parsed.Path == "/admin/login" || strings.HasPrefix(parsed.Path, "/admin/oauth/") || parsed.Path == "/admin/sair" {
		return "/admin"
	}
	return (&url.URL{Path: parsed.Path}).EscapedPath()
}
