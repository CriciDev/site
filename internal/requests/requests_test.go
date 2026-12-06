package requests

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"cricidev/site/db"
	"cricidev/site/internal/auth"
	"cricidev/site/internal/content"
	"cricidev/site/internal/web"
	_ "modernc.org/sqlite"
)

func fixture(t *testing.T) (*Store, context.Context) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)
	conn, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { conn.Close() })

	schema, err := os.ReadFile("../../db/schema.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, `PRAGMA foreign_keys=ON;`+string(schema)); err != nil {
		t.Fatal(err)
	}
	if err := db.Apply(ctx, conn); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, `INSERT INTO admins(github_id, login, role, active, restricted, notification_email) VALUES
		(1, 'admin', 'admin', 1, 0, 'admin@example.test'),
		(2, 'organizer', 'organizer', 1, 0, 'organizer@example.test'),
		(3, 'editor', 'editor', 1, 0, 'editor@example.test'),
		(4, 'first', 'admin', 1, 1, 'first@example.test'),
		(5, 'second', 'admin', 1, 1, 'second@example.test')`); err != nil {
		t.Fatal(err)
	}
	return New(conn), ctx
}

func submit(t *testing.T, s *Store, ctx context.Context, kind string) int64 {
	t.Helper()
	id, err := s.Submit(ctx, Submission{Type: kind, Origin: Web, Title: "Assunto privado", Name: "Nome privado",
		Contact: "privado@example.test", Description: "Detalhes privados"})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func requestFor(t *testing.T, s *Store, ctx context.Context, user auth.User, id int64) Request {
	t.Helper()
	request, err := s.Get(ctx, user, id)
	if err != nil {
		t.Fatal(err)
	}
	return request
}

func TestPrivacyFiltersCountsEditorAndOutbox(t *testing.T) {
	store, ctx := fixture(t)
	ordinary := submit(t, store, ctx, Event)
	sensitive := submit(t, store, ctx, Conduct)
	admin := auth.User{ID: 1, Role: auth.Admin}
	organizer := auth.User{ID: 2, Role: auth.Organizer}
	editor := auth.User{ID: 3, Role: auth.Editor}
	first := auth.User{ID: 4, Role: auth.Admin, Restricted: true}
	second := auth.User{ID: 5, Role: auth.Admin, Restricted: true}

	for _, actor := range []auth.User{admin, organizer, editor} {
		if _, err := store.Get(ctx, actor, sensitive); !errors.Is(err, sql.ErrNoRows) {
			t.Fatalf("user %d must not read restricted submission, got %v", actor.ID, err)
		}
		readable, _, err := store.list(ctx, actor, filter{Kind: Conduct, Page: 1})
		if err != nil || len(readable) != 0 {
			t.Fatalf("user %d restricted list: %v, %v", actor.ID, len(readable), err)
		}
	}
	if count, err := store.Unread(ctx, admin); err != nil || count != 1 {
		t.Fatalf("unrestricted admin unread = %d, %v", count, err)
	}
	if count, err := store.Count(ctx, first); err != nil || count != 2 {
		t.Fatalf("designated admin count = %d, %v", count, err)
	}
	var recipients int
	if err := store.db.QueryRowContext(ctx, `SELECT count(*) FROM email_outbox WHERE request_id = ?
		AND recipient_id IN (4, 5)`, sensitive).Scan(&recipients); err != nil || recipients != 2 {
		t.Fatalf("restricted outbox, designated recipients = %d, %v", recipients, err)
	}
	if err := store.db.QueryRowContext(ctx, `SELECT count(*) FROM email_outbox WHERE request_id = ?
		AND recipient_id NOT IN (4, 5)`, sensitive).Scan(&recipients); err != nil || recipients != 0 {
		t.Fatalf("restricted outbox leaked to staff = %d, %v", recipients, err)
	}
	if err := store.moderate(ctx, first, sensitive, 1, func(tx *sql.Tx, actor auth.User, request Request) error {
		return saveRouting(ctx, tx, actor, request, review, "urgent", second.ID)
	}); err != nil {
		t.Fatal(err)
	}
	if allowed, err := store.RecipientAllowed(ctx, sensitive, first.ID); err != nil || allowed {
		t.Fatalf("assignment failed to restrict notification delivery: %t, %v", allowed, err)
	}
	if err := store.moderate(ctx, second, sensitive, 2, func(tx *sql.Tx, actor auth.User, request Request) error {
		return recordConflict(ctx, tx, actor, request, second.ID)
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Get(ctx, second, sensitive); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("conflicted user retained access: %v", err)
	}
	if request := requestFor(t, store, ctx, first, sensitive); request.AssigneeID != 0 {
		t.Fatalf("conflicted assignee left in place: %v", request.AssigneeID)
	}

	if err := store.moderate(ctx, organizer, ordinary, 1, func(tx *sql.Tx, actor auth.User, request Request) error {
		return saveRouting(ctx, tx, actor, request, review, "normal", editor.ID)
	}); err != nil {
		t.Fatal(err)
	}
	request := requestFor(t, store, ctx, editor, ordinary)
	if request.Contact != "" || request.Name != "" || request.Title != "" || request.Description != "" {
		t.Fatal("an assigned editor received private form fields")
	}
	if err := store.markRead(ctx, editor, ordinary); err != nil {
		t.Fatal(err)
	}
	if count, err := store.Unread(ctx, editor); count != 0 || err != nil {
		t.Fatalf("editor unread after marking = %d, %v", count, err)
	}
	if err := store.moderate(ctx, editor, ordinary, request.Version, func(*sql.Tx, auth.User, Request) error {
		t.Error("editor reached a moderation action")
		return nil
	}); !errors.Is(err, ErrDenied) {
		t.Fatalf("editor moderation status = %v", err)
	}
}

func TestApprovedTalkCanCreateOnePrivateDraft(t *testing.T) {
	store, ctx := fixture(t)
	editorial := content.New(store.db, []content.Kind{{Key: Event, Label: "Evento"}})
	id := submit(t, store, ctx, Talk)
	organizer := auth.User{ID: 2, Role: auth.Organizer}
	link := func(tx *sql.Tx, actor auth.User, request Request) error {
		return linkContent(ctx, tx, actor, request, editorial, 0, "Encontro regional sobre Git")
	}
	if err := store.moderate(ctx, organizer, id, 1, link); actionStatus(err) != http.StatusUnprocessableEntity {
		t.Fatalf("unapproved link status = %v", err)
	}
	for _, status := range []string{review, approved} {
		version := requestFor(t, store, ctx, organizer, id).Version
		if err := store.moderate(ctx, organizer, id, version, func(tx *sql.Tx, actor auth.User, request Request) error {
			return saveRouting(ctx, tx, actor, request, status, "normal", 0)
		}); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.moderate(ctx, organizer, id, 2, link); !errors.Is(err, ErrStale) {
		t.Fatalf("stale link status = %v", err)
	}
	if err := store.moderate(ctx, organizer, id, 3, link); err != nil {
		t.Fatal(err)
	}
	request := requestFor(t, store, ctx, organizer, id)
	if request.LinkedID == 0 || request.LinkedKind != Event {
		t.Fatalf("linked reference = %d / %s", request.LinkedID, request.LinkedKind)
	}
	var title, fields string
	if err := store.db.QueryRowContext(ctx, `SELECT v.title, v.fields_json FROM content_documents d
		JOIN content_revisions v ON v.id = d.current_revision_id WHERE d.id = ?`, request.LinkedID).Scan(&title, &fields); err != nil {
		t.Fatal(err)
	}
	if title != "Encontro regional sobre Git" || fields != "{}" {
		t.Fatalf("draft contains copied intake fields: %q, %q", title, fields)
	}
	if documents, err := editorial.ListPublic(ctx, Event); err != nil || len(documents) != 0 {
		t.Fatalf("draft exposed in public listing: %d, %v", len(documents), err)
	}
	if err := store.moderate(ctx, organizer, id, request.Version, link); actionStatus(err) != http.StatusUnprocessableEntity {
		t.Fatalf("duplicate link status = %v", err)
	}
}

func TestRestrictedAssignmentReturnsToEligibleTriageAfterAccessRevocation(t *testing.T) {
	store, ctx := fixture(t)
	id := submit(t, store, ctx, Conduct)
	if _, err := store.db.ExecContext(ctx, `INSERT INTO admins(github_id, login, role, active, restricted)
		VALUES (6, 'alternate', 'admin', 1, 1)`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.ExecContext(ctx, `UPDATE admin_requests SET assignee_id = 4 WHERE id = ?`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.ExecContext(ctx, `INSERT INTO request_conflicts(request_id, github_id) VALUES (?, 5)`, id); err != nil {
		t.Fatal(err)
	}
	alternate := auth.User{ID: 6, Role: auth.Admin, Restricted: true}
	if _, err := store.Get(ctx, alternate, id); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("alternate saw another administrator's assigned report: %v", err)
	}
	if _, err := store.db.ExecContext(ctx, `UPDATE admins SET restricted = 0 WHERE github_id = 4`); err != nil {
		t.Fatal(err)
	}
	for _, actor := range []int64{4, 5} {
		if _, err := store.Get(ctx, auth.User{ID: actor}, id); !errors.Is(err, sql.ErrNoRows) {
			t.Fatalf("user %d accessed restricted report after reassignment: %v", actor, err)
		}
	}
	request := requestFor(t, store, ctx, alternate, id)
	if request.AssigneeID != 0 || request.Version != 2 {
		t.Fatalf("request not returned to triage: assignee=%d version=%d", request.AssigneeID, request.Version)
	}
}

func TestRetentionCascadesAndHonorsHold(t *testing.T) {
	store, ctx := fixture(t)
	due, held, pending := submit(t, store, ctx, Event), submit(t, store, ctx, Event), submit(t, store, ctx, Talk)
	admin := auth.User{ID: 1, Role: auth.Admin}
	now := time.Now()
	if err := store.setRetention(ctx, admin, Event, 180, 30); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.ExecContext(ctx, `UPDATE admin_requests SET status='closed', closed_at = ? WHERE id IN (?, ?)`,
		now.AddDate(0, 0, -31).Unix(), due, held); err != nil {
		t.Fatal(err)
	}
	if err := store.moderate(ctx, admin, held, 1, func(tx *sql.Tx, actor auth.User, request Request) error {
		return setHold(ctx, tx, actor, request, 30, "Revisão em curso")
	}); err != nil {
		t.Fatal(err)
	}
	if count, err := store.Purge(ctx, now); err != nil || count != 1 {
		t.Fatalf("purged = %d, %v", count, err)
	}
	if _, err := store.Get(ctx, admin, due); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("expired submission survived: %v", err)
	}
	for _, id := range []int64{held, pending} {
		requestFor(t, store, ctx, admin, id)
	}
	var tombstones, deliveries int
	if err := store.db.QueryRowContext(ctx, `SELECT count(*) FROM request_erasure_log`).Scan(&tombstones); err != nil || tombstones != 1 {
		t.Fatalf("erasure tombstones = %d, %v", tombstones, err)
	}
	if err := store.db.QueryRowContext(ctx, `SELECT count(*) FROM email_outbox WHERE request_id = ?`, due).Scan(&deliveries); err != nil || deliveries != 0 {
		t.Fatalf("deliveries remaining after purge = %d, %v", deliveries, err)
	}
}

func TestHistoryPaginationPreservesAuthorizedEntries(t *testing.T) {
	store, ctx := fixture(t)
	id := submit(t, store, ctx, Privacy)
	if _, err := store.db.ExecContext(ctx, `WITH RECURSIVE entries(n) AS
		(VALUES (1) UNION ALL SELECT n + 1 FROM entries WHERE n < ?)
		INSERT INTO request_history(request_id, author_id, action, detail)
		SELECT ?, 4, 'Comentário interno', CAST(n AS TEXT) FROM entries`, pageSize+1, id); err != nil {
		t.Fatal(err)
	}
	designated := auth.User{ID: 4, Role: auth.Admin, Restricted: true}
	first, next, err := store.history(ctx, designated, id, 1)
	if err != nil || len(first) != pageSize || !next {
		t.Fatalf("first history page = %d, %t, %v", len(first), next, err)
	}
	last, next, err := store.history(ctx, designated, id, 2)
	if err != nil || len(last) != 1 || last[0].Detail != "1" || next {
		t.Fatalf("last history page = %v, %t, %v", last, next, err)
	}
	hidden, next, err := store.history(ctx, auth.User{ID: 1, Role: auth.Admin}, id, 2)
	if err != nil || len(hidden) != 0 || next {
		t.Fatalf("history page leaked to non-designated admin = %v, %t, %v", hidden, next, err)
	}
}

func TestPublicFormSSRAndPrivateConfirmation(t *testing.T) {
	store, ctx := fixture(t)
	site := &web.Site{BaseURL: "http://localhost:8080"}
	gate, err := auth.New(ctx, store.db, site, auth.Config{})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	Register(mux, store, content.New(store.db, nil), gate, site)
	get := httptest.NewRecorder()
	mux.ServeHTTP(get, httptest.NewRequest("GET", "/eventos/palestrar", nil))
	if get.Code != http.StatusOK || !strings.Contains(get.Body.String(), forms[1].PageTitle) {
		t.Fatalf("public form GET status = %d", get.Code)
	}
	if got := get.Header().Get("Referrer-Policy"); got != "same-origin" {
		t.Fatalf("public form must retain Origin on same-origin POST, got %q", got)
	}
	data := url.Values{"name": {"Ana"}, "contact": {"ana@example.test"}, "title": {"Git na prática"}, "description": {"Uma oficina comunitária."}}
	post := func(values url.Values, origin string) *httptest.ResponseRecorder {
		request := httptest.NewRequest("POST", "/eventos/palestrar", strings.NewReader(values.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		request.Header.Set("Origin", origin)
		recorder := httptest.NewRecorder()
		mux.ServeHTTP(recorder, request)
		return recorder
	}
	if response := post(data, "https://external.example.test"); response.Code != http.StatusForbidden {
		t.Fatalf("cross-origin form status = %d", response.Code)
	}
	data.Set("website", "automated")
	if response := post(data, site.BaseURL); response.Code != http.StatusSeeOther {
		t.Fatalf("honeypot form status = %d", response.Code)
	}
	data.Del("website")
	if response := post(url.Values{"name": {"Ana"}}, site.BaseURL); response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid form status = %d", response.Code)
	}
	success := post(data, site.BaseURL)
	if success.Code != http.StatusSeeOther || success.Header().Get("Location") != "/eventos/palestrar?enviado=1" {
		t.Fatalf("submission response = %d, %q", success.Code, success.Header().Get("Location"))
	}
	confirm := httptest.NewRecorder()
	mux.ServeHTTP(confirm, httptest.NewRequest("GET", success.Header().Get("Location"), nil))
	if !strings.Contains(confirm.Body.String(), "Ideia recebida!") || strings.Contains(confirm.Body.String(), data.Get("contact")) {
		t.Fatal("confirmation omitted success or disclosed contact information")
	}
	var persisted int
	if err := store.db.QueryRowContext(ctx, `SELECT count(*) FROM admin_requests WHERE type = 'talk'`).Scan(&persisted); err != nil || persisted != 1 {
		t.Fatalf("persisted talk proposals = %d, %v", persisted, err)
	}
	admin := httptest.NewRecorder()
	mux.ServeHTTP(admin, httptest.NewRequest("GET", queuePath, nil))
	if admin.Code != http.StatusSeeOther || !strings.HasPrefix(admin.Header().Get("Location"), "/admin/login") {
		t.Fatalf("unauthenticated queue response = %d, %q", admin.Code, admin.Header().Get("Location"))
	}
}

func TestSubmissionRateUsesBoundedWindows(t *testing.T) {
	now := time.Unix(3000, 0)
	var limit submissionLimit
	for range 24 {
		if !limit.allow("192.0.2.1", now) {
			t.Fatal("burst denied before per-client limit")
		}
	}
	if limit.allow("192.0.2.1", now) || !limit.allow("192.0.2.2", now) {
		t.Fatal("per-client limit did not isolate clients")
	}
	if !limit.allow("192.0.2.1", now.Add(5*time.Minute)) {
		t.Fatal("next rate-limit window did not reset")
	}
}
