package requests

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"cricidev/site/internal/auth"
)

type Store struct {
	db *sql.DB
}

func New(db *sql.DB) *Store { return &Store{db: db} }

// The predicate is shared by detail, lists, counts, notifications and delivery.
const canSee = `(
	(q.type IN ('conduct', 'privacy') AND me.role = 'admin' AND me.restricted = 1
		AND (q.assignee_id IS NULL OR q.assignee_id = me.github_id)
		AND NOT EXISTS (SELECT 1 FROM request_conflicts c WHERE c.request_id = q.id AND c.github_id = me.github_id))
	OR
	(q.type NOT IN ('conduct', 'privacy') AND (
		me.role = 'admin'
		OR (me.role = 'organizer' AND q.type IN ('event', 'talk', 'media'))
		OR (me.role = 'editor' AND q.assignee_id = me.github_id)
	))
)`

const requestColumns = `SELECT q.id, q.type, q.origin,
	CASE WHEN me.role = 'editor' THEN '' ELSE q.name END,
	CASE WHEN me.role = 'editor' THEN '' ELSE q.contact END,
	CASE WHEN me.role = 'editor' THEN '' ELSE q.title END,
	CASE WHEN me.role = 'editor' THEN '' ELSE q.description END,
	CASE WHEN me.role = 'editor' THEN '' ELSE q.extra END,
	q.status, q.priority, COALESCE(q.assignee_id, 0), COALESCE(d.id, 0), COALESCE(d.kind, ''),
	q.created_at, q.updated_at, COALESCE(q.hold_until, 0),
	CASE WHEN me.role = 'admin' AND q.hold_until > unixepoch() THEN q.hold_reason ELSE '' END,
	q.version, (n.request_id IS NOT NULL AND n.read_at IS NULL)`

const requestScope = ` FROM admin_requests q
	JOIN admins me ON me.github_id = ? AND me.active = 1
	LEFT JOIN request_notifications n ON n.request_id = q.id AND n.recipient_id = me.github_id
	LEFT JOIN content_documents d ON d.id = q.linked_id AND d.removed_at IS NULL
	WHERE ` + canSee

type queryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

type scanner interface{ Scan(...any) error }

func scanRequest(row scanner) (Request, error) {
	var request Request
	var created, updated, hold int64
	err := row.Scan(
		&request.ID, &request.Type, &request.Origin, &request.Name, &request.Contact, &request.Title,
		&request.Description, &request.Extra, &request.Status, &request.Priority, &request.AssigneeID,
		&request.LinkedID, &request.LinkedKind, &created, &updated, &hold, &request.HoldReason,
		&request.Version, &request.Unread,
	)
	request.CreatedAt = time.Unix(created, 0)
	request.UpdatedAt = time.Unix(updated, 0)
	if hold > 0 {
		request.HoldUntil = time.Unix(hold, 0)
	}
	return request, err
}

func (s *Store) Submit(ctx context.Context, submission Submission) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	id, err := s.SubmitTx(ctx, tx, submission)
	if err != nil {
		return 0, err
	}
	return id, tx.Commit()
}

func (s *Store) SubmitTx(ctx context.Context, tx *sql.Tx, submission Submission) (int64, error) {
	sub, err := cleanSubmission(submission)
	if err != nil {
		return 0, err
	}
	priority := "normal"
	if restricted(sub.Type) {
		priority = "high"
	}
	var id int64
	err = tx.QueryRowContext(ctx, `INSERT INTO admin_requests(type, origin, name, contact, title, description, extra, priority)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`, sub.Type, sub.Origin, sub.Name, sub.Contact,
		sub.Title, sub.Description, sub.Extra, priority).Scan(&id)
	if err != nil {
		return 0, err
	}
	for _, key := range sub.Attachments {
		if _, err := tx.ExecContext(ctx, `INSERT INTO request_attachments(request_id, asset_id) VALUES (?, ?)`, id, key); err != nil {
			return 0, err
		}
	}
	return id, notify(ctx, tx, id)
}

func notify(ctx context.Context, tx *sql.Tx, id int64) error {
	recipients := ` FROM admin_requests q
		JOIN admins me ON me.active = 1 WHERE q.id = ? AND ` + canSee
	if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO request_notifications(request_id, recipient_id)
		SELECT q.id, me.github_id`+recipients, id); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO email_outbox(request_id, recipient_id, queued_at)
		SELECT q.id, me.github_id, unixepoch()`+recipients+` AND me.notification_email <> ''`, id)
	return err
}

