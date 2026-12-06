package media

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"cricidev/site/internal/auth"
	"cricidev/site/internal/content"
	"cricidev/site/internal/requests"
	"cricidev/site/internal/web"
)

func (s *Service) uploadGet(site *web.Site, store *content.Store, admin bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if admin && !canModerate(auth.Current(r)) {
			site.Error(w, r, http.StatusForbidden, "Você não tem acesso ao envio administrativo de mídia.")
			return
		}
		limits, err := s.uploadLimits(r.Context())
		if err != nil {
			site.Error(w, r, http.StatusServiceUnavailable, "O envio está indisponível no momento.")
			return
		}
		s.renderUpload(w, r, site, store, admin, limits, uploadInput{}, http.StatusOK, "")
	}
}

type uploadPage struct {
	Admin, Success        bool
	Action, CSRF, Message string
	Limits                UploadLimits
	Input                 uploadInput
	Events                []content.Document
}

func (s *Service) renderUpload(w http.ResponseWriter, r *http.Request, site *web.Site, store *content.Store, admin bool, limits UploadLimits, input uploadInput, status int, message string) {
	events, err := publishedEvents(r.Context(), store)
	if err != nil {
		site.Error(w, r, http.StatusServiceUnavailable, "Não foi possível carregar o formulário de mídia.")
		return
	}
	data := uploadPage{Admin: admin, Action: "/galeria/enviar", Limits: limits, Input: input, Message: message, Events: events}
	if admin {
		data.Action = "/admin/midia/enviar"
		data.CSRF = auth.CSRF(r)
	}
	data.Success = !admin && status == http.StatusOK && r.URL.Query().Get("enviado") == "1"
	data.Input.Kind = strings.TrimSpace(data.Input.Kind)
	if data.Input.Kind == "" {
		data.Input.Kind = "photo"
	}
	w.Header().Set("X-Robots-Tag", "noindex, follow")
	site.Render(w, r, status, web.Meta{Title: "Enviar registros", NoIndex: true}, uploadTemplate(data, site.Links(r.Context()).WhatsApp))
}

type reviewPage struct {
	Request  requests.Request
	Input    uploadInput
	Approved bool
	Files    []asset
	Drafts   []draftLink
	CSRF     string
}

type draftLink struct {
	Title, URL string
}

func loadReview(ctx context.Context, q content.Queries, request requests.Request) (reviewPage, error) {
	data := reviewPage{Request: request}
	if request.Type != requests.Media {
		return data, sql.ErrNoRows
	}
	var approved sql.NullInt64
	f := &data.Input
	f.Title = request.Title
	err := q.QueryRowContext(ctx, `SELECT kind,record_date,event_slug,credit,license,alt_text,summary,external_url,approved_at
		FROM media_submissions WHERE request_id=?`, request.ID).Scan(&f.Kind, &f.Date, &f.Event, &f.Credit, &f.License, &f.Alt, &f.Summary, &f.URL, &approved)
	if err != nil {
		return data, err
	}
	data.Approved = approved.Valid
	for _, id := range request.Attachments {
		a, err := lookupAsset(ctx, q, id)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return data, err
		}
		if a.requestID.Valid && a.requestID.Int64 == request.ID && !a.revokedAt.Valid {
			data.Files = append(data.Files, a)
			f.Download = f.Download || a.download
			f.Card = f.Card || a.card
		}
	}
	rows, err := q.QueryContext(ctx, `SELECT d.id,d.kind,v.title FROM media_promotion_links p
		JOIN content_documents d ON d.id=p.document_id AND d.removed_at IS NULL
		JOIN content_revisions v ON v.id=d.current_revision_id
		WHERE p.request_id=? ORDER BY d.id`, request.ID)
	if err != nil {
		return data, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var kind, title string
		if err := rows.Scan(&id, &kind, &title); err != nil {
			return data, err
		}
		data.Drafts = append(data.Drafts, draftLink{Title: title, URL: adminDocURL(kind, id)})
	}
	return data, rows.Err()
}

func (s *Service) review(site *web.Site, inbox *requests.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user := auth.Current(r)
		if !canModerate(user) {
			site.Error(w, r, http.StatusForbidden, "Você não tem acesso à moderação de mídia.")
			return
		}
		ctx := r.Context()
		id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
		request, err := inbox.Get(ctx, user, id)
		if err != nil {
			mediaError(w, r, site, err)
			return
		}
		data, err := loadReview(ctx, s.db, request)
		if err != nil {
			mediaError(w, r, site, err)
			return
		}
		data.CSRF = auth.CSRF(r)
		site.Render(w, r, http.StatusOK, web.Meta{Title: "Analisar registros"}, reviewTemplate(data))
	}
}

