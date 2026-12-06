package analytics

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"
	"time"

	migrations "cricidev/site/db"
	_ "modernc.org/sqlite"
)

func TestAnalyticsDeliveryKeepsLatestStateAndDropsPrivateFields(t *testing.T) {
	ctx := context.Background()
	store := newSequenceStore(t)
	now := time.Now().UTC()
	view := Event{ID: "view-1", SessionID: "browser-1", Type: EventPageview, Path: "/eventos/exemplo?telefone=privado", Sequence: 2}
	end := Event{ID: "end-1", SessionID: view.SessionID, Type: EventSessionEnd, Path: view.Path, Sequence: 3, DurationMS: 1000}
	resume := Event{ID: "resume-1", SessionID: view.SessionID, Type: EventHeartbeat, Path: "/galeria", Sequence: 4, DurationMS: 1000}
	click := Event{ID: "click-1", SessionID: view.SessionID, Type: EventClick, Path: view.Path, Sequence: 5, Target: "cta_join_marker",
		Label: "nome do visitante", Referrer: "https://example.test/?contato=privado", Metadata: []byte(`{"mensagem":"privada"}`)}
	for _, event := range []Event{view, resume, end} {
		if err := store.Ingest(ctx, event, now); err != nil {
			t.Fatal(err)
		}
	}
	var endedAt sql.NullString
	var duration, sequence int64
	if err := store.DB().QueryRow(`SELECT ended_at, duration_ms, sequence FROM sessions`).Scan(&endedAt, &duration, &sequence); err != nil {
		t.Fatal(err)
	}
	if endedAt.Valid || duration != 1000 || sequence != 4 {
		t.Fatalf("late end overwrote session state: %v, %d, %d", endedAt, duration, sequence)
	}
	for _, event := range []Event{click, click} {
		if err := store.Ingest(ctx, event, now); err != nil {
			t.Fatal(err)
		}
	}
	duplicate := click
	duplicate.SessionID = "another-browser"
	if err := store.Ingest(ctx, duplicate, now); err != nil {
		t.Fatal(err)
	}
	private := Event{SessionID: view.SessionID, Type: EventPageview, Path: "/conduta/denunciar"}
	if err := store.Ingest(ctx, private, now); !errors.Is(err, ErrUntrackedPath) {
		t.Fatalf("expected untracked path, got %v", err)
	}
	var sessions, events int64
	if err := store.DB().QueryRow(`SELECT (SELECT COUNT(*) FROM sessions), (SELECT COUNT(*) FROM events)`).Scan(&sessions, &events); err != nil {
		t.Fatal(err)
	}
	if sessions != 1 || events != 4 {
		t.Fatalf("want 1 session, 4 unique events, got %d sessions, %d events", sessions, events)
	}
	var route, target string
	var label, referrer, metadata sql.NullString
	if err := store.DB().QueryRow(`SELECT path, target, label, referrer, metadata_json FROM events WHERE id = ?`, click.ID).
		Scan(&route, &target, &label, &referrer, &metadata); err != nil {
		t.Fatal(err)
	}
	if route != "/eventos/:evento" || target != WhatsApp || label.Valid || referrer.Valid || metadata.Valid {
		t.Fatalf("unexpected stored event: %s, %s, %v, %v, %v", route, target, label, referrer, metadata)
	}
	summary, err := store.Summary(ctx, now.Add(-time.Hour))
	if err != nil || summary.Sessions != 1 || summary.Pageviews != 1 || summary.WhatsAppClicks != 1 ||
		len(summary.Pages) != 1 || summary.Pages[0] != (PageCount{Path: "/eventos/:evento", Views: 1}) {
		t.Fatalf("unexpected summary: %+v, %v", summary, err)
	}
}

