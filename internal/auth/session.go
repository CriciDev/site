package auth

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"errors"
	"mime"
	"net/http"
	"net/url"
	"time"

	"cricidev/site/pages/layout"
)

var errAccessPending = errors.New("administrative access request is pending")

func (s *Service) Require(next http.HandlerFunc) http.HandlerFunc {
	return s.require(next, false)
}

func (s *Service) require(next http.HandlerFunc, changesAccess bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		privateHeaders(w)
		safeMethod := r.Method == http.MethodGet || r.Method == http.MethodHead
		if !safeMethod && !s.localRequest(r) {
			s.problem(w, r, http.StatusForbidden, "Abra novamente a página antes de enviar o formulário.")
			return
		}
		token := s.token(r, sessionCookie)
		identity, ok := s.requestIdentity(w, r, token, safeMethod)
		if !ok {
			return
		}
		if !safeMethod {
			defer func() {
				if r.MultipartForm != nil {
					_ = r.MultipartForm.RemoveAll()
				}
			}()
			switch status := s.checkCSRF(w, r, identity.csrf); status {
			case http.StatusOK:
			case http.StatusRequestEntityTooLarge:
				s.problem(w, r, status, "O envio excede o limite permitido.")
				return
			case http.StatusBadRequest:
				s.problem(w, r, status, "Não foi possível ler o formulário.")
				return
			default:
				s.problem(w, r, status, "Abra novamente a página antes de enviar o formulário.")
				return
			}
			// A sessão pode ter sido revogada enquanto o cliente enviava o formulário.
			if changesAccess {
				s.accessMu.Lock()
				defer s.accessMu.Unlock()
			} else {
				s.accessMu.RLock()
				defer s.accessMu.RUnlock()
			}
			identity, ok = s.requestIdentity(w, r, token, false)
			if !ok {
				return
			}
		}
		ctx := context.WithValue(r.Context(), principalKey{}, identity)
		ctx = layout.WithAdminMenu(ctx, adminMenu(identity.user.Role), identity.csrf)
		next(w, r.WithContext(ctx))
	}
}

func (s *Service) requestIdentity(w http.ResponseWriter, r *http.Request, token string, readOnly bool) (principal, bool) {
	identity, err := s.authenticate(r.Context(), token)
	switch {
	case err == nil:
		return identity, true
	case errors.Is(err, sql.ErrNoRows):
		if token != "" {
			s.cookie(w, sessionCookie, "", -time.Second)
		}
		if readOnly {
			http.Redirect(w, r, "/admin/login?next="+url.QueryEscape(safeReturn(r.URL.EscapedPath())), http.StatusSeeOther)
		} else {
			s.problem(w, r, http.StatusForbidden, "Entre com uma conta autorizada para continuar.")
		}
	default:
		s.problem(w, r, http.StatusInternalServerError, "Não foi possível verificar sua sessão.")
	}
	return principal{}, false
}

func (s *Service) checkCSRF(w http.ResponseWriter, r *http.Request, expected string) int {
	contentType := r.Header.Get("Content-Type")
	mediaType, _, mediaErr := mime.ParseMediaType(contentType)
	if mediaErr != nil && (contentType != "" || r.ContentLength != 0) {
		return http.StatusBadRequest
	}
	var err error
	switch mediaType {
	case "multipart/form-data":
		if r.URL.Path != "/admin/midia/enviar" {
			return http.StatusBadRequest
		}
		r.Body = http.MaxBytesReader(w, r.Body, 51<<20)
		err = r.ParseMultipartForm(1 << 20)
	case "application/x-www-form-urlencoded", "":
		r.Body = http.MaxBytesReader(w, r.Body, 256<<10)
		err = r.ParseForm()
	default:
		return http.StatusBadRequest
	}
	if err != nil {
		var size *http.MaxBytesError
		if errors.As(err, &size) {
			return http.StatusRequestEntityTooLarge
		}
		return http.StatusBadRequest
	}
	values := r.Header.Values("X-CSRF-Token")
	if len(values) == 0 {
		values = r.PostForm["csrf"]
	}
	if len(values) != 1 || !tokenShape(values[0]) || subtle.ConstantTimeCompare([]byte(values[0]), []byte(expected)) != 1 {
		return http.StatusForbidden
	}
	return http.StatusOK
}

