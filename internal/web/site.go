package web

import (
	"bytes"
	"context"
	"crypto/rand"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"cricidev/site/pages/layout"
	"github.com/a-h/templ"
)

type Meta = layout.Meta

type Site struct {
	BaseURL  string
	NoIndex  bool
	Settings func(context.Context) layout.Settings
}

func (s *Site) Links(ctx context.Context) layout.Settings {
	if s.Settings != nil {
		return s.Settings(ctx)
	}
	return layout.DefaultSettings()
}

func (s *Site) PublicURL(path string) string {
	return strings.TrimRight(s.BaseURL, "/") + localPath(path)
}

func (s *Site) Render(w http.ResponseWriter, r *http.Request, status int, meta Meta, body templ.Component) {
	meta.Admin = meta.Admin || r.URL.Path == "/admin" || strings.HasPrefix(r.URL.Path, "/admin/")
	meta.NoIndex = meta.NoIndex || s.NoIndex || meta.Admin || status >= http.StatusBadRequest || formPath(r.URL.Path)
	if !meta.NoIndex && meta.Canonical == "" {
		meta.Canonical = s.PublicURL(r.URL.EscapedPath())
	}
	if strings.HasPrefix(meta.Image, "/") {
		meta.Image = s.PublicURL(meta.Image)
	}
	if !meta.NoIndex && meta.Image == "" {
		meta.Image = s.PublicURL("/assets/img/logo-header.png")
	}
	theme := "dark"
	if cookie, err := r.Cookie("cricidev_theme"); err == nil && cookie.Value == "light" {
		theme = "light"
	}
	nonce := rand.Text()
	ctx := templ.WithNonce(r.Context(), nonce)
	var html bytes.Buffer
	if err := layout.Page(meta, theme, s.Links(ctx), r.URL.RequestURI(), body).Render(ctx, &html); err != nil {
		log.Print("falha ao renderizar página")
		http.Error(w, "Não foi possível carregar a página.", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", policy(" 'nonce-"+nonce+"'", oauthForm(r.URL.Path)))
	w.Header().Add("Vary", "Cookie")
	if w.Header().Get("Cache-Control") == "" {
		w.Header().Set("Cache-Control", "private, no-cache")
	}
	if meta.NoIndex {
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	}
	w.WriteHeader(status)
	_, _ = html.WriteTo(w)
}

func formPath(path string) bool {
	switch path {
	case "/eventos/palestrar", "/eventos/sugerir", "/galeria/enviar", "/projetos/sugerir", "/conduta/denunciar", "/privacidade/solicitar":
		return true
	default:
		return false
	}
}

func (s *Site) Error(w http.ResponseWriter, r *http.Request, status int, message string) {
	s.Render(w, r, status, Meta{Title: message, NoIndex: true}, errorBody(message))
}

func (s *Site) Theme(w http.ResponseWriter, r *http.Request) {
	origin := r.Header.Get("Origin")
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" ||
		(origin != "" && !strings.EqualFold(origin, s.BaseURL) && !requestOrigin(r, origin)) {
		s.Error(w, r, http.StatusForbidden, "Não foi possível alterar o tema.")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if err := r.ParseForm(); err != nil {
		s.Error(w, r, http.StatusBadRequest, "Preferência de tema inválida.")
		return
	}
	theme := r.PostForm.Get("theme")
	if theme != "light" && theme != "dark" {
		s.Error(w, r, http.StatusBadRequest, "Preferência de tema inválida.")
		return
	}
	secure := r.TLS != nil || strings.EqualFold("https://"+r.Host, s.BaseURL)
	http.SetCookie(w, &http.Cookie{
		Name: "cricidev_theme", Value: theme, Path: "/", HttpOnly: true, Secure: secure,
		SameSite: http.SameSiteLaxMode, MaxAge: int((365 * 24 * time.Hour).Seconds()),
	})
	http.Redirect(w, r, localPath(r.PostForm.Get("return_to")), http.StatusSeeOther)
}

func localPath(raw string) string {
	u, err := url.ParseRequestURI(raw)
	if err != nil || !strings.HasPrefix(raw, "/") || u.IsAbs() || u.Host != "" ||
		strings.HasPrefix(u.Path, "//") || strings.ContainsAny(u.Path, "\\\r\n\x00") {
		return "/"
	}
	return u.RequestURI()
}

func requestOrigin(r *http.Request, origin string) bool {
	scheme := "http://"
	if r.TLS != nil {
		scheme = "https://"
	}
	return strings.EqualFold(origin, scheme+r.Host)
}

func SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		w.Header().Set("Content-Security-Policy", policy("", oauthForm(r.URL.Path)))
		if r.URL.Path == "/admin" || strings.HasPrefix(r.URL.Path, "/admin/") {
			w.Header().Set("Cache-Control", "private, no-store")
			w.Header().Set("X-Robots-Tag", "noindex, nofollow")
		}
		next.ServeHTTP(w, r)
	})
}

func oauthForm(path string) bool { return path == "/admin/login" || path == "/admin/oauth/start" }

func policy(nonce string, oauth bool) string {
	form := "form-action 'self'; "
	if oauth {
		form = "form-action 'self' https://github.com; "
	}
	return "default-src 'self'; base-uri 'none'; frame-ancestors 'none'; object-src 'none'; " + form +
		"script-src 'self' https://unpkg.com" + nonce + "; style-src 'self' https://fonts.googleapis.com; " +
		"font-src 'self' https://fonts.gstatic.com; img-src 'self'"
}
