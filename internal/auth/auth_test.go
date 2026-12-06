package auth

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"cricidev/site/db"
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
	if err := db.ApplyLegacy(t.Context(), database); err != nil {
		t.Fatal(err)
	}
	if err := db.Apply(t.Context(), database); err != nil {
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
	if missing.Code != http.StatusSeeOther || missingPage.Code != http.StatusBadRequest || providerCalls != 0 || strings.Contains(missing.Body.String(), "test-code") || missing.Header().Get("Referrer-Policy") != "no-referrer" || missingPage.Header().Get("Referrer-Policy") != "strict-origin" {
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
	waiting := request(mux, http.MethodGet, callback, "", nil, browser, newSession)
	waitingPage := request(mux, http.MethodGet, waiting.Header().Get("Location"), "", nil)
	if waiting.Code != http.StatusSeeOther || waiting.Header().Get("Location") != "/admin/login?pedido=pendente" ||
		waitingPage.Code != http.StatusOK || !strings.Contains(waitingPage.Body.String(), "Pedido de acesso registrado.") {
		t.Fatalf("a different GitHub ID sharing an administrator's login did not become pending: %d, %s", waiting.Code, waiting.Header().Get("Location"))
	}
	if cookie := fromResponse(t, waiting, service.cookieName(sessionCookie)); cookie.MaxAge >= 0 || cookie.Value != "" {
		t.Fatal("pending GitHub login left a session cookie")
	}
	if _, err := service.authenticate(t.Context(), newSession.Value); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("switching to a pending GitHub account left the previous session active: %v", err)
	}
	callback, browser = start("/admin")
	repeated := request(mux, http.MethodGet, callback, "", nil, browser)
	if repeated.Header().Get("Location") != "/admin/login?pedido=pendente" {
		t.Fatal("repeated identification did not remain pending")
	}
	if count, err := service.PendingAccessCount(t.Context()); err != nil || count != 1 {
		t.Fatalf("repeated identification produced %d pending requests: %v", count, err)
	}
	if hidden := request(mux, http.MethodGet, "/admin/acessos?estado=pendente", "", nil); hidden.Code != http.StatusSeeOther {
		t.Fatalf("the pending roster is reachable without an approved session: HTTP %d", hidden.Code)
	}

	var accounts int
	if err := database.QueryRow(`SELECT COUNT(*) FROM admins`).Scan(&accounts); err != nil || accounts != 1 {
		t.Fatalf("unapproved OAuth identity changed the roster: %d, %v", accounts, err)
	}
	admin, csrf := issueSession(t, service, 413)
	pending := request(mux, http.MethodGet, "/admin/acessos?estado=pendente", "", nil, admin)
	if body := pending.Body.String(); pending.Code != http.StatusOK || !strings.Contains(body, "@renamed-login") ||
		!strings.Contains(body, "GitHub ID 1091") || !strings.Contains(body, "Aprovar acesso") || strings.Contains(body, "GitHub ID 413") {
		t.Fatal("the pending filter did not render the verified identity and its approval form")
	}
	approval := url.Values{"csrf": {csrf}, "github_id": {"1091"}, "pedido": {"1"}}
	if invalid := request(mux, http.MethodPost, "/admin/acessos", testOrigin, approval, admin); invalid.Code != http.StatusBadRequest {
		t.Fatalf("approval without a role returned HTTP %d", invalid.Code)
	}
	approval.Set("role", Organizer)
	if approved := request(mux, http.MethodPost, "/admin/acessos", testOrigin, approval, admin); approved.Code != http.StatusSeeOther {
		t.Fatalf("approval with an explicit role returned HTTP %d", approved.Code)
	}
	if count, err := service.PendingAccessCount(t.Context()); err != nil || count != 0 {
		t.Fatalf("approved request remained pending: %d, %v", count, err)
	}
	if stale := request(mux, http.MethodPost, "/admin/acessos", testOrigin, approval, admin); stale.Code != http.StatusConflict {
		t.Fatalf("duplicate approval returned HTTP %d", stale.Code)
	}
	callback, browser = start("/admin")
	approvedLogin := request(mux, http.MethodGet, callback, "", nil, browser)
	approvedCookie := fromResponse(t, approvedLogin, service.cookieName(sessionCookie))
	identity, err = service.authenticate(t.Context(), approvedCookie.Value)
	if approvedLogin.Header().Get("Location") != "/admin" || err != nil || identity.user.ID != 1091 || identity.user.Role != Organizer {
		t.Fatalf("approved identity could not enter with the selected role: %+v, %v", identity.user, err)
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
	form := url.Values{"csrf": {adminCSRF}, "github_id": {"58"}, "role": {Editor}, "active": {"1"}, "notification_email": {"editor@example.invalid"}}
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
	if restored := request(mux, http.MethodPost, "/admin/acessos/58", testOrigin, url.Values{"csrf": {adminCSRF}, "revision": {"2"}, "role": {Organizer}, "active": {"1"}}, admin); restored.Code != http.StatusSeeOther {
		t.Fatalf("reauthorization returned %d", restored.Code)
	}
	var login, email string
	if err := database.QueryRow(`SELECT login, notification_email FROM admins WHERE github_id = 58`).Scan(&login, &email); err != nil || login != "" || email != "" {
		t.Fatalf("deactivation did not clear identity contact fields: %v", err)
	}
	if after := request(mux, http.MethodGet, "/admin/protected", "", nil, editor); after.Code != http.StatusSeeOther {
		t.Fatal("reauthorization reactivated a previous session")
	}
	organizer, _ := issueSession(t, service, 58)
	if denied := request(mux, http.MethodGet, "/admin/acessos", "", nil, organizer); denied.Code != http.StatusForbidden {
		t.Fatalf("organizer can view access management, status %d", denied.Code)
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
	if token, err := service.createSession(ctx, User{ID: 199, Login: "unapproved"}, ""); token != "" || !errors.Is(err, errAccessPending) {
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

func TestOAuthRolesAndProviderFailure(t *testing.T) {
	database := authDB(t)
	service := authService(t, database)
	if _, err := database.Exec(`INSERT INTO admins(github_id, role, active) VALUES (10, 'organizer', 1), (11, 'editor', 1), (12, 'editor', 0)`); err != nil {
		t.Fatal(err)
	}
	provider := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/login/oauth/access_token":
			if r.FormValue("code") == "offline" {
				http.Error(w, "synthetic-private-provider-message", http.StatusServiceUnavailable)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"token_type": "bearer", "access_token": r.FormValue("code")})
		case "/user":
			ids := map[string]int64{"admin": 413, "organizer": 10, "editor": 11, "revoked": 12}
			name := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
			_ = json.NewEncoder(w).Encode(map[string]any{"id": ids[name], "login": "fixture-login"})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(provider.Close)
	destination, err := url.Parse(provider.URL)
	if err != nil {
		t.Fatal(err)
	}
	service.client.Transport = testTransport(func(r *http.Request) (*http.Response, error) {
		copy := r.Clone(r.Context())
		copy.URL.Scheme, copy.URL.Host = destination.Scheme, destination.Host
		return provider.Client().Transport.RoundTrip(copy)
	})
	mux := http.NewServeMux()
	service.Register(mux)
	for _, tc := range []struct {
		code, role, failure string
		status              int
	}{
		{"admin", Admin, "", http.StatusOK},
		{"organizer", Organizer, "", http.StatusForbidden},
		{"editor", Editor, "", http.StatusForbidden},
		{"revoked", "", "sem-acesso", http.StatusForbidden},
		{"offline", "", "github", http.StatusBadGateway},
	} {
		t.Run(tc.code, func(t *testing.T) {
			start := request(mux, http.MethodPost, "/admin/oauth/start", testOrigin, nil)
			authorize, err := url.Parse(start.Header().Get("Location"))
			if err != nil {
				t.Fatal(err)
			}
			browser := fromResponse(t, start, service.cookieName(oauthCookie))
			query := url.Values{"code": {tc.code}, "state": {authorize.Query().Get("state")}}
			callback := request(mux, http.MethodGet, callbackPath+"?"+query.Encode(), "", nil, browser)
			if tc.failure != "" {
				if callback.Header().Get("Location") != "/admin/login?erro="+tc.failure {
					t.Fatalf("unexpected callback destination %q", callback.Header().Get("Location"))
				}
				failure := request(mux, http.MethodGet, callback.Header().Get("Location"), "", nil)
				if failure.Code != tc.status || strings.Contains(failure.Body.String(), "synthetic-private-provider-message") {
					t.Fatalf("callback failure returned %d or exposed the provider response", failure.Code)
				}
				return
			}
			cookie := fromResponse(t, callback, service.cookieName(sessionCookie))
			identity, err := service.authenticate(t.Context(), cookie.Value)
			if err != nil || identity.user.Role != tc.role {
				t.Fatalf("unexpected identity role %q: %v", identity.user.Role, err)
			}
			if access := request(mux, http.MethodGet, "/admin/acessos", "", nil, cookie); access.Code != tc.status {
				t.Fatalf("role %s got %d on the access directory", tc.role, access.Code)
			}
		})
	}
	if count, err := service.PendingAccessCount(t.Context()); err != nil || count != 0 {
		t.Fatalf("provider failure or revoked identity created a pending request: %d, %v", count, err)
	}
}

type pausedForm struct {
	io.Reader
	started chan<- struct{}
	resume  <-chan struct{}
	once    sync.Once
}

func (f *pausedForm) Read(p []byte) (int, error) {
	f.once.Do(func() { close(f.started) })
	<-f.resume
	return f.Reader.Read(p)
}

func TestRevocationWhileFormIsRead(t *testing.T) {
	database := authDB(t)
	service := authService(t, database)
	if _, err := database.Exec(`INSERT INTO admins(github_id, role, active) VALUES (58, 'editor', 1)`); err != nil {
		t.Fatal(err)
	}
	admin, adminCSRF := issueSession(t, service, 413)
	editor, editorCSRF := issueSession(t, service, 58)
	mux := http.NewServeMux()
	service.Register(mux)
	mux.HandleFunc("POST /admin/protected", service.Require(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	started, resume := make(chan struct{}), make(chan struct{})
	body := &pausedForm{Reader: strings.NewReader(url.Values{"csrf": {editorCSRF}}.Encode()), started: started, resume: resume}
	draft := httptest.NewRequest(http.MethodPost, testOrigin+"/admin/protected", body)
	draft.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	draft.AddCookie(editor)
	result := make(chan int, 1)
	go func() {
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, draft)
		result <- response.Code
	}()
	select {
	case <-started:
	case status := <-result:
		close(resume)
		t.Fatalf("request returned HTTP %d before reading the form", status)
	case <-time.After(5 * time.Second):
		close(resume)
		t.Fatal("request did not start reading the form")
	}
	revoked := request(mux, http.MethodPost, "/admin/acessos/58", testOrigin, url.Values{"csrf": {adminCSRF}, "revision": {"1"}, "role": {Editor}}, admin)
	close(resume)
	if revoked.Code != http.StatusSeeOther {
		t.Fatalf("revocation returned %d", revoked.Code)
	}
	if status := <-result; status != http.StatusForbidden {
		t.Fatalf("a submission read after revocation returned HTTP %d", status)
	}
}

func TestCSRFFromHeaderStillValidatesFormSize(t *testing.T) {
	service := authService(t, authDB(t))
	admin, csrf := issueSession(t, service, 413)
	protected := service.Require(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	r := httptest.NewRequest(http.MethodPost, testOrigin+"/admin/protected", strings.NewReader("field="+strings.Repeat("x", 256<<10)))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("X-CSRF-Token", csrf)
	r.AddCookie(admin)
	w := httptest.NewRecorder()
	protected.ServeHTTP(w, r)
	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized form returned HTTP %d", w.Code)
	}
}

func TestOAuthOriginAcceptsBrowserDefaultPortSerialization(t *testing.T) {
	service, err := New(t.Context(), authDB(t), &web.Site{BaseURL: testOrigin + ":443"}, Config{
		ClientID: "fixture", ClientSecret: "fixture-secret", BootstrapIDs: []int64{413},
	})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	service.Register(mux)
	start := request(mux, http.MethodPost, "/admin/oauth/start", testOrigin, nil)
	destination, err := url.Parse(start.Header().Get("Location"))
	if start.Code != http.StatusSeeOther || err != nil || destination.Query().Get("redirect_uri") != testOrigin+":443"+callbackPath {
		t.Fatalf("default port origin was rejected or redirect URI changed: HTTP %d, %v", start.Code, err)
	}
}

func TestAccessRosterFiltersAndPaginates(t *testing.T) {
	database := authDB(t)
	service := authService(t, database)
	for i := range accessPageSize + 1 {
		if _, err := database.Exec(`INSERT INTO admins (github_id, role, active, login) VALUES (?, 'editor', 1, ?)`, 500+i, fmt.Sprintf("pessoa-teste-%d", i)); err != nil {
			t.Fatal(err)
		}
	}
	admin, csrf := issueSession(t, service, 413)
	mux := http.NewServeMux()
	service.Register(mux)
	first := request(mux, http.MethodGet, "/admin/acessos", "", nil, admin)
	if first.Code != http.StatusOK || !strings.Contains(first.Body.String(), "Próxima página") || strings.Contains(first.Body.String(), "@pessoa-teste-20") {
		t.Fatal("first roster page was not limited")
	}
	second := request(mux, http.MethodPost, "/admin/acessos/filtrar", testOrigin, url.Values{"csrf": {csrf}, "pagina": {"2"}}, admin)
	if second.Code != http.StatusOK || !strings.Contains(second.Body.String(), "@pessoa-teste-20") || !strings.Contains(second.Body.String(), "Página anterior") || strings.Contains(second.Body.String(), "@pessoa-teste-0") {
		t.Fatal("next page omitted the remaining accounts")
	}
	matching := request(mux, http.MethodPost, "/admin/acessos/filtrar", testOrigin, url.Values{"csrf": {csrf}, "busca": {"PESSOA-TESTE-1"}, "estado": {"ativo"}}, admin)
	if matching.Code != http.StatusOK || !strings.Contains(matching.Body.String(), "@pessoa-teste-1") || strings.Contains(matching.Body.String(), "@pessoa-teste-0") {
		t.Fatal("filter did not constrain the roster")
	}
	editor, editorCSRF := issueSession(t, service, 500)
	denied := request(mux, http.MethodPost, "/admin/acessos/filtrar", testOrigin, url.Values{"csrf": {editorCSRF}, "busca": {"pessoa-teste-1"}}, editor)
	if denied.Code != http.StatusForbidden || strings.Contains(denied.Body.String(), "@pessoa-teste-1") {
		t.Fatal("an editor could inspect the filtered roster")
	}
}

func TestConcurrentEditsCannotOverwriteNewerAccess(t *testing.T) {
	database := authDB(t)
	service := authService(t, database)
	if _, err := database.Exec(`INSERT INTO admins(github_id, role, active) VALUES (58, 'organizer', 1)`); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	service.Register(mux)
	admin, csrf := issueSession(t, service, 413)
	organizer, _ := issueSession(t, service, 58)
	replies := make(chan int, 2)
	for _, role := range []string{Admin, Editor} {
		go func() {
			form := url.Values{"csrf": {csrf}, "revision": {"1"}, "role": {role}, "active": {"1"}}
			replies <- request(mux, http.MethodPost, "/admin/acessos/58", testOrigin, form, admin).Code
		}()
	}
	a, b := <-replies, <-replies
	if min(a, b) != http.StatusSeeOther || max(a, b) != http.StatusConflict {
		t.Fatalf("concurrent updates returned HTTP %d and %d", a, b)
	}
	if _, err := service.authenticate(t.Context(), organizer.Value); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("organizer's session survived the role change: %v", err)
	}
}