func (s *Store) RecipientAllowed(ctx context.Context, requestID, recipientID int64) (bool, error) {
	var allowed bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1`+requestScope+` AND q.id = ?)`,
		recipientID, requestID).Scan(&allowed)
	return allowed, err
}

func (s *Store) Count(ctx context.Context, user auth.User) (int, error) {
	var count int
	err := s.db.QueryRowContext(ctx, `SELECT count(*)`+requestScope, user.ID).Scan(&count)
	return count, err
}

func (s *Store) Unread(ctx context.Context, user auth.User) (int, error) {
	var count int
	err := s.db.QueryRowContext(ctx, `SELECT count(*)`+requestScope+` AND n.request_id IS NOT NULL AND n.read_at IS NULL`,
		user.ID).Scan(&count)
	return count, err
}

func (s *Store) Get(ctx context.Context, user auth.User, id int64) (Request, error) {
	return get(ctx, s.db, user.ID, id)
}

func (s *Store) GetTx(ctx context.Context, tx *sql.Tx, user auth.User, id int64) (Request, error) {
	return get(ctx, tx, user.ID, id)
}

func get(ctx context.Context, q queryer, userID, id int64) (Request, error) {
	request, err := scanRequest(q.QueryRowContext(ctx, requestColumns+requestScope+` AND q.id = ?`, userID, id))
	if err != nil {
		return request, err
	}
	rows, err := q.QueryContext(ctx, `SELECT b.asset_id FROM request_attachments b WHERE b.request_id = ?
		AND EXISTS (SELECT 1`+requestScope+` AND q.id = b.request_id AND me.role <> 'editor') ORDER BY b.asset_id`,
		id, userID)
	if err != nil {
		return request, err
	}
	defer rows.Close()
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			return request, err
		}
		request.Attachments = append(request.Attachments, key)
	}
	return request, rows.Err()
}

type filter struct {
	Kind, Status, Priority, Date, Assignment string
	Search                                   string
	Unread, Pending                          bool
	Page                                     int
}

func (s *Store) list(ctx context.Context, user auth.User, filters filter) ([]Request, bool, error) {
	query, args := requestColumns+requestScope, []any{user.ID}
	for _, condition := range []struct {
		column, value string
	}{
		{"q.type", filters.Kind}, {"q.status", filters.Status}, {"q.priority", filters.Priority},
	} {
		if condition.value != "" {
			query += " AND " + condition.column + " = ?"
			args = append(args, condition.value)
		}
	}
	switch filters.Assignment {
	case "mine":
		query += " AND q.assignee_id = me.github_id"
	case "unassigned":
		query += " AND q.assignee_id IS NULL"
	default:
		if filters.Assignment != "" {
			query += " AND q.assignee_id = ?"
			args = append(args, filters.Assignment)
		}
	}
	if filters.Date != "" {
		date, err := time.ParseInLocation(time.DateOnly, filters.Date, localTime)
		if err != nil {
			return nil, false, err
		}
		query += " AND q.created_at >= ? AND q.created_at < ?"
		args = append(args, date.Unix(), date.AddDate(0, 0, 1).Unix())
	}
	if filters.Unread {
		query += " AND n.request_id IS NOT NULL AND n.read_at IS NULL"
	}
	if filters.Pending {
		query += " AND q.status NOT IN ('closed', 'rejected')"
	}
	if filters.Search != "" {
		// shortcut: SQLite folds ASCII only, add Unicode folding if accented case becomes a search barrier.
		query += ` AND (CAST(q.id AS TEXT) = ? OR (me.role <> 'editor' AND instr(lower(q.title), lower(?)) > 0))`
		args = append(args, filters.Search, filters.Search)
	}
	query += ` ORDER BY CASE q.priority WHEN 'urgent' THEN 0 WHEN 'high' THEN 1 WHEN 'normal' THEN 2 ELSE 3 END,
		q.created_at DESC, q.id DESC LIMIT ? OFFSET ?`
	args = append(args, pageSize+1, (filters.Page-1)*pageSize)
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()

	var result []Request
	for rows.Next() {
		request, err := scanRequest(rows)
		if err != nil {
			return nil, false, err
		}
		result = append(result, request)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	if len(result) > pageSize {
		return result[:pageSize], true, nil
	}
	return result, false, nil
}

type entry struct {
	Author, Action, Detail string
	CreatedAt              time.Time
}

func (s *Store) history(ctx context.Context, user auth.User, id int64, page int) ([]entry, bool, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT COALESCE(NULLIF(actor.login, ''), CAST(h.author_id AS TEXT)), h.action, h.detail, h.created_at
		FROM request_history h JOIN admins actor ON actor.github_id = h.author_id JOIN admin_requests q ON q.id = h.request_id
		JOIN admins me ON me.github_id = ? AND me.active = 1 WHERE q.id = ? AND me.role <> 'editor' AND `+
		canSee+` ORDER BY h.id DESC LIMIT ? OFFSET ?`, user.ID, id, pageSize+1, (page-1)*pageSize)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	var result []entry
	for rows.Next() {
		var item entry
		var created int64
		if err := rows.Scan(&item.Author, &item.Action, &item.Detail, &created); err != nil {
			return nil, false, err
		}
		item.CreatedAt = time.Unix(created, 0)
		result = append(result, item)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	if len(result) > pageSize {
		return result[:pageSize], true, nil
	}
	return result, false, nil
}

