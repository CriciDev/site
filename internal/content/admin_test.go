package content

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"cricidev/site/internal/auth"
	"cricidev/site/internal/web"
)

func TestAdminRoutesEnforceSessionCSRFAndReview(t *testing.T) {
	store := testStore(t, Kind{Key: "event", Label: "Eventos"})
	authSchema, err := os.ReadFile("../../db/migrations/001_admin.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.Exec(string(authSchema)); err != nil {
		t.Fatal(err)
	}
	site := &web.Site{BaseURL: "http://127.0.0.1:8080"}
	gate, err := auth.New(t.Context(), store.db, site, auth.Config{
		ClientID: "fixture", ClientSecret: "fixture", BootstrapIDs: []int64{900},
	})
	if err != nil {
		t.Fatal(err)
	}
	seedSession := func(id int, role string) (token, csrf string) {
		t.Helper()
		token = base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{byte(id)}, 32))
		csrf = base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{byte(id + 1)}, 32))
		hash := sha256.Sum256([]byte(token))
		expires := time.Now().Add(time.Hour).Unix()
		if _, err := store.db.Exec("INSERT INTO admins(github_id,role,active) VALUES(?,?,1)", id, role); err != nil {
			t.Fatal(err)
		}
		if _, err := store.db.Exec("INSERT INTO sessions_admin VALUES(?,?,?,?,?)", hash[:], id, csrf, expires, expires); err != nil {
			t.Fatal(err)
		}
		return token, csrf
	}
	editor, editorCSRF := seedSession(100, auth.Editor)
	organizer, organizerCSRF := seedSession(200, auth.Organizer)
	mux := http.NewServeMux()
	Register(mux, store, gate, site)
	d := draft(t, store, "event", "Rascunho de teste")

	send := func(method, path, token string, fields url.Values) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, site.BaseURL+path, strings.NewReader(fields.Encode()))
		if method == http.MethodPost {
			r.Header.Set("Origin", site.BaseURL)
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		if token != "" {
			r.AddCookie(&http.Cookie{Name: "cricidev_admin_session", Value: token})
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}
	if w := send(http.MethodGet, previewURL(d, d.Revision), "", nil); w.Code != http.StatusSeeOther ||
		!strings.HasPrefix(w.Header().Get("Location"), "/admin/login") {
		t.Fatalf("unprotected preview: %d %q", w.Code, w.Header().Get("Location"))
	}
	fields := url.Values{"action": {"publish"}, "title": {d.Title}, "revision": {strconv.FormatInt(d.Revision, 10)}}
	if w := send(http.MethodPost, editURL(d), organizer, fields); w.Code != http.StatusForbidden {
		t.Fatalf("missing CSRF accepted: %d", w.Code)
	}
	fields.Set("csrf", editorCSRF)
	if w := send(http.MethodPost, editURL(d), editor, fields); w.Code != http.StatusForbidden {
		t.Fatalf("editor publication accepted: %d", w.Code)
	}
	fields.Set("action", "review")
	if w := send(http.MethodPost, editURL(d), editor, fields); w.Code != http.StatusSeeOther {
		t.Fatalf("could not submit for review: %d %s", w.Code, w.Body)
	}
	if _, err := store.Public(t.Context(), d.Kind, d.Slug); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("review appeared in public repository: %v", err)
	}
	w := send(http.MethodGet, "/admin/aprovacoes", organizer, nil)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), d.Title) || !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
		t.Fatalf("could not review in the protected queue: %d", w.Code)
	}
	fields.Set("revision", strconv.FormatInt(latest(t, store, d).Revision, 10))
	fields.Set("csrf", organizerCSRF)
	fields.Set("action", "publish")
	if w := send(http.MethodPost, editURL(d), organizer, fields); w.Code != http.StatusSeeOther {
		t.Fatalf("authorized organizer could not publish: %d %s", w.Code, w.Body)
	}
	if d, err := store.Public(t.Context(), d.Kind, d.Slug); err != nil || d.State != Published {
		t.Fatalf("approved event did not appear in the public repository: %+v (%v)", d, err)
	}
}
