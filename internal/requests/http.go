package requests

import (
	"database/sql"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"cricidev/site/internal/auth"
	"cricidev/site/internal/content"
	"cricidev/site/internal/web"
)

const queuePath = "/admin/solicitacoes"
const retentionPath = "/admin/retencao"

type handler struct {
	store     *Store
	editorial *content.Store
	site      *web.Site
	limit     submissionLimit
}

var localTime = func() *time.Location {
	zone, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		return time.FixedZone("BRT", -3*60*60)
	}
	return zone
}()

type formKind struct {
	Route, Kind, PageTitle, Intro, TitleLabel, BodyLabel, ExtraLabel, Button, Success string
}

var forms = []formKind{
	{
		"/eventos/sugerir", Event, "Sugira um evento", "Que encontro você gostaria de ver na comunidade?",
		"Tema do encontro", "Conte o que você tem em mente", "Formato ou época que você sugere (opcional)",
		"Enviar sugestão", "Sugestão recebida. Vamos avaliar a ideia em particular.",
	},
	{
		"/eventos/palestrar", Talk, "Sua palestra pode ser o nosso próximo evento.",
		"Você aprendeu algo interessante, resolveu um problema ou está construindo um projeto? Compartilhe o que descobriu. Uma ideia já é suficiente para começar.",
		"Qual é o tema da sua palestra?", "O que você quer compartilhar?", "Formato, duração ou disponibilidade (opcional)",
		"Enviar minha ideia", "Ideia recebida! Vamos analisar sua proposta e entrar em contato se pudermos organizar um encontro juntos.",
	},
	{
		"/projetos/sugerir", Project, "Proponha um projeto",
		"Conte qual problema a comunidade poderia resolver em conjunto. A equipe vai avaliar se a iniciativa pode se tornar um projeto oficial.",
		"Nome ou tema do projeto", "Que problema o projeto resolve e como a comunidade pode contribuir?", "Links ou informações adicionais (opcional)",
		"Enviar proposta", "Proposta recebida. A equipe vai analisar a ideia em particular.",
	},
	{
		"/conduta/denunciar", Conduct, "Faça um relato sobre conduta",
		"Descreva o ocorrido e o contexto. O relato será encaminhado às pessoas responsáveis pela triagem com acesso restrito.",
		"Assunto do relato", "O que aconteceu?", "Contexto, data ou referência do ocorrido (opcional)",
		"Enviar relato", "Relato recebido.",
	},
	{
		"/privacidade/solicitar", Privacy, "Solicite correção ou remoção",
		"Use este formulário para pedir correção, acesso, exclusão de dados ou remoção de conteúdo. Envie só o que for necessário para localizar o registro.",
		"Assunto do pedido", "O que você precisa solicitar?", "Página, data ou outra referência (opcional)",
		"Enviar pedido", "Pedido recebido.",
	},
}

func Register(mux *http.ServeMux, store *Store, editorial *content.Store, gate *auth.Service, site *web.Site) {
	h := &handler{store: store, editorial: editorial, site: site}
	for _, form := range forms {
		mux.HandleFunc("GET "+form.Route, h.public(form))
		mux.HandleFunc("POST "+form.Route, h.public(form))
	}
	mux.HandleFunc("GET "+queuePath, gate.Require(h.queue))
	mux.HandleFunc("POST "+queuePath, gate.Require(h.queue))
	mux.HandleFunc("GET "+queuePath+"/nova", gate.Require(h.intake))
	mux.HandleFunc("POST "+queuePath+"/nova", gate.Require(h.intake))
	mux.HandleFunc("GET "+queuePath+"/{id}", gate.Require(h.detail))
	mux.HandleFunc("POST "+queuePath+"/{id}", gate.Require(h.action))
	mux.HandleFunc("GET "+retentionPath, gate.Require(h.retention))
	mux.HandleFunc("POST "+retentionPath, gate.Require(h.retention))
}

type submissionLimit struct {
	mu     sync.Mutex
	window int64
	count  int
	byPeer map[string]int
}

