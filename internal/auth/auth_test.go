package auth

import (
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"cricidev/site/internal/web"
	_ "modernc.org/sqlite"
)

const testOrigin = "https://comunidade.example"

func authDB(t *testing.T) *sql.DB {
	t.Helper()
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	database.SetMaxOpenConns(1)
	if _, err := database.Exec(`PRAGMA foreign_keys = ON`); err != nil {
		t.Fatal(err)
	}
	migration, err := os.ReadFile("../../db/migrations/001_admin.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(string(migration)); err != nil {
		t.Fatal(err)
	}
	return database
}

func authService(t *testing.T, database *sql.DB) *Service {
	t.Helper()
	service, err := New(t.Context(), database, &web.Site{BaseURL: testOrigin}, Config{
		ClientID: "oauth-test", ClientSecret: "synthetic-server-secret", BootstrapIDs: []int64{413},
	})
	if err != nil {
		t.Fatal(err)
	}
	return service
}

type testTransport func(*http.Request) (*http.Response, error)

func (transport testTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return transport(r)
}

func request(handler http.Handler, method, path, origin string, form url.Values, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, testOrigin+path, strings.NewReader(form.Encode()))
	if method == http.MethodPost {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if origin != "" {
		r.Header.Set("Origin", origin)
	}
	for _, cookie := range cookies {
		r.AddCookie(cookie)
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	return w
}

func fromResponse(t *testing.T, response *httptest.ResponseRecorder, name string) *http.Cookie {
	t.Helper()
	for _, cookie := range response.Result().Cookies() {
		if cookie.Name == name {
			return cookie
		}
	}
	t.Fatalf("expected response cookie %s", name)
	return nil
}

func TestGitHubOAuthBindsPKCEToBrowserAndUsesStableID(t *testing.T) {
	database := authDB(t)
	service := authService(t, database)
	mux := http.NewServeMux()
	service.Register(mux)
	var challenge string
	var providerCalls int
	providerID := int64(413)
	service.client.Transport = testTransport(func(r *http.Request) (*http.Response, error) {
		providerCalls++
		var content string
		switch r.URL.String() {
		case githubToken:
			if err := r.ParseForm(); err != nil {
				t.Fatal(err)
			}
			verifier := r.PostForm.Get("code_verifier")
			if !tokenShape(verifier) || base64.RawURLEncoding.EncodeToString(digest(verifier)) != challenge || r.PostForm.Get("redirect_uri") != testOrigin+callbackPath || r.PostForm.Get("code") != "test-code" {
				t.Fatal("invalid token exchange parameters")
			}
			content = `{"token_type":"bearer","access_token":"only-for-test"}`
		case githubUser:
			if got := r.Header.Get("Authorization"); got != "Bearer only-for-test" {
				t.Fatal("identity request used the wrong authorization header")
			}
			content = fmt.Sprintf(`{"id":%d,"login":"renamed-login","email":"not-stored@example.com"}`, providerID)
		default:
			t.Fatalf("unexpected provider URL %s", r.URL)
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(content)), Header: http.Header{}}, nil
	})
	start := func(next string) (string, *http.Cookie) {
		response := request(mux, http.MethodPost, "/admin/oauth/start", testOrigin, url.Values{"next": {next}})
		if response.Code != http.StatusSeeOther {
			t.Fatalf("start returned %d", response.Code)
		}
		target, err := url.Parse(response.Header().Get("Location"))
		if err != nil {
			t.Fatal(err)
		}
		params := target.Query()
		challenge = params.Get("code_challenge")
		if target.Host != "github.com" || params.Get("code_challenge_method") != "S256" || !tokenShape(challenge) || params.Has("scope") || params.Has("client_secret") {
			t.Fatalf("unexpected authorization URL locations or parameters %v", params)
		}
		browser := fromResponse(t, response, service.cookieName(oauthCookie))
		state := params.Get("state")
		if !browser.HttpOnly || !browser.Secure || browser.SameSite != http.SameSiteLaxMode || state == browser.Value {
			t.Fatalf("OAuth state is not tied to an independent secure browser cookie")
		}
		return callbackPath + "?code=test-code&state=" + state, browser
	}
	callback, browser := start("/admin/solicitacoes/16")
	missing := request(mux, http.MethodGet, callback, "", nil)
	missingPage := request(mux, http.MethodGet, missing.Header().Get("Location"), "", nil)
	if missing.Code != http.StatusSeeOther || missingPage.Code != http.StatusBadRequest || providerCalls != 0 || strings.Contains(missing.Body.String(), "test-code") || missing.Header().Get("Referrer-Policy") != "no-referrer" || missingPage.Header().Get("Referrer-Policy") != "same-origin" {
		t.Fatal("callback without the browser cookie reached provider or rendered the code")
	}
	accepted := request(mux, http.MethodGet, callback, "", nil, browser)
	if accepted.Code != http.StatusSeeOther || accepted.Header().Get("Location") != "/admin/solicitacoes/16" || providerCalls != 2 {
		t.Fatalf("OAuth callback failed: %d, %s", accepted.Code, accepted.Header().Get("Location"))
	}
	session := fromResponse(t, accepted, service.cookieName(sessionCookie))
	if !session.HttpOnly || !session.Secure || session.Path != "/" || session.SameSite != http.SameSiteLaxMode || session.MaxAge <= 0 {
		t.Fatal("session cookie is missing security attributes")
	}
	identity, err := service.authenticate(t.Context(), session.Value)
	if err != nil || identity.user.ID != 413 || identity.user.Role != Admin || identity.user.Login != "renamed-login" {
		t.Fatalf("unexpected authenticated identity %+v %v", identity.user, err)
	}
	replay := request(mux, http.MethodGet, callback, "", nil, browser)
	if replay.Header().Get("Location") != "/admin/login?erro=expirado" || providerCalls != 2 {
		t.Fatal("used OAuth state reached provider again")
	}

	callback, browser = start("//other.example/admin")
	rotated := request(mux, http.MethodGet, callback, "", nil, browser, session)
	newSession := fromResponse(t, rotated, service.cookieName(sessionCookie))
	if rotated.Header().Get("Location") != "/admin" || session.Value == newSession.Value {
		t.Fatal("OAuth did not rotate session and constrain return destination")
	}
	if _, err := service.authenticate(t.Context(), session.Value); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("previous session still exists: %v", err)
	}

	providerID = 1091
	callback, browser = start("/admin")
	denied := request(mux, http.MethodGet, callback, "", nil, browser)
	deniedPage := request(mux, http.MethodGet, denied.Header().Get("Location"), "", nil)
	if denied.Code != http.StatusSeeOther || deniedPage.Code != http.StatusForbidden {
		t.Fatalf("unauthorized ID sharing the authorized user's login got login page %d", deniedPage.Code)
	}
	var accounts int
	if err := database.QueryRow(`SELECT COUNT(*) FROM admins`).Scan(&accounts); err != nil || accounts != 1 {
		t.Fatalf("unapproved OAuth identity changed the roster: %d, %v", accounts, err)
	}
}

