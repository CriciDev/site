package operations

import (
	"database/sql"
	"slices"
	"testing"
	"time"

	"cricidev/site/db"
	_ "modernc.org/sqlite"
)

func TestOperationalAlerts(t *testing.T) {
	ctx := t.Context()
	conn, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	conn.SetMaxOpenConns(1)
	if err := db.ApplyLegacy(ctx, conn); err != nil {
		t.Fatal(err)
	}
	if err := db.Apply(ctx, conn); err != nil {
		t.Fatal(err)
	}
	if err := CheckIntegrity(ctx, conn); err != nil {
		t.Fatal(err)
	}
	first := time.Date(2026, 12, 5, 3, 0, 0, 0, time.UTC)
	set := func(task string, at time.Time, failed bool) {
		t.Helper()
		if err := Record(ctx, conn, task, at, failed); err != nil {
			t.Fatal(err)
		}
	}
	check := func(at time.Time, want ...string) {
		t.Helper()
		alerts, err := Alerts(ctx, conn, true, at)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, alert := range alerts {
			names = append(names, alert.Title)
		}
		if !slices.Equal(names, want) {
			t.Fatalf("alertas = %q, esperados %q", names, want)
		}
	}
	set("backup", first, false)
	set("smtp", first, true)
	check(first)
	set("smtp", first.Add(time.Hour), true)
	set("smtp", first.Add(2*time.Hour), true)
	set("storage", first, true)
	set("github", first, true)
	set("retention", first, true)
	set("integrity", first, true)
	check(first.Add(27*time.Hour), "Armazenamento de mídia", "Integridade do SQLite", "Retenção de dados", "Relay SMTP", "Atualização do GitHub", "Backup atrasado")
	for _, task := range []string{"smtp", "storage", "github", "retention", "integrity"} {
		set(task, first.Add(28*time.Hour), false)
	}
	backupSQL := `INSERT INTO backup_runs(slot, state, started_at, finished_at, retry_at, attempts, archive)
		VALUES ('test', ?, ?, ?, 0, 1, '') ON CONFLICT(slot) DO UPDATE SET state = excluded.state`
	if _, err := conn.ExecContext(ctx, backupSQL, "error", first.Unix(), first.Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	check(first.Add(5*time.Hour), "Backup")
	if _, err := conn.ExecContext(ctx, backupSQL, "verified", first.Unix(), first.Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	check(first.Add(5 * time.Hour))
	set("backup", first.Add(5*time.Hour), true)
	check(first.Add(5*time.Hour), "Backup")
}
