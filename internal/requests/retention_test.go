package requests

import (
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"cricidev/site/internal/auth"
	"cricidev/site/internal/content"
	"cricidev/site/internal/web"
)

func TestRetentionExpiresEachClassAndKeepsHeldAndPublicRecords(t *testing.T) {
	store, ctx := fixture(t)
	now := time.Now().UTC().Truncate(time.Second)
	old := now.AddDate(0, 0, -10)
	recent := now.AddDate(0, 0, -1)
	admin := auth.User{ID: 1, Role: auth.Admin}
	for _, category := range []string{"analytics", "editorial_revisions", "administrative_audit", "admin_access_requests", "notifications"} {
		previous, err := store.RetentionDays(ctx, category)
		if err != nil {
			t.Fatal(err)
		}
		if err := store.setRetention(ctx, admin, category, previous, 3); err != nil {
			t.Fatal(err)
		}
		if err := store.setRetention(ctx, admin, category, previous, 6); !errors.Is(err, ErrStale) {
			t.Fatalf("stale policy update for %s = %v", category, err)
		}
	}
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := store.db.ExecContext(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	held, pending, recentRequest := submit(t, store, ctx, Talk), submit(t, store, ctx, Talk), submit(t, store, ctx, Event)
	exec(`UPDATE admin_requests SET hold_until = ?, hold_reason = 'Revisão interna' WHERE id = ?`, now.Add(time.Hour).Unix(), held)
	exec(`UPDATE admin_requests SET hold_until = ?, hold_reason = 'Em avaliação anterior' WHERE id = ?`, old.Unix(), pending)
	exec(`UPDATE request_notifications SET created_at = ? WHERE request_id IN (?, ?)`, old.Unix(), held, pending)
	exec(`UPDATE email_outbox SET queued_at = ? WHERE request_id IN (?, ?)`, old.Unix(), held, pending)
	exec(`UPDATE email_outbox SET sent_at = ? WHERE request_id = ? AND recipient_id = 1`, old.Unix(), pending)
	exec(`UPDATE email_outbox SET failed_at = ? WHERE request_id = ? AND recipient_id = 2`, old.Unix(), pending)
	exec(`INSERT INTO admin_access_audit (github_id, action, role, active, restricted, created_at)
		VALUES (1, 'update', 'admin', 1, 0, ?)`, old.Unix())
	exec(`INSERT INTO admin_access_requests (github_id, login, requested_at)
		VALUES (41, 'pedido-antigo', ?), (42, 'pedido-recente', ?)`, old.Unix(), recent.Unix())
	exec(`INSERT INTO sessions (id, path, started_at, last_seen_at) VALUES
		('old', '/', ?, ?), ('recent', '/', ?, ?)`, old.Format(time.RFC3339), old.Format(time.RFC3339), recent.Format(time.RFC3339), recent.Format(time.RFC3339))
	exec(`INSERT INTO events (id, type, session_id, path, created_at) VALUES
		('old', 'pageview', 'old', '/', ?), ('recent', 'pageview', 'recent', '/', ?)`, old.Format(time.RFC3339), recent.Format(time.RFC3339))
	exec(`INSERT INTO content_documents(id, kind, slug) VALUES (10, 'event', 'encontro')`)
	exec(`INSERT INTO content_revisions(id, document_id, title, state, author_id, created_at, restored_from_id)
		VALUES (10, 10, 'Publicação histórica', 'published', 1, ?, NULL),
		       (11, 10, 'Título privado descartado', 'draft', 1, ?, NULL),
		       (12, 10, 'Rascunho atual', 'draft', 1, ?, 11)`, old.Format(time.RFC3339), old.Format(time.RFC3339), recent.Format(time.RFC3339))
	exec(`UPDATE content_documents SET current_revision_id = 12, public_revision_id = 10 WHERE id = 10`)
	exec(`INSERT INTO content_audit(document_id, revision_id, action, reason, actor_id, created_at)
		VALUES (10, 10, 'publish', 'Motivo antigo privado', 1, ?),
		       (10, 11, 'return', 'Texto descartado', 1, ?)`, old.Format(time.RFC3339), old.Format(time.RFC3339))
	if count, err := store.Purge(ctx, now); err != nil || count != 0 {
		t.Fatalf("scheduled retention = %d, %v", count, err)
	}
	for _, check := range []struct {
		query string
		args  []any
		count int
	}{
		{`SELECT count(*) FROM admin_requests`, nil, 3},
		{`SELECT count(*) FROM admin_requests WHERE id = ? AND hold_until IS NULL AND hold_reason = ''`, []any{pending}, 1},
		{`SELECT count(*) FROM request_notifications WHERE request_id = ?`, []any{pending}, 0},
		{`SELECT count(*) FROM email_outbox WHERE request_id = ?`, []any{pending}, 0},
		{`SELECT count(DISTINCT request_id) FROM request_notifications WHERE request_id IN (?, ?)`, []any{held, recentRequest}, 2},
		{`SELECT count(DISTINCT request_id) FROM email_outbox WHERE request_id IN (?, ?)`, []any{held, recentRequest}, 2},
		{`SELECT count(*) FROM admin_access_audit`, nil, 0},
		{`SELECT count(*) FROM admin_access_requests WHERE github_id = 41`, nil, 0},
		{`SELECT count(*) FROM admin_access_requests WHERE github_id = 42`, nil, 1},
		{`SELECT count(*) FROM sessions WHERE id = 'recent'`, nil, 1},
		{`SELECT count(*) FROM sessions WHERE id = 'old'`, nil, 0},
		{`SELECT count(*) FROM events WHERE id = 'old'`, nil, 0},
		{`SELECT count(*) FROM content_revisions WHERE id = 11`, nil, 0},
		{`SELECT count(*) FROM content_revisions WHERE id = 12 AND restored_from_id IS NULL`, nil, 1},
		{`SELECT count(*) FROM content_audit WHERE revision_id = 10 AND actor_id = 0 AND reason = ''`, nil, 1},
		{`SELECT count(*) FROM retention_revision_erasure WHERE revision_id = 11`, nil, 1},
		{`SELECT count(*) FROM retention_cutoffs`, nil, 2},
	} {
		var count int
		if err := store.db.QueryRowContext(ctx, check.query, check.args...).Scan(&count); err != nil || count != check.count {
			t.Errorf("%s = %d; want %d, err %v", check.query, count, check.count, err)
		}
	}
	public, err := content.New(store.db, nil).Public(ctx, "event", "encontro")
	if err != nil || public.Title != "Publicação histórica" {
		t.Fatalf("historical record = %+v, %v", public, err)
	}
}

func TestReapplyRetentionRemovesExpiredRevisionReferencedByOldBackup(t *testing.T) {
	store, ctx := fixture(t)
	if _, err := store.db.ExecContext(ctx, `
		INSERT INTO content_documents(id, kind, slug) VALUES (20, 'news', 'antiga');
		INSERT INTO content_revisions(id, document_id, title, state, created_at)
		VALUES (20, 20, 'Foto com autorização anterior', 'published', '2025-12-01T12:10:00Z');
		UPDATE content_documents SET current_revision_id = 20, public_revision_id = 20 WHERE id = 20;
		INSERT INTO retention_revision_erasure VALUES (20, '2025-12-01T12:10:00Z', unixepoch());
	`); err != nil {
		t.Fatal(err)
	}
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if err := ReapplyRetention(ctx, tx); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if _, err := content.New(store.db, nil).Public(ctx, "news", "antiga"); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("expired public snapshot restored, err=%v", err)
	}
	var count int
	if err := store.db.QueryRowContext(ctx, `SELECT count(*) FROM content_revisions WHERE id = 20`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("expired payload still persisted = %d, %v", count, err)
	}
}