func TestAdminPermissionsCSRFRotationAndLogout(t *testing.T) {
	database := authDB(t)
	service := authService(t, database)
	mux := http.NewServeMux()
	service.Register(mux)
	mux.HandleFunc("GET /admin/protected", service.Require(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	if response := request(mux, http.MethodGet, "/admin/protected", "", nil); response.Code != http.StatusSeeOther || !strings.HasPrefix(response.Header().Get("Location"), "/admin/login") {
		t.Fatal("anonymous visit reached private handler")
	}
	admin, adminCSRF := issueSession(t, service, 413)
	blocked := request(mux, http.MethodPost, "/admin/acessos", testOrigin, url.Values{"github_id": {"58"}, "role": {Editor}, "active": {"1"}}, admin)
	if blocked.Code != http.StatusForbidden {
		t.Fatalf("missing CSRF returned %d", blocked.Code)
	}
	blocked = request(mux, http.MethodPost, "/admin/acessos?csrf="+adminCSRF, testOrigin, nil, admin)
	if blocked.Code != http.StatusForbidden {
		t.Fatalf("query-string CSRF returned %d", blocked.Code)
	}
	form := url.Values{"csrf": {adminCSRF}, "github_id": {"58"}, "role": {Editor}, "active": {"1"}}
	blocked = request(mux, http.MethodPost, "/admin/acessos", "https://other.example", form, admin)
	if blocked.Code != http.StatusForbidden {
		t.Fatalf("cross-origin state change returned %d", blocked.Code)
	}
	created := request(mux, http.MethodPost, "/admin/acessos", testOrigin, form, admin)
	if created.Code != http.StatusSeeOther {
		t.Fatalf("valid administrative grant returned %d", created.Code)
	}
	editor, editorCSRF := issueSession(t, service, 58)
	if denied := request(mux, http.MethodGet, "/admin/acessos", "", nil, editor); denied.Code != http.StatusForbidden {
		t.Fatalf("editor can view access management, status %d", denied.Code)
	}
	if denied := request(mux, http.MethodPost, "/admin/acessos", testOrigin, url.Values{"csrf": {editorCSRF}}, editor); denied.Code != http.StatusForbidden {
		t.Fatalf("editor can manage access, status %d", denied.Code)
	}
	if revoked := request(mux, http.MethodPost, "/admin/acessos/58", testOrigin, url.Values{"csrf": {adminCSRF}, "revision": {"1"}, "role": {Editor}}, admin); revoked.Code != http.StatusSeeOther {
		t.Fatalf("admin revocation returned %d", revoked.Code)
	}
	if after := request(mux, http.MethodGet, "/admin/protected", "", nil, editor); after.Code != http.StatusSeeOther {
		t.Fatal("revoked session reached private handler")
	}
	if lastAdmin := request(mux, http.MethodPost, "/admin/acessos/413", testOrigin, url.Values{"csrf": {adminCSRF}, "revision": {"1"}, "role": {Editor}}, admin); lastAdmin.Code != http.StatusConflict {
		t.Fatalf("demoting last admin returned %d", lastAdmin.Code)
	}
	if logout := request(mux, http.MethodPost, "/admin/sair", testOrigin, url.Values{"csrf": {adminCSRF}}, admin); logout.Code != http.StatusSeeOther {
		t.Fatalf("valid logout returned %d", logout.Code)
	}
	if after := request(mux, http.MethodGet, "/admin/protected", "", nil, admin); after.Code != http.StatusSeeOther {
		t.Fatal("logged out session reached private handler")
	}
}

func issueSession(t *testing.T, service *Service, id int64) (*http.Cookie, string) {
	t.Helper()
	token, err := service.createSession(t.Context(), User{ID: id, Login: "synthetic-login"}, "")
	if err != nil {
		t.Fatal(err)
	}
	identity, err := service.authenticate(t.Context(), token)
	if err != nil {
		t.Fatal(err)
	}
	return &http.Cookie{Name: service.cookieName(sessionCookie), Value: token}, identity.csrf
}

func TestSessionExpiryAndBootstrapPreserveAuthorizationHistory(t *testing.T) {
	database := authDB(t)
	service := authService(t, database)
	ctx := context.Background()
	cookie, _ := issueSession(t, service, 413)
	expired := time.Now().Add(-time.Second).Unix()
	if _, err := database.Exec(`UPDATE sessions_admin SET idle_until = ? WHERE token_hash = ?`, expired, digest(cookie.Value)); err != nil {
		t.Fatal(err)
	}
	if _, err := service.authenticate(ctx, cookie.Value); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("expired session authenticated: %v", err)
	}
	if err := service.bootstrap(ctx, []int64{199}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.createSession(ctx, User{ID: 199}, ""); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("subsequent bootstrap environment granted new access: %v", err)
	}
	if _, err := New(ctx, database, &web.Site{BaseURL: "http://comunidade.example"}, Config{ClientID: "id", ClientSecret: "test"}); err == nil {
		t.Fatal("OAuth was enabled over non-loopback HTTP")
	}
}

func TestOAuthAttemptExpiryAndRateLimit(t *testing.T) {
	service := authService(t, authDB(t))
	now := time.Now()
	state := randomToken()
	for i := range 40 {
		if !service.saveAttempt(now, "peer", "", fmt.Sprint(i), oauthAttempt{state: state, expires: now.Add(attemptLifetime)}) {
			t.Fatalf("attempt %d rejected below the peer limit", i)
		}
	}
	if service.saveAttempt(now, "peer", "", "limited", oauthAttempt{}) {
		t.Fatal("attempt accepted above the per-peer limit")
	}
	if _, ok := service.consumeAttempt("1", randomToken(), now); ok {
		t.Fatal("callback accepted state from another attempt")
	}
	if _, ok := service.consumeAttempt("1", state, now.Add(attemptLifetime)); ok {
		t.Fatal("callback accepted expired state")
	}
}