func adminDocURL(kind string, id int64) string {
	return "/admin/conteudo/" + kind + "/" + strconv.FormatInt(id, 10)
}

func (s *Service) promote(site *web.Site, store *content.Store, inbox *requests.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user := auth.Current(r)
		if !canModerate(user) {
			site.Error(w, r, http.StatusForbidden, "Você não tem acesso à moderação de mídia.")
			return
		}
		ctx := r.Context()
		id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
		target, err := s.createDrafts(ctx, store, inbox, user, id, r)
		if err != nil {
			var invalid promotionError
			switch {
			case errors.As(err, &invalid):
				site.Error(w, r, http.StatusUnprocessableEntity, invalid.Error())
			case errors.Is(err, sql.ErrNoRows):
				mediaError(w, r, site, err)
			default:
				log.Print("falha ao criar rascunho de mídia")
				mediaError(w, r, site, err)
			}
			return
		}
		http.Redirect(w, r, target, http.StatusSeeOther)
	}
}

type promotionError string

func (e promotionError) Error() string {
	return string(e)
}

func (s *Service) createDrafts(ctx context.Context, store *content.Store, inbox *requests.Store, user auth.User, id int64, r *http.Request) (string, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	request, err := inbox.GetTx(ctx, tx, user, id)
	if err != nil {
		return "", err
	}
	data, err := loadReview(ctx, tx, request)
	if err != nil {
		return "", err
	}
	if data.Approved || request.Status != "approved" {
		return "", promotionError("A solicitação precisa estar aprovada e ainda não ter gerado rascunhos.")
	}
	value := func(field string) string { return strings.TrimSpace(r.PostForm.Get(field)) }
	title, summary, credit, license := value("title"), value("summary"), value("credit"), value("license")
	if !flag(value("publication")) || !validUploadText(title, 120, true) || !validUploadText(summary, 1200, false) ||
		!validUploadText(credit, 160, false) || !validUploadText(license, 180, false) {
		return "", promotionError("Revise o título, os créditos, a legenda e a autorização de publicação.")
	}
	kind, dbKind := data.Input.Kind, "media"
	fields := map[string]string{"kind": kind, "summary": summary, "date": data.Input.Date, "event": data.Input.Event, "publication": "true"}
	download, card := flag(value("download")), flag(value("card"))
	if kind == "pdf" {
		dbKind = "material"
		if credit == "" || license == "" {
			return "", promotionError("O PDF precisa de autoria e licença ou autorização editorial.")
		}
		fields["author"], fields["license"] = credit, license
	} else {
		fields["credit"] = credit
	}
	var created []content.Document
	if kind == "video" {
		external := value("url")
		if !validVideo(external) {
			return "", promotionError("Informe um link público válido de vídeo.")
		}
		fields["url"] = external
		d, err := store.CreateDraftTxWithFields(ctx, tx, dbKind, title, fields, user.ID)
		if err != nil {
			return "", err
		}
		created = append(created, d)
	} else {
		chosen := r.PostForm["file"]
		if len(chosen) == 0 || len(chosen) > maxPhotos {
			return "", promotionError("Selecione os arquivos autorizados antes de preparar os rascunhos.")
		}
		available := make(map[string]asset)
		for _, a := range data.Files {
			available[a.id] = a
		}
		for i, assetID := range chosen {
			a, ok := available[assetID]
			if !ok || !a.publication || a.approvedAt.Valid || a.kind != kind || download && !a.download || card && !a.card {
				return "", promotionError("Um arquivo está indisponível ou não possui as permissões solicitadas.")
			}
			delete(available, assetID)
			fields["asset"] = assetID
			if kind == "photo" {
				alt := value("alt-" + assetID)
				if !validUploadText(alt, 200, true) {
					return "", promotionError("Descreva cada foto selecionada para leitores de tela.")
				}
				fields["alt"], fields["download"], fields["card"] = alt, strconv.FormatBool(download), strconv.FormatBool(card)
			}
			if _, err := tx.ExecContext(ctx, "UPDATE media_assets SET approved_at=unixepoch(), approved_by=?, download=?, card=? WHERE id=?", user.ID, download, card, assetID); err != nil {
				return "", err
			}
			draftTitle := title
			if len(chosen) > 1 {
				draftTitle += " · " + strconv.Itoa(i+1)
			}
			d, err := store.CreateDraftTxWithFields(ctx, tx, dbKind, draftTitle, fields, user.ID)
			if err != nil {
				return "", err
			}
			created = append(created, d)
		}
	}
	for _, doc := range created {
		if _, err := tx.ExecContext(ctx, "INSERT INTO media_promotion_links(request_id,document_id) VALUES(?,?)", id, doc.ID); err != nil {
			return "", err
		}
	}
	if _, err := tx.ExecContext(ctx, "UPDATE media_submissions SET approved_at=unixepoch(),approved_by=? WHERE request_id=?", user.ID, id); err != nil {
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	if len(created) == 1 {
		return adminDocURL(dbKind, created[0].ID), nil
	}
	return "/admin/midia/solicitacoes/" + strconv.FormatInt(id, 10), nil
}

func (s *Service) adminFile(ctx context.Context, inbox *requests.Store, user auth.User, id string) (asset, error) {
	if !canModerate(user) {
		return asset{}, sql.ErrNoRows
	}
	a, err := lookupAsset(ctx, s.db, id)
	if err != nil {
		return a, err
	}
	if a.revokedAt.Valid {
		return a, sql.ErrNoRows
	}
	if a.approvedAt.Valid {
		return a, nil
	}
	if !a.requestID.Valid {
		return a, sql.ErrNoRows
	}
	request, err := inbox.Get(ctx, user, a.requestID.Int64)
	if err != nil {
		return a, err
	}
	if request.Type != requests.Media {
		return a, sql.ErrNoRows
	}
	return a, nil
}

func (s *Service) previewFile(site *web.Site, inbox *requests.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		a, err := s.adminFile(ctx, inbox, auth.Current(r), r.PathValue("id"))
		if err != nil {
			mediaError(w, r, site, err)
			return
		}
		thumbnail := a.kind == "photo" && r.URL.Query().Get("miniatura") == "1"
		obj := a.object(thumbnail)
		mimeType, ext := a.fileType()
		disposition := "inline"
		if a.kind == "pdf" {
			disposition = "attachment"
		}
		if r.Method == "HEAD" {
			objectHeaders(w, mimeType, disposition, a.id+ext, obj.Bytes)
			return
		}
		body, err := s.OpenObject(ctx, obj)
		if err != nil {
			mediaError(w, r, site, err)
			return
		}
		defer body.Close()
		latest, err := s.adminFile(ctx, inbox, auth.Current(r), a.id)
		if err != nil || latest.backend != a.backend {
			if err == nil {
				err = sql.ErrNoRows
			}
			mediaError(w, r, site, err)
			return
		}
		objectHeaders(w, mimeType, disposition, a.id+ext, obj.Bytes)
		_ = copyExact(ctx, w, body, obj.Bytes)
	}
}

