package auth

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/mail"
	"strconv"
	"strings"
	"time"
)

var (
	errLastAdmin       = errors.New("last active administrator")
	errAccessConflict  = errors.New("administrative access already exists or has changed")
	errAccessForbidden = errors.New("administrative permission changed")
)

type accessRecord struct {
	User
	Active   bool
	Pending  bool
	Email    string
	Revision int64
}

type accessList struct {
	Records        []accessRecord
	Search, State  string
	Previous, Next int
}

const accessPageSize = 20

func (s *Service) bootstrap(ctx context.Context, ids []int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var active int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM admins WHERE role = 'admin' AND active = 1`).Scan(&active); err != nil {
		return err
	}
	if active > 0 {
		return nil
	}
	var created int64
	for _, id := range ids {
		if id <= 0 {
			return errors.New("bootstrap GitHub IDs must be positive integers")
		}
		result, err := tx.ExecContext(ctx, `INSERT INTO admins (github_id, role, active) VALUES (?, 'admin', 1) ON CONFLICT(github_id) DO NOTHING`, id)
		if err != nil {
			return err
		}
		count, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if count != 0 {
			created += count
			record := accessRecord{User: User{ID: id, Role: Admin}, Active: true}
			if err := auditAccess(ctx, tx, nil, "bootstrap", record); err != nil {
				return err
			}
		}
	}
	if created == 0 {
		return errors.New("GitHub OAuth requires an active administrator or a new bootstrap GitHub ID")
	}
	return tx.Commit()
}

func (s *Service) accesses(w http.ResponseWriter, r *http.Request) {
	if Current(r).Role != Admin {
		s.problem(w, r, http.StatusForbidden, "A gestão de acessos exige permissão de administrador.")
		return
	}
	s.showAccesses(w, r, http.StatusOK, "")
}

func (s *Service) showAccesses(w http.ResponseWriter, r *http.Request, status int, message string) {
	view := accessList{Search: strings.TrimSpace(r.PostForm.Get("busca")), State: r.PostForm.Get("estado")}
	if r.Method != http.MethodPost {
		view.State = r.URL.Query().Get("estado")
	}
	page := 1
	if raw := r.PostForm.Get("pagina"); raw != "" {
		page, _ = strconv.Atoi(raw)
	}
	switch view.State {
	case "", "ativo", "inativo", "pendente":
	default:
		s.problem(w, r, http.StatusBadRequest, "Informe uma situação de acesso válida.")
		return
	}
	if page < 1 || page > 1000 || len(view.Search) > 128 {
		s.problem(w, r, http.StatusBadRequest, "Confira a página e o termo da busca.")
		return
	}
	records, err := s.listAccesses(r.Context(), view.Search, view.State, page)
	if err != nil {
		s.problem(w, r, http.StatusInternalServerError, "Não foi possível listar os acessos.")
		return
	}
	if page > 1 {
		view.Previous = page - 1
	}
	if len(records) > accessPageSize {
		records = records[:accessPageSize]
		if page < 1000 {
			view.Next = page + 1
		}
	}
	view.Records = records
	s.render(w, r, status, "Acessos administrativos", accessesPage(view, CSRF(r), message, status == http.StatusOK && r.URL.Query().Get("salvo") == "1"))
}

func (s *Service) PendingAccessCount(ctx context.Context) (int, error) {
	var count int
	err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM admin_access_requests`).Scan(&count)
	return count, err
}

func (s *Service) listAccesses(ctx context.Context, search, state string, page int) ([]accessRecord, error) {
	rows, err := s.db.QueryContext(ctx, `
		WITH roster(github_id, login, role, restricted, active, notification_email, revision, state, requested_at) AS (
			SELECT github_id, login, role, restricted, active, notification_email, revision,
				CASE WHEN active THEN 'ativo' ELSE 'inativo' END, 0 FROM admins
			UNION ALL
			SELECT github_id, login, '', 0, 0, '', 0, 'pendente', requested_at FROM admin_access_requests
		)
		SELECT github_id, login, role, restricted, active, notification_email, revision, state = 'pendente' FROM roster
		WHERE (? = '' OR instr(lower(login), lower(?)) > 0 OR instr(CAST(github_id AS TEXT), ?) > 0) AND (? = '' OR state = ?)
		ORDER BY (state = 'pendente') DESC, requested_at DESC, active DESC, github_id LIMIT ? OFFSET ?`,
		search, search, search, state, state, accessPageSize+1, (page-1)*accessPageSize)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var records []accessRecord
	for rows.Next() {
		var item accessRecord
		if err := rows.Scan(&item.ID, &item.Login, &item.Role, &item.Restricted, &item.Active, &item.Email, &item.Revision, &item.Pending); err != nil {
			return nil, err
		}
		records = append(records, item)
	}
	return records, rows.Err()
}

