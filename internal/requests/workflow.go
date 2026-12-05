package requests

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"cricidev/site/internal/auth"
	"cricidev/site/internal/content"
)

type invalid string

func (err invalid) Error() string { return string(err) }

func (s *Store) moderate(ctx context.Context, user auth.User, id, version int64,
	action func(*sql.Tx, auth.User, Request) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	actor, err := activeUser(ctx, tx, user.ID)
	if err != nil {
		return err
	}
	request, err := get(ctx, tx, actor.ID, id)
	if err != nil {
		return err
	}
	if !CanModerate(actor, request.Type) {
		return ErrDenied
	}
	if err := versionMatches(request, version); err != nil {
		return err
	}
	if err := action(tx, actor, request); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE admin_requests SET updated_at = unixepoch(), version = version + 1 WHERE id = ?`,
		id); err != nil {
		return err
	}
	return tx.Commit()
}

func saveRouting(ctx context.Context, tx *sql.Tx, actor auth.User, request Request,
	status, priority string, assigneeID int64) error {
	if label(nextStatuses(request.Status), status) == "" {
		return invalid("Escolha uma transição disponível para esta solicitação.")
	}
	if label(priorities, priority) == "" {
		return invalid("Escolha uma prioridade válida.")
	}
	if request.AssigneeID != assigneeID {
		if err := eligibleAssignee(ctx, tx, request, assigneeID); err != nil {
			return err
		}
	}

	_, err := tx.ExecContext(ctx, `UPDATE admin_requests SET status = ?, priority = ?, assignee_id = ?,
		closed_at = CASE WHEN ? IN ('closed', 'rejected') THEN COALESCE(closed_at, unixepoch()) END WHERE id = ?`,
		status, priority, nullableID(assigneeID), status, request.ID)
	if err != nil {
		return err
	}
	if request.Status != status {
		info := label(statuses, request.Status) + " → " + label(statuses, status)
		if err := writeHistory(ctx, tx, request.ID, actor.ID, "Situação alterada", info); err != nil {
			return err
		}
	}
	if request.Priority != priority {
		info := label(priorities, request.Priority) + " → " + label(priorities, priority)
		if err := writeHistory(ctx, tx, request.ID, actor.ID, "Prioridade alterada", info); err != nil {
			return err
		}
	}
	if request.AssigneeID != assigneeID {
		if err := writeHistory(ctx, tx, request.ID, actor.ID, "Atribuição alterada", assignmentChange(assigneeID)); err != nil {
			return err
		}
		return notify(ctx, tx, request.ID)
	}
	return nil
}

func addComment(ctx context.Context, tx *sql.Tx, actor auth.User, request Request, message string) error {
	message = strings.TrimSpace(message)
	if message == "" || !validText(message, 3000) {
		return invalid("Escreva um comentário de até 3.000 caracteres.")
	}
	return writeHistory(ctx, tx, request.ID, actor.ID, "Comentário interno", message)
}

func recordConflict(ctx context.Context, tx *sql.Tx, actor auth.User, request Request, targetID int64) error {
	if !restricted(request.Type) || targetID < 1 {
		return ErrDenied
	}
	target, err := activeUser(ctx, tx, targetID)
	if err != nil {
		return err
	}
	if !target.Restricted || target.Role != auth.Admin {
		return ErrDenied
	}
	if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO request_conflicts(request_id, github_id) VALUES (?, ?)`,
		request.ID, targetID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE admin_requests SET assignee_id = NULL WHERE id = ? AND assignee_id = ?`,
		request.ID, targetID); err != nil {
		return err
	}
	if err := writeHistory(ctx, tx, request.ID, actor.ID, "Impedimento registrado",
		fmt.Sprintf("Acesso ao caso revogado para o ID GitHub %d.", targetID)); err != nil {
		return err
	}
	return notify(ctx, tx, request.ID)
}

func setHold(ctx context.Context, tx *sql.Tx, actor auth.User, request Request, days int, reason string) error {
	if actor.Role != auth.Admin {
		return ErrDenied
	}
	reason = strings.TrimSpace(reason)
	if days < 0 || days > 365 || (days > 0 && (reason == "" || !validText(reason, 800))) {
		return invalid("Informe o prazo, de 1 a 365 dias, e justifique a suspensão do descarte.")
	}
	var until any
	action := "Suspensão de descarte retirada"
	if days == 0 {
		reason = ""
	} else {
		until = time.Now().AddDate(0, 0, days).Unix()
		action = "Descarte suspenso"
	}
	if _, err := tx.ExecContext(ctx, `UPDATE admin_requests SET hold_until = ?, hold_reason = ? WHERE id = ?`,
		until, reason, request.ID); err != nil {
		return err
	}
	return writeHistory(ctx, tx, request.ID, actor.ID, action, reason)
}

func linkContent(ctx context.Context, tx *sql.Tx, actor auth.User, request Request, editorial *content.Store,
	existingID int64, title string) error {
	kind := draftKind(request.Type)
	if request.Status != approved || kind == "" {
		return invalid("Aprove o encaminhamento antes de vincular um conteúdo.")
	}
	var linked sql.NullInt64
	if err := tx.QueryRowContext(ctx, `SELECT linked_id FROM admin_requests WHERE id = ?`, request.ID).
		Scan(&linked); err != nil {
		return err
	}
	if linked.Valid {
		return invalid("Já existe um vínculo editorial para esta solicitação.")
	}
	if existingID != 0 {
		var exists bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM content_documents WHERE id = ? AND kind = ? AND removed_at IS NULL)`,
			existingID, kind).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return invalid("Escolha um conteúdo editorial disponível.")
		}
	} else {
		title = strings.TrimSpace(title)
		if title == "" || !validText(title, 140) {
			return invalid("Informe um título editorial de até 140 caracteres.")
		}
		document, err := editorial.CreateDraftTx(ctx, tx, kind, title, actor.ID)
		if err != nil {
			return err
		}
		existingID = document.ID
	}
	if _, err := tx.ExecContext(ctx, `UPDATE admin_requests SET linked_id = ? WHERE id = ?`,
		existingID, request.ID); err != nil {
		return err
	}
	return writeHistory(ctx, tx, request.ID, actor.ID, "Conteúdo editorial vinculado", fmt.Sprintf("Referência %d.", existingID))
}

type contentReference struct {
	ID    int64
	Title string
}

func (s *Store) linkOptions(ctx context.Context, kind string) ([]contentReference, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT d.id, v.title FROM content_documents d
		JOIN content_revisions v ON v.id = d.current_revision_id
		WHERE d.kind = ? AND d.removed_at IS NULL ORDER BY v.title COLLATE NOCASE, d.id DESC`, kind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []contentReference
	for rows.Next() {
		var item contentReference
		if err := rows.Scan(&item.ID, &item.Title); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

func (s *Store) manual(ctx context.Context, user auth.User, sub Submission) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	actor, err := activeUser(ctx, tx, user.ID)
	if err != nil {
		return err
	}
	if sub.Origin != WhatsApp || restricted(sub.Type) || !CanModerate(actor, sub.Type) {
		return ErrDenied
	}
	id, err := s.SubmitTx(ctx, tx, sub)
	if err != nil {
		return err
	}
	if err := writeHistory(ctx, tx, id, actor.ID, "Solicitação registrada pelo WhatsApp", ""); err != nil {
		return err
	}
	return tx.Commit()
}

func actionStatus(err error) int {
	switch {
	case errors.Is(err, ErrStale):
		return 409
	case notFound(err):
		return 404
	default:
		var errInput invalid
		if errors.As(err, &errInput) {
			return 422
		}
		return 500
	}
}
