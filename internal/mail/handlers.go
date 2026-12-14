package mail

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"time"

	"cricidev/site/internal/auth"
	"cricidev/site/internal/web"
)

type configView struct {
	Settings       settings
	AllowedHosts   []string
	TestRecipients []string
	HasPassword    bool
	HasKey         bool
	Ready          bool
	Warning        string
	Notice         string
	Problem        string
	CSRF           string
}

type deliveryView struct {
	URL, Status, Time string
}

func (s *Service) Register(mux *http.ServeMux, gate *auth.Service) {
	mux.HandleFunc("GET /admin/smtp", gate.Require(s.admin(s.show)))
	mux.HandleFunc("POST /admin/smtp", gate.Require(s.admin(s.saveForm)))
	mux.HandleFunc("POST /admin/smtp/testar", gate.Require(s.admin(s.testForm)))
	mux.HandleFunc("GET /admin/smtp/entregas", gate.Require(s.deliveries))
}

func (s *Service) admin(handler http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if auth.Current(r).Role != auth.Admin {
			s.site.Error(w, r, http.StatusForbidden, "A configuração SMTP é restrita a administradores.")
			return
		}
		handler(w, r)
	}
}

func (s *Service) show(w http.ResponseWriter, r *http.Request) {
	s.renderConfig(w, r, http.StatusOK, "", "")
}

func (s *Service) renderConfig(w http.ResponseWriter, r *http.Request, status int, notice, problem string) {
	cfg, err := s.load(r.Context())
	if err != nil {
		s.site.Error(w, r, http.StatusInternalServerError, "Não foi possível carregar a configuração SMTP.")
		return
	}
	_, readiness := s.checkedSettings(cfg)
	view := configView{
		AllowedHosts: slices.Sorted(maps.Keys(s.allowed)), TestRecipients: s.testRecipients,
		HasPassword: len(cfg.Secret) > 0, HasKey: s.cipher != nil, Ready: readiness == nil,
		Notice: notice, Problem: problem, CSRF: auth.CSRF(r),
	}
	if readiness != nil {
		view.Warning = readiness.Error()
	}
	cfg.Secret = nil
	view.Settings = cfg
	s.site.Render(w, r, status, web.Meta{Title: "Configuração SMTP", NoIndex: true, Admin: true}, configPage(view))
}

func (s *Service) saveForm(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		s.site.Error(w, r, http.StatusBadRequest, "Não foi possível ler o formulário SMTP.")
		return
	}
	form := r.PostForm
	port, err := strconv.Atoi(form.Get("port"))
	if err != nil {
		s.renderConfig(w, r, http.StatusUnprocessableEntity, "", "Informe uma porta SMTP válida.")
		return
	}
	revision, err := strconv.ParseInt(form.Get("revision"), 10, 64)
	if err != nil || revision < 0 {
		s.site.Error(w, r, http.StatusBadRequest, "Recarregue a configuração antes de salvar.")
		return
	}
	cfg := settings{
		Revision: revision, Host: form.Get("host"), Port: port, Mode: form.Get("mode"),
		Sender: form.Get("sender"), Username: form.Get("username"), Password: form.Get("password"),
	}
	err = s.save(r.Context(), cfg, form.Get("erase") == "1", auth.Current(r).ID)
	if err != nil {
		if errors.Is(err, errConflict) {
			s.renderConfig(w, r, http.StatusConflict, "", errConflict.Error())
		} else if owned, ok := errors.AsType[inputError](err); ok {
			s.renderConfig(w, r, http.StatusUnprocessableEntity, "", owned.Error())
		} else {
			s.site.Error(w, r, http.StatusInternalServerError, "Não foi possível salvar a configuração SMTP.")
		}
		return
	}
	s.renderConfig(w, r, http.StatusOK, "Configuração salva.", "")
}