func (s *Service) revokeFile(site *web.Site, inbox *requests.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		unlock := s.LockSnapshot()
		defer unlock()
		user := auth.Current(r)
		a, err := s.adminFile(ctx, inbox, user, r.PathValue("id"))
		if err != nil {
			mediaError(w, r, site, err)
			return
		}
		if r.PostForm.Get("confirm") != "revogar" {
			site.Error(w, r, http.StatusBadRequest, "Confirme a revogação para remover o arquivo.")
			return
		}
		if err := s.revokeAsset(ctx, a.id, user.ID); err != nil {
			mediaError(w, r, site, err)
			return
		}
		if _, err := s.cleanupAssets(ctx); err != nil {
			log.Print("exclusão de arquivo revogado pendente")
		}
		http.Redirect(w, r, "/admin/midia?revogado=1", http.StatusSeeOther)
	}
}

func (s *Service) revokeAsset(ctx context.Context, id string, actor int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var role string
	if err := tx.QueryRowContext(ctx, `SELECT role FROM admins WHERE github_id=? AND active=1`, actor).Scan(&role); err != nil {
		return err
	}
	if !canModerate(auth.User{Role: role}) {
		return sql.ErrNoRows
	}
	a, err := lookupAsset(ctx, tx, id)
	if err != nil {
		return err
	}
	if a.revokedAt.Valid {
		return sql.ErrNoRows
	}
	now := time.Now()
	rows, err := tx.QueryContext(ctx, `UPDATE media_assets SET revoked_at=?, revoked_by=?
		WHERE revoked_at IS NULL AND (id=? OR (? AND sha256=? AND kind=?)) RETURNING id`,
		now.Unix(), actor, id, a.approvedAt.Valid, a.sha256, a.kind)
	if err != nil {
		return err
	}
	var revoked []string
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			rows.Close()
			return err
		}
		revoked = append(revoked, key)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, key := range revoked {
		if err := content.ApplyAssetRevocation(ctx, tx, key, actor, now); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Service) assetIndex(site *web.Site) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !canModerate(auth.Current(r)) {
			site.Error(w, r, http.StatusForbidden, "Você não tem acesso à moderação de mídia.")
			return
		}
		page := 1
		if input := r.URL.Query().Get("pagina"); input != "" {
			page, _ = strconv.Atoi(input)
		}
		if page < 1 || page > 100000 {
			site.Error(w, r, http.StatusBadRequest, "Página inválida.")
			return
		}
		rows, err := s.db.QueryContext(r.Context(), "SELECT "+assetColumns+" FROM media_assets WHERE approved_at IS NOT NULL AND revoked_at IS NULL ORDER BY approved_at DESC,id LIMIT 51 OFFSET ?", (page-1)*50)
		if err != nil {
			mediaError(w, r, site, err)
			return
		}
		var files []asset
		for rows.Next() {
			a, scanError := readAsset(rows)
			if scanError != nil {
				rows.Close()
				mediaError(w, r, site, scanError)
				return
			}
			files = append(files, a)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			mediaError(w, r, site, err)
			return
		}
		var previous, next string
		if page > 1 {
			previous = "/admin/midia?pagina=" + strconv.Itoa(page-1)
		}
		if len(files) > 50 {
			next = "/admin/midia?pagina=" + strconv.Itoa(page+1)
			files = files[:50]
		}
		site.Render(w, r, http.StatusOK, web.Meta{Title: "Arquivos de mídia"}, assetTemplate(files, auth.CSRF(r), previous, next, r.URL.Query().Get("revogado") == "1"))
	}
}