func (s *Store) markRead(ctx context.Context, user auth.User, id int64) error {
	result, err := s.db.ExecContext(ctx, `UPDATE request_notifications SET read_at = COALESCE(read_at, unixepoch())
		WHERE recipient_id = ? AND request_id = ? AND EXISTS(SELECT 1`+requestScope+` AND q.id = ?)`,
		user.ID, id, user.ID, id)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if count == 0 && err == nil {
		return sql.ErrNoRows
	}
	return err
}

func activeUser(ctx context.Context, q queryer, id int64) (auth.User, error) {
	user := auth.User{ID: id}
	err := q.QueryRowContext(ctx, `SELECT role, login, restricted FROM admins WHERE github_id = ? AND active = 1`, id).
		Scan(&user.Role, &user.Login, &user.Restricted)
	return user, err
}

func CanModerate(user auth.User, kind string) bool {
	if restricted(kind) {
		return user.Role == auth.Admin && user.Restricted
	}
	switch kind {
	case Talk, Event, Media:
		return user.Role == auth.Admin || user.Role == auth.Organizer
	case Project:
		return user.Role == auth.Admin
	default:
		return false
	}
}

type assignee struct {
	ID    int64
	Login string
}

func (s *Store) assignees(ctx context.Context, user auth.User, request *Request) ([]assignee, error) {
	if user.Role == auth.Editor {
		return nil, nil
	}
	query, args := `SELECT github_id, COALESCE(NULLIF(login, ''), CAST(github_id AS TEXT)) FROM admins WHERE active = 1`, []any{}
	if request == nil || !restricted(request.Type) {
		query += ` AND role IN ('admin', 'organizer', 'editor')`
		if request != nil && request.Type == Project {
			query += ` AND role <> 'organizer'`
		}
	} else {
		query += ` AND role = 'admin' AND restricted = 1 AND github_id NOT IN
			(SELECT github_id FROM request_conflicts WHERE request_id = ?)`
		args = append(args, request.ID)
	}
	query += ` ORDER BY login COLLATE NOCASE, github_id`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []assignee
	for rows.Next() {
		var item assignee
		if err := rows.Scan(&item.ID, &item.Login); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

func writeHistory(ctx context.Context, tx *sql.Tx, id, authorID int64, action, detail string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO request_history(request_id, author_id, action, detail) VALUES (?, ?, ?, ?)`,
		id, authorID, action, detail)
	return err
}

func versionMatches(old Request, supplied int64) error {
	if old.Version != supplied {
		return ErrStale
	}
	return nil
}

func eligibleAssignee(ctx context.Context, tx *sql.Tx, request Request, id int64) error {
	if id == 0 {
		return nil
	}
	user, err := activeUser(ctx, tx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return invalid("Escolha um responsável disponível.")
	}
	if err != nil {
		return err
	}
	if !CanModerate(user, request.Type) && (restricted(request.Type) || user.Role != auth.Editor) {
		return ErrDenied
	}
	var blocked bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM request_conflicts WHERE request_id = ? AND github_id = ?)`,
		request.ID, id).Scan(&blocked); err != nil {
		return err
	}
	if blocked {
		return ErrDenied
	}
	return nil
}

func nullableID(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}

func notFound(err error) bool { return errors.Is(err, sql.ErrNoRows) || errors.Is(err, ErrDenied) }

func assignmentChange(id int64) string {
	if id > 0 {
		return fmt.Sprintf("Responsável designado pelo ID GitHub %d.", id)
	}
	return "Atribuição removida."
}
