package content

import (
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"cricidev/site/internal/auth"
	"cricidev/site/internal/web"
)

type admin struct {
	store *Store
	site  *web.Site
}

func Register(mux *http.ServeMux, store *Store, gate *auth.Service, site *web.Site) {
	h := admin{store: store, site: site}
	mux.HandleFunc("GET /admin/conteudo", gate.Require(h.index))
	mux.HandleFunc("GET /admin/conteudo/{kind}", gate.Require(h.kind))
	mux.HandleFunc("POST /admin/conteudo/{kind}", limitForm(gate.Require(h.create)))
	mux.HandleFunc("GET /admin/conteudo/{kind}/{id}", gate.Require(h.edit))
	mux.HandleFunc("POST /admin/conteudo/{kind}/{id}", limitForm(gate.Require(h.change)))
	mux.HandleFunc("GET /admin/conteudo/{kind}/{id}/revisoes/{revision}", gate.Require(h.preview))
	mux.HandleFunc("GET /admin/aprovacoes", gate.Require(h.approvals))
}

func limitForm(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 128<<10)
		next(w, r)
	}
}

func canEdit(role, kind string) bool {
	switch role {
	case auth.Admin:
		return true
	case auth.Organizer:
		return canPublish(role, kind) || kind == "milestone"
	case auth.Editor:
		switch kind {
		case "event", "category", "media", "material", "milestone", "project", "ecosystem", "contributor", "partner", "news":
			return true
		}
	}
	return false
}

func canPublish(role, kind string) bool {
	if role == auth.Admin {
		return true
	}
	return role == auth.Organizer && (kind == "event" || kind == "category" || kind == "media" || kind == "material")
}

func adminMeta(title string) web.Meta {
	return web.Meta{Title: title, NoIndex: true, Admin: true}
}

func (h admin) authorizedKind(w http.ResponseWriter, r *http.Request) (Kind, bool) {
	kind, ok := h.store.kinds[r.PathValue("kind")]
	if !ok {
		h.site.Error(w, r, http.StatusNotFound, "Tipo de conteúdo não encontrado.")
	} else if !canEdit(auth.Current(r).Role, kind.Key) {
		h.site.Error(w, r, http.StatusForbidden, "Você não pode editar este tipo de conteúdo.")
		return Kind{}, false
	}
	return kind, ok
}

func (h admin) index(w http.ResponseWriter, r *http.Request) {
	h.site.Render(w, r, http.StatusOK, adminMeta("Conteúdo"), contentIndex(h.editableKinds(auth.Current(r).Role)))
}

func (h admin) editableKinds(role string) []Kind {
	var kinds []Kind
	for _, spec := range h.store.kinds {
		if canEdit(role, spec.Key) {
			kinds = append(kinds, spec)
		}
	}
	slices.SortFunc(kinds, func(a, b Kind) int { return strings.Compare(a.Label, b.Label) })
	return kinds
}

func (h admin) approvals(w http.ResponseWriter, r *http.Request) {
	kinds := h.editableKinds(auth.Current(r).Role)
	keys := make([]string, 0, len(kinds))
	labels := make(map[string]string, len(kinds))
	for _, kind := range kinds {
		keys = append(keys, kind.Key)
		labels[kind.Key] = kind.Label
	}
	documents, err := h.listing(r, keys, true)
	if err != nil {
		h.problem(w, r, err)
		return
	}
	h.site.Render(w, r, http.StatusOK, adminMeta("Fila de revisão"), approvalList(documents, labels))
}

func (h admin) kind(w http.ResponseWriter, r *http.Request) {
	kind, ok := h.authorizedKind(w, r)
	if ok {
		h.kindPage(w, r, kind, "", "", "", http.StatusOK)
	}
}

func (h admin) kindPage(w http.ResponseWriter, r *http.Request, kind Kind, title, slug, problem string, status int) {
	documents, err := h.listing(r, []string{kind.Key}, false)
	if err != nil {
		h.problem(w, r, err)
		return
	}
	h.site.Render(w, r, status, adminMeta(kind.Label), documentList(kind, documents, auth.CSRF(r), title, slug, problem))
}