func (limit *submissionLimit) allow(peer string, now time.Time) bool {
	limit.mu.Lock()
	defer limit.mu.Unlock()
	window := now.Unix() / 300
	if limit.byPeer == nil || window != limit.window {
		limit.window = window
		limit.count = 0
		limit.byPeer = make(map[string]int)
	}
	// shortcut: this uses the connection peer behind a proxy, add an explicit trusted-proxy policy if traffic needs separate buckets.
	if limit.count >= 160 || limit.byPeer[peer] >= 24 {
		return false
	}
	limit.count++
	limit.byPeer[peer]++
	return true
}

func (h *handler) public(form formKind) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "same-origin")
		var values Submission
		if r.Method == http.MethodGet || r.Method == http.MethodHead {
			h.publicForm(w, r, http.StatusOK, form, values, "", r.URL.Query().Get("enviado") == "1")
			return
		}
		if !sameSiteSubmission(r, h.site.PublicURL("/")) {
			h.site.Error(w, r, http.StatusForbidden, "Abra o formulário no site para enviar a solicitação.")
			return
		}
		peer, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			peer = r.RemoteAddr
		}
		if !h.limit.allow(peer, time.Now()) {
			w.Header().Set("Retry-After", "300")
			h.publicForm(w, r, http.StatusTooManyRequests, form, values,
				"Muitas tentativas de envio. Tente novamente em alguns minutos.", false)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
		if err := r.ParseForm(); err != nil || len(r.PostForm) == 0 {
			h.publicForm(w, r, http.StatusBadRequest, form, values,
				"Não foi possível ler o formulário. Confira o tamanho dos campos e tente novamente.", false)
			return
		}
		if r.PostForm.Get("website") != "" {
			http.Redirect(w, r, form.Route+"?enviado=1", http.StatusSeeOther)
			return
		}
		values = formValues(r, form.Kind, Web)
		values, err = cleanSubmission(values)
		if err != nil {
			h.publicForm(w, r, http.StatusUnprocessableEntity, form, values, "Confira os campos e "+err.Error()+".", false)
			return
		}
		if _, err := h.store.Submit(r.Context(), values); err != nil {
			h.publicForm(w, r, http.StatusServiceUnavailable, form, values,
				"Não foi possível receber a solicitação agora. Tente novamente em alguns minutos.", false)
			return
		}
		http.Redirect(w, r, form.Route+"?enviado=1", http.StatusSeeOther)
	}
}

func sameSiteSubmission(r *http.Request, publicURL string) bool {
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		return false
	}
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	requestOrigin, err := url.Parse(origin)
	if err != nil || requestOrigin.User != nil || requestOrigin.Path != "" || requestOrigin.RawQuery != "" ||
		requestOrigin.Fragment != "" || requestOrigin.Host == "" ||
		(requestOrigin.Scheme != "https" && requestOrigin.Scheme != "http") {
		return false
	}
	canonical, err := url.Parse(publicURL)
	if err == nil && requestOrigin.Scheme == canonical.Scheme && strings.EqualFold(requestOrigin.Host, canonical.Host) {
		return true
	}
	return strings.EqualFold(requestOrigin.Host, r.Host) && (requestOrigin.Scheme == "https" || r.TLS == nil)
}

func formValues(r *http.Request, kind, origin string) Submission {
	return Submission{
		Type: kind, Origin: origin, Name: r.PostForm.Get("name"), Contact: r.PostForm.Get("contact"),
		Title: r.PostForm.Get("title"), Description: r.PostForm.Get("description"), Extra: r.PostForm.Get("extra"),
	}
}

func (h *handler) publicForm(w http.ResponseWriter, r *http.Request, status int, def formKind, sub Submission,
	message string, success bool) {
	whatsApp := ""
	if !restricted(def.Kind) {
		whatsApp = h.site.Links(r.Context()).WhatsApp
	}
	h.site.Render(w, r, status, web.Meta{Title: def.PageTitle, Description: def.Intro, NoIndex: restricted(def.Kind) || success},
		publicForm(def, sub, whatsApp, message, success))
}

type queueView struct {
	User                        auth.User
	Requests                    []Request
	Kinds                       []option
	Assignees                   []assignee
	Filter                      filter
	CSRF                        string
	Previous, Next              int
	IntakeSuccess, EraseSuccess bool
}