func TestAuthenticatedRequestSearchAndErasureRespectScope(t *testing.T) {
	store, ctx := fixture(t)
	ordinary, sensitive := submit(t, store, ctx, Event), submit(t, store, ctx, Conduct)
	if _, err := store.db.ExecContext(ctx, `UPDATE admin_requests SET status = 'closed', closed_at = unixepoch() WHERE id = ?`, sensitive); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.ExecContext(ctx, `UPDATE admin_requests SET assignee_id = 3 WHERE id = ?`, ordinary); err != nil {
		t.Fatal(err)
	}
	site := &web.Site{BaseURL: "http://localhost:8080"}
	gate, err := auth.New(ctx, store.db, site, auth.Config{ClientID: "local-tests", ClientSecret: "synthetic-only"})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	Register(mux, store, content.New(store.db, nil), gate, site)
	csrf := base64.RawURLEncoding.EncodeToString(make([]byte, 32))
	cookies := map[int64]*http.Cookie{}
	for _, actor := range []int64{1, 3, 4} {
		seed := make([]byte, 32)
		seed[0] = byte(actor)
		token := base64.RawURLEncoding.EncodeToString(seed)
		digest := sha256.Sum256([]byte(token))
		if _, err := store.db.ExecContext(ctx, `INSERT INTO sessions_admin(token_hash, github_id, csrf, expires_at, idle_until)
			VALUES (?, ?, ?, unixepoch() + 3600, unixepoch() + 3600)`, digest[:], actor, csrf); err != nil {
			t.Fatal(err)
		}
		cookies[actor] = &http.Cookie{Name: "cricidev_admin_session", Value: token}
	}
	request := func(actor int64, route string, fields url.Values) *httptest.ResponseRecorder {
		t.Helper()
		method := http.MethodGet
		if fields != nil {
			method = http.MethodPost
		}
		req := httptest.NewRequest(method, site.BaseURL+route, strings.NewReader(fields.Encode()))
		req.AddCookie(cookies[actor])
		if method == http.MethodPost {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			req.Header.Set("Origin", site.BaseURL)
		}
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, req)
		return response
	}
	search := url.Values{"busca": {"Assunto privado"}, "csrf": {csrf}}
	admin := request(1, queuePath, search)
	editor := request(3, queuePath, search)
	designated := request(4, queuePath, search)
	ordinaryLink := `href="` + requestLink(queuePath, ordinary) + `"`
	sensitiveLink := `href="` + requestLink(queuePath, sensitive) + `"`
	if admin.Code != 200 || !strings.Contains(admin.Body.String(), ordinaryLink) || strings.Contains(admin.Body.String(), sensitiveLink) {
		t.Fatalf("unrestricted admin search showed incorrect scope, HTTP %d", admin.Code)
	}
	if editor.Code != 200 || strings.Contains(editor.Body.String(), ordinaryLink) || strings.Contains(editor.Body.String(), sensitiveLink) {
		t.Fatalf("editor search disclosed private subject, HTTP %d", editor.Code)
	}
	if designated.Code != 200 || !strings.Contains(designated.Body.String(), sensitiveLink) ||
		!strings.Contains(designated.Header().Get("Cache-Control"), "no-store") {
		t.Fatalf("designated search does not provide scoped non-cacheable lookup, HTTP %d", designated.Code)
	}
	path := requestLink(queuePath, sensitive)
	erase := url.Values{"action": {"erase"}, "version": {"1"}, "csrf": {csrf}, "confirm": {"yes"}}
	if response := request(1, path, erase); response.Code != http.StatusNotFound {
		t.Fatalf("unrestricted admin erasure HTTP %d", response.Code)
	}
	erase.Del("csrf")
	if response := request(4, path, erase); response.Code != http.StatusForbidden {
		t.Fatalf("erasure without CSRF HTTP %d", response.Code)
	}
	erase.Set("csrf", csrf)
	erase.Del("confirm")
	if response := request(4, path, erase); response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unconfirmed erasure HTTP %d", response.Code)
	}
	erase.Set("confirm", "yes")
	if _, err := store.db.ExecContext(ctx, `UPDATE admin_requests SET hold_until = unixepoch() + 60 WHERE id = ?`, sensitive); err != nil {
		t.Fatal(err)
	}
	if response := request(4, path, erase); response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("erasure during an active hold HTTP %d", response.Code)
	}
	if _, err := store.db.ExecContext(ctx, `UPDATE admin_requests SET hold_until = NULL WHERE id = ?`, sensitive); err != nil {
		t.Fatal(err)
	}
	if response := request(4, path, erase); response.Code != http.StatusSeeOther {
		t.Fatalf("permitted erasure HTTP %d", response.Code)
	}
	if response := request(4, path, nil); response.Code != http.StatusNotFound {
		t.Fatalf("erased request returned HTTP %d", response.Code)
	}
	var markers, deliveries int
	if err := store.db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM request_erasure_log),
		(SELECT count(*) FROM email_outbox WHERE request_id = ?)`, sensitive).Scan(&markers, &deliveries); err != nil || markers != 1 || deliveries != 0 {
		t.Fatalf("erased request markers=%d deliveries=%d: %v", markers, deliveries, err)
	}
}