func (s *Service) testForm(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		s.site.Error(w, r, http.StatusBadRequest, "Não foi possível ler o destino de teste.")
		return
	}
	recipient := r.PostForm.Get("recipient")
	if !slices.Contains(s.testRecipients, recipient) {
		s.site.Error(w, r, http.StatusForbidden, "Selecione um destino de teste autorizado.")
		return
	}
	cfg, err := s.load(r.Context())
	if err != nil {
		s.site.Error(w, r, http.StatusInternalServerError, "Não foi possível carregar a configuração SMTP.")
		return
	}
	cfg, err = s.checkedSettings(cfg)
	if err != nil {
		s.renderConfig(w, r, http.StatusUnprocessableEntity, "", err.Error())
		return
	}
	now := time.Now()
	s.testMu.Lock()
	if now.Before(s.nextTest) {
		retryAfter := s.nextTest.Sub(now)
		s.testMu.Unlock()
		w.Header().Set("Retry-After", strconv.Itoa(int(retryAfter.Seconds())+1))
		s.renderConfig(w, r, http.StatusTooManyRequests, "", "Aguarde um minuto entre os testes.")
		return
	}
	s.nextTest = now.Add(time.Minute)
	s.testMu.Unlock()
	msg := emailMessage(cfg.Sender, recipient, fmt.Sprintf("smtp-test-%d", now.UnixNano()), "Teste SMTP do Criciúma Devs",
		"Mensagem de teste da configuração SMTP.\r\n")
	if err := s.send(r.Context(), cfg, recipient, msg, nil); err != nil {
		s.renderConfig(w, r, http.StatusBadGateway, "", "O relay SMTP não confirmou a entrega. Verifique a configuração e o log do relay.")
		return
	}
	s.renderConfig(w, r, http.StatusOK, "O relay confirmou o recebimento da mensagem de teste.", "")
}

func (s *Service) deliveries(w http.ResponseWriter, r *http.Request) {
	entries, err := s.recentDeliveries(r.Context(), auth.Current(r).ID)
	if err != nil {
		s.site.Error(w, r, http.StatusInternalServerError, "Não foi possível carregar o estado das entregas.")
		return
	}
	s.site.Render(w, r, http.StatusOK, web.Meta{Title: "Entregas de e-mail", NoIndex: true, Admin: true},
		deliveryPage(entries, auth.Current(r).Role == auth.Admin))
}

func (s *Service) recentDeliveries(ctx context.Context, userID int64) ([]deliveryView, error) {
	type row struct {
		id, next     int64
		sent, failed sql.NullInt64
		reason       string
	}
	rows, err := s.db.QueryContext(ctx, `SELECT request_id, next_attempt_at, sent_at, failed_at, last_error
		FROM email_outbox WHERE recipient_id=? ORDER BY id DESC LIMIT 50`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var history []row
	for rows.Next() {
		var delivery row
		if err := rows.Scan(&delivery.id, &delivery.next, &delivery.sent, &delivery.failed, &delivery.reason); err != nil {
			return nil, err
		}
		history = append(history, delivery)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()

	var entries []deliveryView
	for _, item := range history {
		allowed, err := s.recipientAllowed(ctx, item.id, userID)
		if err != nil {
			return nil, err
		}
		if !allowed || item.reason == "denied" {
			continue
		}
		state, at := "Pendente", item.next
		switch {
		case item.sent.Valid:
			state, at = "Recebido pelo relay", item.sent.Int64
		case item.reason == "ambiguous":
			state, at = "Entrega sem confirmação", item.failed.Int64
		case item.failed.Valid:
			state, at = "Tentativas encerradas", item.failed.Int64
		case item.reason == "retry":
			state = "Nova tentativa agendada"
		}
		entries = append(entries, deliveryView{
			URL: fmt.Sprintf("/admin/solicitacoes/%d", item.id), Status: state,
			Time: time.Unix(at, 0).UTC().Format("02/01/2006 15:04 UTC"),
		})
	}
	return entries, nil
}