func requestLink(path string, id int64) string {
	return path + "/" + strconv.FormatInt(id, 10)
}

func editorLink(kind string, id int64) string {
	return requestLink("/admin/conteudo/"+kind, id)
}

func numericID(value string) (int64, error) {
	if value == "" || value == "0" {
		return 0, nil
	}
	id, err := strconv.ParseInt(value, 10, 64)
	if err != nil || id <= 0 {
		return 0, invalid("A referência informada não está disponível.")
	}
	return id, nil
}

func (h *handler) queue(w http.ResponseWriter, r *http.Request) {
	user := auth.Current(r)
	query := r.URL.Query()
	view := queueView{User: user, Kinds: visibleKinds(user), CSRF: auth.CSRF(r),
		IntakeSuccess: query.Get("recebida") == "1", EraseSuccess: query.Get("removida") == "1"}
	if r.Method == http.MethodPost {
		query = r.PostForm
	}
	filters := filter{
		Kind: query.Get("tipo"), Status: query.Get("situacao"), Priority: query.Get("prioridade"),
		Date: query.Get("data"), Assignment: query.Get("responsavel"), Page: 1,
		Unread: query.Get("notificacoes") == "1", Pending: query.Get("pendentes") == "1",
		Search: strings.TrimSpace(r.PostForm.Get("busca")),
	}
	if filterValue := query.Get("pagina"); filterValue != "" {
		page, err := strconv.Atoi(filterValue)
		if err != nil || page < 1 || page > 1000 {
			h.site.Error(w, r, http.StatusBadRequest, "Selecione uma página válida.")
			return
		}
		filters.Page = page
	}
	if !validFilter(filters, view.Kinds) {
		h.site.Error(w, r, http.StatusBadRequest, "Confira os filtros e tente novamente.")
		return
	}
	view.Filter = filters
	result, next, err := h.store.list(r.Context(), user, filters)
	if err != nil {
		h.site.Error(w, r, http.StatusServiceUnavailable, "Não foi possível consultar a central agora.")
		return
	}
	view.Requests = result
	view.Assignees, err = h.store.assignees(r.Context(), user, nil)
	if err != nil {
		h.site.Error(w, r, http.StatusServiceUnavailable, "Não foi possível consultar os responsáveis agora.")
		return
	}
	if next && filters.Page < 1000 {
		view.Next = filters.Page + 1
	}
	if filters.Page > 1 {
		view.Previous = filters.Page - 1
	}
	h.site.Render(w, r, http.StatusOK, web.Meta{Title: "Central de solicitações", Admin: true, NoIndex: true}, queuePage(view))
}

func visibleKinds(user auth.User) []option {
	var options []option
	for _, item := range kinds {
		if CanModerate(user, item.Value) || (user.Role == auth.Editor && !restricted(item.Value)) {
			options = append(options, item)
		}
	}
	return options
}

func validFilter(filter filter, allowedKinds []option) bool {
	if (filter.Kind != "" && label(allowedKinds, filter.Kind) == "") ||
		(filter.Status != "" && label(statuses, filter.Status) == "") ||
		(filter.Priority != "" && label(priorities, filter.Priority) == "") ||
		!validText(filter.Search, 120) {
		return false
	}
	if filter.Date != "" {
		if _, err := time.Parse(time.DateOnly, filter.Date); err != nil {
			return false
		}
	}
	if filter.Assignment != "" && filter.Assignment != "mine" && filter.Assignment != "unassigned" {
		id, err := numericID(filter.Assignment)
		return err == nil && id > 0
	}
	return true
}