func (s *Service) saveAccess(w http.ResponseWriter, r *http.Request) {
	actor := Current(r)
	if actor.Role != Admin {
		s.problem(w, r, http.StatusForbidden, "A gestão de acessos exige permissão de administrador.")
		return
	}
	if err := r.ParseForm(); err != nil {
		s.showAccesses(w, r, http.StatusBadRequest, "Não foi possível ler o formulário.")
		return
	}
	pathID := r.PathValue("id")
	formID := pathID
	if pathID == "" {
		formID = r.PostForm.Get("github_id")
	}
	id, err := strconv.ParseInt(formID, 10, 64)
	if err != nil || id <= 0 {
		s.showAccesses(w, r, http.StatusBadRequest, "Informe um ID numérico válido do GitHub.")
		return
	}
	pending := pathID == "" && r.PostForm.Get("pedido") == "1"
	record := accessRecord{
		User:    User{ID: id, Role: r.PostForm.Get("role"), Restricted: r.PostForm.Get("restricted") == "1"},
		Active:  pending || r.PostForm.Get("active") == "1",
		Pending: pending,
		Email:   strings.TrimSpace(r.PostForm.Get("notification_email")),
	}
	if !validRole(record.Role) || (record.Restricted && record.Role != Admin) {
		s.showAccesses(w, r, http.StatusBadRequest, "Selecione um papel válido. A designação para casos restritos exige o papel de administrador.")
		return
	}
	if record.Email != "" && !validEmail(record.Email) {
		s.showAccesses(w, r, http.StatusBadRequest, "Informe um endereço de e-mail válido para notificações.")
		return
	}
	if pathID != "" {
		record.Revision, err = strconv.ParseInt(r.PostForm.Get("revision"), 10, 64)
		if err != nil || record.Revision <= 0 {
			s.showAccesses(w, r, http.StatusBadRequest, "Reabra a página para atualizar o acesso.")
			return
		}
	}
	switch err := s.changeAccess(r.Context(), actor.ID, record); {
	case errors.Is(err, errLastAdmin):
		s.showAccesses(w, r, http.StatusConflict, "Mantenha pelo menos uma conta de administrador ativa.")
	case errors.Is(err, errAccessConflict):
		s.showAccesses(w, r, http.StatusConflict, "O acesso já existe ou o registro mudou. Confira a lista antes de salvar novamente.")
	case errors.Is(err, errAccessForbidden):
		s.problem(w, r, http.StatusForbidden, "Sua conta não tem mais permissão para gerenciar acessos.")
	case err != nil:
		s.problem(w, r, http.StatusInternalServerError, "Não foi possível salvar o acesso.")
	default:
		http.Redirect(w, r, "/admin/acessos?salvo=1", http.StatusSeeOther)
	}
}

func validRole(role string) bool {
	return role == Admin || role == Organizer || role == Editor
}

func validEmail(value string) bool {
	if len(value) > 254 || strings.ContainsAny(value, "\r\n") {
		return false
	}
	address, err := mail.ParseAddress(value)
	return err == nil && address.Address == value && address.Name == ""
}

func (s *Service) changeAccess(ctx context.Context, actorID int64, record accessRecord) error {
	if !record.Active {
		record.Email, record.Restricted = "", false
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var allowed bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM admins WHERE github_id = ? AND role = 'admin' AND active = 1)`, actorID).Scan(&allowed); err != nil {
		return err
	}
	if !allowed {
		return errAccessForbidden
	}
	action := "authorize"
	if record.Revision == 0 {
		if record.Pending {
			err := tx.QueryRowContext(ctx, `SELECT login FROM admin_access_requests WHERE github_id = ?`, record.ID).Scan(&record.Login)
			if errors.Is(err, sql.ErrNoRows) {
				return errAccessConflict
			}
			if err != nil {
				return err
			}
		}
		result, err := tx.ExecContext(ctx, `INSERT INTO admins (github_id, login, role, active, restricted, notification_email) VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT(github_id) DO NOTHING`,
			record.ID, record.Login, record.Role, record.Active, record.Restricted, record.Email)
		if err != nil {
			return err
		}
		created, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if created == 0 {
			return errAccessConflict
		}
	} else {
		action = "update"
		changed, err := updateAccess(ctx, tx, record)
		if err != nil {
			return err
		}
		if !changed {
			return nil
		}
	}
	if err := auditAccess(ctx, tx, actorID, action, record); err != nil {
		return err
	}
	return tx.Commit()
}

func updateAccess(ctx context.Context, tx *sql.Tx, record accessRecord) (bool, error) {
	var previous accessRecord
	err := tx.QueryRowContext(ctx, `SELECT role, active, restricted, notification_email, login FROM admins WHERE github_id = ? AND revision = ?`, record.ID, record.Revision).Scan(&previous.Role, &previous.Active, &previous.Restricted, &previous.Email, &previous.Login)
	if errors.Is(err, sql.ErrNoRows) {
		return false, errAccessConflict
	}
	if err != nil {
		return false, err
	}
	if previous.Role == Admin && previous.Active && (record.Role != Admin || !record.Active) {
		var others bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM admins WHERE github_id <> ? AND role = 'admin' AND active = 1)`, record.ID).Scan(&others); err != nil {
			return false, err
		}
		if !others {
			return false, errLastAdmin
		}
	}
	revoke := previous.Role != record.Role || previous.Active != record.Active || previous.Restricted != record.Restricted
	if !revoke && previous.Email == record.Email && (record.Active || previous.Login == "") {
		return false, nil
	}
	if _, err := tx.ExecContext(ctx, `UPDATE admins SET role = ?, active = ?, restricted = ?, notification_email = ?,
		login = CASE WHEN ? THEN login ELSE '' END, revision = revision + 1 WHERE github_id = ?`,
		record.Role, record.Active, record.Restricted, record.Email, record.Active, record.ID); err != nil {
		return false, err
	}
	if revoke {
		if _, err := tx.ExecContext(ctx, `DELETE FROM sessions_admin WHERE github_id = ?`, record.ID); err != nil {
			return false, err
		}
	}
	return true, nil
}

func auditAccess(ctx context.Context, tx *sql.Tx, actor any, action string, record accessRecord) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO admin_access_audit (actor_id, github_id, action, role, active, restricted, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`, actor, record.ID, action, record.Role, record.Active, record.Restricted, time.Now().Unix())
	return err
}