func (h admin) create(w http.ResponseWriter, r *http.Request) {
	kind, ok := h.authorizedKind(w, r)
	if !ok {
		return
	}
	title, slug := r.PostFormValue("title"), strings.TrimSpace(r.PostFormValue("slug"))
	tx, err := h.store.db.BeginTx(r.Context(), nil)
	if err != nil {
		h.problem(w, r, err)
		return
	}
	defer tx.Rollback()
	document, err := h.store.createDraft(r.Context(), tx, Document{Kind: kind.Key, Title: title, Slug: slug}, auth.Current(r).ID, "create")
	if err != nil {
		_ = tx.Rollback()
		var invalid fieldError
		if errors.As(err, &invalid) {
			h.kindPage(w, r, kind, title, slug, invalid.Error(), http.StatusUnprocessableEntity)
		} else {
			h.problem(w, r, err)
		}
		return
	}
	if err := tx.Commit(); err != nil {
		h.problem(w, r, err)
		return
	}
	http.Redirect(w, r, editURL(document), http.StatusSeeOther)
}

func idFromPath(r *http.Request, name string) int64 {
	id, _ := strconv.ParseInt(r.PathValue(name), 10, 64)
	return id
}

func editURL(d Document) string {
	return "/admin/conteudo/" + d.Kind + "/" + strconv.FormatInt(d.ID, 10)
}

func previewURL(d Document, revision int64) string {
	return editURL(d) + "/revisoes/" + strconv.FormatInt(revision, 10)
}

func (h admin) edit(w http.ResponseWriter, r *http.Request) {
	kind, ok := h.authorizedKind(w, r)
	if !ok {
		return
	}
	document, err := current(r.Context(), h.store.db, kind.Key, idFromPath(r, "id"))
	if err != nil {
		h.problem(w, r, err)
		return
	}
	h.editPage(w, r, kind, document, document, "", http.StatusOK)
}

func (h admin) editPage(w http.ResponseWriter, r *http.Request, kind Kind, current, form Document, problem string, status int) {
	history, err := h.store.history(r.Context(), current.ID)
	if err != nil {
		h.problem(w, r, err)
		return
	}
	publication, err := h.store.PublicID(r.Context(), kind.Key, current.ID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		h.problem(w, r, err)
		return
	}
	role := auth.Current(r).Role
	choices, err := h.referenceOptions(r.Context(), kind, current)
	if err != nil {
		h.problem(w, r, err)
		return
	}
	h.site.Render(w, r, status, adminMeta("Editar conteúdo"), editorPage(kind, current, form, publication, history,
		choices, auth.CSRF(r), canPublish(role, kind.Key), role == auth.Admin, problem))
}