func TestAnalyticsRetentionKeepsActiveSessionsAndSummarizesLegacyPaths(t *testing.T) {
	ctx := context.Background()
	store := newSequenceStore(t)
	now := time.Now().UTC()
	old, recent := now.Add(-72*time.Hour), now.Add(-time.Hour)
	for _, id := range []string{"expired", "active"} {
		if err := store.Ingest(ctx, Event{Type: EventPageview, SessionID: id, Path: "/projetos"}, old); err != nil {
			t.Fatal(err)
		}
	}
	stamp := recent.Format(time.RFC3339Nano)
	if _, err := store.DB().Exec(`UPDATE sessions SET last_seen_at = ? WHERE id = 'active'`, stamp); err != nil {
		t.Fatal(err)
	}
	if _, err := store.DB().Exec(`INSERT INTO events (id, type, session_id, path, target, created_at) VALUES
		('legacy-view', 'pageview', 'active', '/?private=1', NULL, ?),
		('legacy-click', 'click', 'active', '/?private=1', 'cta_join_hero', ?)`, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	deleted, err := store.Purge(ctx, now.Add(-48*time.Hour))
	if err != nil || deleted != 2 {
		t.Fatalf("want 2 expired events, got %d, %v", deleted, err)
	}
	var remaining string
	if err := store.DB().QueryRow(`SELECT id FROM sessions`).Scan(&remaining); err != nil || remaining != "active" {
		t.Fatalf("want active session, got %q (%v)", remaining, err)
	}
	summary, err := store.Summary(ctx, now.Add(-48*time.Hour))
	if err != nil || summary.Sessions != 1 || summary.Pageviews != 1 || summary.WhatsAppClicks != 1 ||
		len(summary.Pages) != 1 || summary.Pages[0].Path != "/" {
		t.Fatalf("unexpected legacy summary: %+v, %v", summary, err)
	}
}

func TestLegacyMigrationMinimizesPrivateFieldsAndKeepsCounts(t *testing.T) {
	ctx := t.Context()
	conn, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetMaxOpenConns(1)
	if err := migrations.ApplyLegacy(ctx, conn); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, `
		INSERT INTO sessions(id, path, referrer, user_agent, started_at, last_seen_at)
		VALUES ('legacy', '/?contato=privado', 'https://example.test/?email=privado', 'Navegador legado',
		        '2026-12-01T12:00:00Z', '2026-12-01T12:00:01Z');
		INSERT INTO events(id, type, session_id, path, target, label, referrer, metadata_json, created_at) VALUES
		('view', 'pageview', 'legacy', '/?email=privado', NULL, 'Marcador privado', 'https://example.test/',
		 '{"contato":"privado"}', '2026-12-01T12:00:01Z'),
		('catalog', 'pageview', 'legacy', '/eventos/palestra-sintetica/#sigilo?ignorar=1', NULL, NULL, NULL, NULL, '2026-12-01T12:00:01Z'),
		('submit', 'pageview', 'legacy', '/eventos/sugerir/?contato=privado', NULL, NULL, NULL, NULL, '2026-12-01T12:00:01Z'),
		('click', 'click', 'legacy', '/?contato=privado', 'cta_join_hero', 'Mensagem privada',
		 'https://example.test/', '{"sigilo":true}', '2026-12-01T12:00:01Z');
	`); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := migrations.Apply(ctx, conn); err != nil {
			t.Fatal(err)
		}
	}
	var privateEvents, privateSessions, eventCount, normalizedRoutes int
	if err := conn.QueryRowContext(ctx, `SELECT
		(SELECT count(*) FROM events WHERE label IS NOT NULL OR referrer IS NOT NULL OR metadata_json IS NOT NULL),
		(SELECT count(*) FROM sessions WHERE id = 'legacy' AND (path <> '/' OR referrer IS NOT NULL OR user_agent IS NOT NULL)),
		(SELECT count(*) FROM events WHERE session_id = 'legacy' AND created_at = '2026-12-01T12:00:01Z'),
		(SELECT count(*) FROM events WHERE (id = 'view' AND path = '/')
			OR (id = 'catalog' AND path = '/eventos/:evento') OR (id = 'submit' AND path = '')
			OR (id = 'click' AND path = '/' AND target = 'whatsapp'))`).
		Scan(&privateEvents, &privateSessions, &eventCount, &normalizedRoutes); err != nil {
		t.Fatal(err)
	}
	if privateEvents != 0 || privateSessions != 0 || eventCount != 4 || normalizedRoutes != 4 {
		t.Fatalf("migration: %d private events, %d private sessions, %d retained events, %d normalized routes",
			privateEvents, privateSessions, eventCount, normalizedRoutes)
	}
	summary, err := NewStore(conn).Summary(ctx, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))
	if err != nil || summary.Sessions != 1 || summary.Pageviews != 2 || summary.WhatsAppClicks != 1 {
		t.Fatalf("legacy metrics after migration = %+v, %v", summary, err)
	}
}

func newSequenceStore(t *testing.T) *Store {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`PRAGMA foreign_keys = ON`); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"../../db/schema.sql", "../../db/migrations/008_analytics_sequence.sql"} {
		schema, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(string(schema)); err != nil {
			t.Fatal(err)
		}
	}
	return NewStore(db)
}