func (h *handler) intake(w http.ResponseWriter, r *http.Request) {
	user := auth.Current(r)
	if user.Role != auth.Admin && user.Role != auth.Organizer {
		h.site.Error(w, r, http.StatusForbidden, "Você não tem permissão para registrar solicitações.")
		return
	}
	var allowed []option
	for _, item := range visibleKinds(user) {
		if !restricted(item.Value) && item.Value != Media {
			allowed = append(allowed, item)
		}
	}
	var values Submission
	message, status := "", http.StatusOK
	if r.Method == http.MethodPost {
		values = formValues(r, r.PostForm.Get("type"), WhatsApp)
		if label(allowed, values.Type) == "" {
			h.site.Error(w, r, http.StatusForbidden, "Tipo de solicitação fora do seu escopo.")
			return
		}
		if _, err := cleanSubmission(values); err != nil {
			message, status = "Confira os campos e "+err.Error()+".", http.StatusUnprocessableEntity
		} else if err := h.store.manual(r.Context(), user, values); err != nil {
			message, status = "Não foi possível salvar a solicitação agora.", http.StatusServiceUnavailable
		} else {
			http.Redirect(w, r, queuePath+"?recebida=1", http.StatusSeeOther)
			return
		}
	}
	h.site.Render(w, r, status, web.Meta{Title: "Registrar solicitação do WhatsApp", Admin: true, NoIndex: true},
		intakePage(allowed, values, auth.CSRF(r), message))
}

type detailView struct {
	User                         auth.User
	Request                      Request
	Assignees                    []assignee
	LinkOptions                  []contentReference
	History                      []entry
	HistoryPrevious, HistoryNext string
	CSRF, Message                string
	EraseAllowed                 bool
}

func (h *handler) detail(w http.ResponseWriter, r *http.Request) {
	id, _ := numericID(r.PathValue("id"))
	h.renderDetail(w, r, id, http.StatusOK, "")
}

func (h *handler) renderDetail(w http.ResponseWriter, r *http.Request, id int64, status int, message string) {
	user := auth.Current(r)
	ctx := r.Context()
	request, err := h.store.Get(ctx, user, id)
	if notFound(err) {
		h.site.Error(w, r, http.StatusNotFound, "Solicitação indisponível.")
		return
	}
	if err != nil {
		h.site.Error(w, r, http.StatusServiceUnavailable, "Não foi possível consultar a solicitação agora.")
		return
	}
	view := detailView{User: user, Request: request, CSRF: auth.CSRF(r), Message: message,
		EraseAllowed: canEraseRequest(user, request, time.Now())}
	if CanModerate(user, request.Type) {
		page := 1
		if value := r.URL.Query().Get("historico"); value != "" {
			page, err = strconv.Atoi(value)
			if err != nil || page < 1 || page > 1000 {
				h.site.Error(w, r, http.StatusBadRequest, "Selecione uma página válida do histórico.")
				return
			}
		}
		var next bool
		view.History, next, err = h.store.history(ctx, user, id, page)
		if page > 1 {
			view.HistoryPrevious = historyLink(id, page-1)
		}
		if next && page < 1000 {
			view.HistoryNext = historyLink(id, page+1)
		}
		if err == nil {
			view.Assignees, err = h.store.assignees(ctx, user, &request)
		}
		if err == nil && request.Status == approved && request.LinkedID == 0 && draftKind(request.Type) != "" {
			view.LinkOptions, err = h.store.linkOptions(ctx, draftKind(request.Type))
		}
	}
	if err != nil {
		h.site.Error(w, r, http.StatusServiceUnavailable, "Não foi possível carregar a triagem agora.")
		return
	}
	title := fmt.Sprintf("Solicitação %d", id)
	h.site.Render(w, r, status, web.Meta{Title: title, Admin: true, NoIndex: true}, detailPage(view, title))
}

func historyLink(id int64, page int) string {
	return requestLink(queuePath, id) + "?historico=" + strconv.Itoa(page) + "#requestHistory"
}