func (s *Service) createSession(ctx context.Context, user User, previous string) (string, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var id int64
	err = tx.QueryRowContext(ctx, `UPDATE admins SET login = ? WHERE github_id = ? AND active = 1 RETURNING github_id`, user.Login, user.ID).Scan(&id)
	pending := errors.Is(err, sql.ErrNoRows)
	if pending {
		result, err := tx.ExecContext(ctx, `INSERT INTO admin_access_requests (github_id, login)
			SELECT ?, ? WHERE NOT EXISTS (SELECT 1 FROM admins WHERE github_id = ?)
			ON CONFLICT(github_id) DO UPDATE SET login = excluded.login`, user.ID, user.Login, user.ID)
		if err != nil {
			return "", err
		}
		count, err := result.RowsAffected()
		if err != nil {
			return "", err
		}
		if count == 0 {
			return "", sql.ErrNoRows
		}
	} else if err != nil {
		return "", err
	}
	now := time.Now()
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions_admin WHERE idle_until <= ? OR expires_at <= ? OR token_hash = ?`, now.Unix(), now.Unix(), digest(previous)); err != nil {
		return "", err
	}
	var token string
	if !pending {
		token = randomToken()
		if _, err := tx.ExecContext(ctx, `INSERT INTO sessions_admin (token_hash, github_id, csrf, expires_at, idle_until) VALUES (?, ?, ?, ?, ?)`, digest(token), id, randomToken(), now.Add(sessionLifetime).Unix(), now.Add(idleLifetime).Unix()); err != nil {
			return "", err
		}
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	if pending {
		return "", errAccessPending
	}
	return token, nil
}

func (s *Service) authenticate(ctx context.Context, token string) (principal, error) {
	if !s.enabled() || token == "" {
		return principal{}, sql.ErrNoRows
	}
	var value principal
	var idleUntil, expiresAt int64
	now := time.Now()
	hash := digest(token)
	err := s.db.QueryRowContext(ctx, `
		SELECT a.github_id, a.role, a.login, a.restricted, s.csrf, s.idle_until, s.expires_at
		FROM sessions_admin s JOIN admins a ON a.github_id = s.github_id
		WHERE s.token_hash = ? AND a.active = 1 AND s.idle_until > ? AND s.expires_at > ?`,
		hash, now.Unix(), now.Unix(),
	).Scan(&value.user.ID, &value.user.Role, &value.user.Login, &value.user.Restricted, &value.csrf, &idleUntil, &expiresAt)
	if err != nil {
		return principal{}, err
	}
	newIdleUntil := min(now.Add(idleLifetime).Unix(), expiresAt)
	if newIdleUntil-idleUntil >= int64((5 * time.Minute).Seconds()) {
		_, err = s.db.ExecContext(ctx, `UPDATE sessions_admin SET idle_until = ? WHERE token_hash = ? AND idle_until < ?`, newIdleUntil, hash, newIdleUntil)
	}
	return value, err
}

func (s *Service) logout(w http.ResponseWriter, r *http.Request) {
	if _, err := s.db.ExecContext(r.Context(), `DELETE FROM sessions_admin WHERE token_hash = ?`, digest(s.token(r, sessionCookie))); err != nil {
		s.problem(w, r, http.StatusInternalServerError, "Não foi possível encerrar sua sessão. Tente novamente.")
		return
	}
	s.cookie(w, sessionCookie, "", -time.Second)
	http.Redirect(w, r, "/admin/login", http.StatusSeeOther)
}