func (s *Service) uploadSettings(site *web.Site) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if auth.Current(r).Role != auth.Admin {
			site.Error(w, r, http.StatusForbidden, "Somente administradores podem alterar limites de upload.")
			return
		}
		limits, err := s.uploadLimits(r.Context())
		if err != nil {
			mediaError(w, r, site, err)
			return
		}
		site.Render(w, r, http.StatusOK, web.Meta{Title: "Limites de upload"}, limitsTemplate(limits, auth.CSRF(r), r.URL.Query().Get("salvo") == "1", ""))
	}
}

func (s *Service) saveUploadSettings(site *web.Site) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user := auth.Current(r)
		if user.Role != auth.Admin {
			site.Error(w, r, http.StatusForbidden, "Somente administradores podem alterar limites de upload.")
			return
		}
		parse := func(name string) int { n, _ := strconv.Atoi(r.PostForm.Get(name)); return n }
		limits := UploadLimits{PhotoMB: parse("photo"), PDFMB: parse("pdf"), Photos: parse("count"), TotalMB: parse("total")}
		if !limits.valid() {
			site.Render(w, r, http.StatusUnprocessableEntity, web.Meta{Title: "Limites de upload"}, limitsTemplate(limits, auth.CSRF(r), false, "Informe limites dentro dos tetos exibidos."))
			return
		}
		if err := s.updateLimits(r.Context(), limits, user.ID); err != nil {
			mediaError(w, r, site, err)
			return
		}
		http.Redirect(w, r, "/admin/uploads?salvo=1", http.StatusSeeOther)
	}
}

func (s *Service) updateLimits(ctx context.Context, l UploadLimits, actor int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO media_upload_limits(id,photo_mb,pdf_mb,photos,total_mb) VALUES(1,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET photo_mb=excluded.photo_mb,pdf_mb=excluded.pdf_mb,photos=excluded.photos,total_mb=excluded.total_mb`, l.PhotoMB, l.PDFMB, l.Photos, l.TotalMB); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO media_upload_limit_changes(actor_id,photo_mb,pdf_mb,photos,total_mb) VALUES(?,?,?,?,?)", actor, l.PhotoMB, l.PDFMB, l.Photos, l.TotalMB); err != nil {
		return err
	}
	return tx.Commit()
}