func (h admin) change(w http.ResponseWriter, r *http.Request) {
	kind, ok := h.authorizedKind(w, r)
	if !ok {
		return
	}
	user := auth.Current(r)
	action := r.PostFormValue("action")
	id := idFromPath(r, "id")
	expected, _ := strconv.ParseInt(r.PostFormValue("revision"), 10, 64)
	input := change{Action: action, Title: r.PostFormValue("title"), Reason: r.PostFormValue("reason")}
	if action != "save" && action != "review" && action != "duplicate" && action != "duplicate-public" &&
		!canPublish(user.Role, kind.Key) {
		h.site.Error(w, r, http.StatusForbidden, "Você não pode executar esta ação editorial.")
		return
	}
	var err error
	switch action {
	case "remove":
		if user.Role != auth.Admin {
			h.site.Error(w, r, http.StatusForbidden, "A remoção definitiva exige permissão administrativa.")
			return
		}
		if r.PostFormValue("confirm") != "REMOVER" {
			h.site.Error(w, r, http.StatusUnprocessableEntity, "Confirme a remoção definitiva digitando REMOVER.")
			return
		}
		err = h.store.remove(r.Context(), kind.Key, id, expected, user.ID)
		if err == nil {
			http.Redirect(w, r, "/admin/conteudo/"+kind.Key, http.StatusSeeOther)
			return
		}
	case "duplicate", "duplicate-public":
		var copy Document
		copy, err = h.store.duplicate(r.Context(), kind.Key, id, expected, user.ID, action == "duplicate-public")
		if err == nil {
			http.Redirect(w, r, editURL(copy), http.StatusSeeOther)
			return
		}
	default:
		input.RestoreFrom, _ = strconv.ParseInt(r.PostFormValue("restore_from"), 10, 64)
		input.EventMaterialOnly = user.Role == auth.Organizer && kind.Key == "material"
		input.Fields = make(map[string]string, len(kind.Fields))
		for _, field := range kind.Fields {
			input.Fields[field.Key] = r.PostFormValue("field_" + field.Key)
		}
		err = h.store.update(r.Context(), kind.Key, id, expected, user.ID, input)
		if err == nil {
			http.Redirect(w, r, editURL(Document{Kind: kind.Key, ID: id}), http.StatusSeeOther)
			return
		}
	}
	var invalid fieldError
	if errors.As(err, &invalid) {
		document, err := current(r.Context(), h.store.db, kind.Key, id)
		if err != nil {
			h.problem(w, r, err)
			return
		}
		form := document
		if action == "save" || action == "review" || action == "publish" {
			form.Title, form.Fields = input.Title, input.Fields
		}
		h.editPage(w, r, kind, document, form, invalid.Error(), http.StatusUnprocessableEntity)
		return
	}
	h.problem(w, r, err)
}

func (h admin) preview(w http.ResponseWriter, r *http.Request) {
	kind, ok := h.authorizedKind(w, r)
	if !ok {
		return
	}
	id := idFromPath(r, "id")
	document, err := current(r.Context(), h.store.db, kind.Key, id)
	if err != nil {
		h.problem(w, r, err)
		return
	}
	snapshot, err := revision(r.Context(), h.store.db, kind.Key, id, idFromPath(r, "revision"))
	if err != nil {
		h.problem(w, r, err)
		return
	}
	h.site.Render(w, r, http.StatusOK, adminMeta("Prévia editorial"), revisionPreview(kind, document, snapshot, auth.CSRF(r),
		canPublish(auth.Current(r).Role, kind.Key)))
}

func (h admin) problem(w http.ResponseWriter, r *http.Request, err error) {
	var input fieldError
	switch {
	case errors.Is(err, sql.ErrNoRows):
		h.site.Error(w, r, http.StatusNotFound, "Conteúdo ou revisão indisponível.")
	case errors.Is(err, errStale):
		h.site.Error(w, r, http.StatusConflict, errStale.Error())
	case errors.Is(err, errMaterialScope):
		h.site.Error(w, r, http.StatusForbidden, errMaterialScope.Error())
	case errors.As(err, &input):
		h.site.Error(w, r, http.StatusBadRequest, input.Error())
	default:
		h.site.Error(w, r, http.StatusInternalServerError, "Não foi possível concluir esta ação editorial.")
	}
}

func stateLabel(state string) string {
	switch state {
	case Draft:
		return "Rascunho"
	case Review:
		return "Em revisão"
	case Published:
		return "Publicado"
	case Archived:
		return "Despublicado"
	}
	return "Removido"
}

func actionLabel(action string) string {
	switch action {
	case "create":
		return "Rascunho criado"
	case "review":
		return "Enviado para revisão"
	case "publish":
		return "Publicado"
	case "return":
		return "Devolvido à edição"
	case "unpublish":
		return "Despublicado"
	case "restore":
		return "Restaurado como rascunho"
	case "duplicate":
		return "Duplicado como rascunho"
	default:
		return "Rascunho salvo"
	}
}
