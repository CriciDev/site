package operations

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

type Alert struct {
	Title   string
	Message string
}

// Record keeps only a service-level signal. Operational alerts never disclose a request or an address.
func Record(ctx context.Context, db *sql.DB, task string, checked time.Time, failed bool) error {
	_, err := db.ExecContext(ctx, `INSERT INTO operational_checks(task, first_checked_at, checked_at, consecutive_failures)
		VALUES (?, ?, ?, ?) ON CONFLICT(task) DO UPDATE SET checked_at = excluded.checked_at,
		consecutive_failures = CASE WHEN excluded.consecutive_failures = 0 THEN 0
			ELSE operational_checks.consecutive_failures + 1 END`, task, checked.Unix(), checked.Unix(), failed)
	return err
}

func Alerts(ctx context.Context, db *sql.DB, backupEnabled bool, now time.Time) ([]Alert, error) {
	rows, err := db.QueryContext(ctx, `SELECT task, consecutive_failures FROM operational_checks WHERE consecutive_failures > 0`)
	if err != nil {
		return nil, err
	}
	failures := make(map[string]int)
	for rows.Next() {
		var task string
		var count int
		if err := rows.Scan(&task, &count); err != nil {
			rows.Close()
			return nil, err
		}
		failures[task] = count
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	checks := []struct {
		task      string
		threshold int
		alert     Alert
	}{
		{"storage", 1, Alert{"Armazenamento de mídia", "A última verificação de leitura, escrita ou limpeza falhou. Confira o volume e o armazenamento de objetos."}},
		{"integrity", 1, Alert{"Integridade do SQLite", "A última verificação de integridade falhou. Preserve o estado atual e consulte o procedimento de recuperação."}},
		{"retention", 1, Alert{"Retenção de dados", "O último ciclo de retenção falhou. Confira o armazenamento e as políticas antes de confirmar o descarte."}},
		{"smtp", 2, Alert{"Relay SMTP", "As últimas verificações do relay falharam. Confira a configuração, o TLS e a autenticação."}},
		{"github", 1, Alert{"Atualização do GitHub", "O cache de repositórios oficiais apresenta falhas persistentes. Os dados disponíveis continuam com a data da última atualização."}},
	}
	var alerts []Alert
	for _, check := range checks {
		if failures[check.task] >= check.threshold {
			alerts = append(alerts, check.alert)
		}
	}
	if !backupEnabled {
		return alerts, nil
	}
	alert, err := backupAlert(ctx, db, now, failures["backup"] > 0)
	if alert.Title != "" {
		alerts = append(alerts, alert)
	}
	return alerts, err
}

func backupAlert(ctx context.Context, db *sql.DB, now time.Time, probeFailed bool) (Alert, error) {
	var state string
	var startedAt int64
	var verifiedAt, firstCheckedAt int64
	if err := db.QueryRowContext(ctx, `SELECT
		coalesce((SELECT state FROM backup_runs ORDER BY started_at DESC, rowid DESC LIMIT 1), ''),
		coalesce((SELECT max(started_at) FROM backup_runs), 0),
		coalesce((SELECT max(finished_at) FROM backup_runs WHERE state = 'verified'), 0),
		coalesce((SELECT first_checked_at FROM operational_checks WHERE task = 'backup'), 0)`).
		Scan(&state, &startedAt, &verifiedAt, &firstCheckedAt); err != nil {
		return Alert{}, err
	}
	if probeFailed || state == "error" || state == "running" && startedAt <= now.Add(-4*time.Hour).Unix() {
		return Alert{"Backup", "A cópia externa ou a verificação do destino apresentou falha. Confira a última execução e o volume externo."}, nil
	}
	last := verifiedAt
	if last == 0 {
		last = firstCheckedAt
	}
	if last > 0 && last <= now.Add(-27*time.Hour).Unix() {
		return Alert{"Backup atrasado", "O ambiente passou mais de 27 horas sem confirmar uma nova cópia externa."}, nil
	}
	return Alert{}, nil
}

func CheckIntegrity(ctx context.Context, db *sql.DB) error {
	var check string
	if err := db.QueryRowContext(ctx, `PRAGMA quick_check(1)`).Scan(&check); err != nil {
		return err
	}
	if check != "ok" {
		return errors.New("integridade do SQLite")
	}
	if err := db.QueryRowContext(ctx, `SELECT 1 FROM pragma_foreign_key_check LIMIT 1`).Scan(new(int)); !errors.Is(err, sql.ErrNoRows) {
		return errors.Join(errors.New("integridade referencial do SQLite"), err)
	}
	return nil
}