func (h *handler) action(w http.ResponseWriter, r *http.Request) {
	user := auth.Current(r)
	ctx := r.Context()
	id, _ := numericID(r.PathValue("id"))
	task := r.PostForm.Get("action")
	if task == "read" {
		if err := h.store.markRead(ctx, user, id); err != nil {
			h.actionError(w, r, id, err)
			return
		}
		http.Redirect(w, r, requestLink(queuePath, id), http.StatusSeeOther)
		return
	}
	version, _ := numericID(r.PostForm.Get("version"))
	err := h.store.moderate(ctx, user, id, version, func(tx *sql.Tx, actor auth.User, request Request) error {
		switch task {
		case "route":
			assigneeID, err := numericID(r.PostForm.Get("assignee"))
			if err != nil {
				return err
			}
			return saveRouting(ctx, tx, actor, request, r.PostForm.Get("status"), r.PostForm.Get("priority"), assigneeID)
		case "comment":
			return addComment(ctx, tx, actor, request, r.PostForm.Get("comment"))
		case "conflict":
			target, err := numericID(r.PostForm.Get("conflict"))
			if err != nil {
				return err
			}
			return recordConflict(ctx, tx, actor, request, target)
		case "hold":
			days, err := strconv.Atoi(r.PostForm.Get("days"))
			if err != nil {
				return invalid("Informe um prazo de suspensão em dias.")
			}
			return setHold(ctx, tx, actor, request, days, r.PostForm.Get("reason"))
		case "release":
			return setHold(ctx, tx, actor, request, 0, "")
		case "erase":
			if r.PostForm.Get("confirm") != "yes" {
				return invalid("Confirme a exclusão definitiva da solicitação.")
			}
			return eraseRequest(ctx, tx, actor, request, time.Now())
		case "link":
			existing, err := numericID(r.PostForm.Get("existing"))
			if err != nil {
				return err
			}
			return linkContent(ctx, tx, actor, request, h.editorial, existing, r.PostForm.Get("editorial_title"))
		default:
			return invalid("Escolha uma ação disponível.")
		}
	})
	if err != nil {
		h.actionError(w, r, id, err)
		return
	}
	if task == "erase" {
		http.Redirect(w, r, queuePath+"?removida=1", http.StatusSeeOther)
		return
	}
	allowed, err := h.store.RecipientAllowed(ctx, id, user.ID)
	if err != nil || !allowed {
		http.Redirect(w, r, queuePath, http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, requestLink(queuePath, id), http.StatusSeeOther)
}

func (h *handler) actionError(w http.ResponseWriter, r *http.Request, id int64, err error) {
	switch status := actionStatus(err); status {
	case http.StatusConflict:
		h.renderDetail(w, r, id, status, "Outra pessoa alterou esta solicitação. Confira os dados atuais e tente novamente.")
	case http.StatusUnprocessableEntity:
		h.renderDetail(w, r, id, status, err.Error())
	case http.StatusNotFound:
		h.site.Error(w, r, status, "Solicitação indisponível.")
	default:
		h.site.Error(w, r, http.StatusServiceUnavailable, "Não foi possível salvar a alteração agora.")
	}
}

func (h *handler) retention(w http.ResponseWriter, r *http.Request) {
	user := auth.Current(r)
	if user.Role != auth.Admin {
		h.site.Error(w, r, http.StatusForbidden, "Você não tem permissão para configurar a retenção.")
		return
	}
	status, message := http.StatusOK, ""
	success := r.URL.Query().Get("salvo") == "1"
	if r.Method == http.MethodPost {
		days, _ := strconv.Atoi(r.PostForm.Get("days"))
		previousDays, _ := strconv.Atoi(r.PostForm.Get("previous_days"))
		err := h.store.setRetention(r.Context(), user, r.PostForm.Get("category"), previousDays, days)
		switch {
		case err == nil:
			http.Redirect(w, r, retentionPath+"?salvo=1", http.StatusSeeOther)
			return
		case errors.Is(err, ErrDenied):
			h.site.Error(w, r, http.StatusForbidden, "Você não tem permissão para configurar a retenção.")
			return
		case errors.Is(err, ErrStale):
			status, message = http.StatusConflict, "Outra pessoa alterou este prazo. Confira o valor atual antes de salvar."
		case actionStatus(err) == http.StatusUnprocessableEntity:
			status, message = http.StatusUnprocessableEntity, err.Error()
		default:
			status, message = http.StatusServiceUnavailable, "Não foi possível salvar o prazo agora."
		}
	}
	policies, err := h.store.retention(r.Context())
	if err != nil {
		h.site.Error(w, r, http.StatusServiceUnavailable, "Não foi possível carregar os prazos agora.")
		return
	}
	h.site.Render(w, r, status, web.Meta{Title: "Retenção de dados", Admin: true, NoIndex: true},
		retentionPage(policies, auth.CSRF(r), message, success))
}

func dateLabel(value time.Time) string {
	return value.In(localTime).Format("02/01/2006, 15:04")
}
