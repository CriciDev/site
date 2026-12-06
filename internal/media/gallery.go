package media

import (
	"archive/zip"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"cricidev/site/internal/auth"
	"cricidev/site/internal/content"
	"cricidev/site/internal/requests"
	"cricidev/site/internal/web"
	"github.com/a-h/templ"
)

const (
	pageSize     = 12
	zipMaxPhotos = 25
	zipMaxBytes  = 64 << 20
)

func (s *Service) Register(mux *http.ServeMux, store *content.Store, site *web.Site, gate *auth.Service, inbox *requests.Store) {
	mux.HandleFunc("GET /galeria", s.gallery(store, site))
	mux.HandleFunc("GET /galeria/midia/{slug}", s.detail(store, site))
	mux.HandleFunc("GET /galeria/midia/{slug}/foto", s.servePublic(store, site, "media", "photo", false, false))
	mux.HandleFunc("GET /galeria/midia/{slug}/miniatura", s.servePublic(store, site, "media", "photo", true, false))
	mux.HandleFunc("GET /galeria/midia/{slug}/baixar", s.servePublic(store, site, "media", "photo", false, true))
	mux.HandleFunc("GET /galeria/material/{slug}/pdf", s.servePublic(store, site, "material", "pdf", false, true))
	mux.HandleFunc("GET /galeria/evento/{slug}/fotos.zip", s.downloadBundle(store, site))
	mux.HandleFunc("GET /galeria/enviar", s.uploadGet(site, store, false))
	mux.HandleFunc("POST /galeria/enviar", s.uploadPost(site, gate, store, inbox, false))
	mux.HandleFunc("GET /admin/midia", gate.Require(s.assetIndex(site)))
	mux.HandleFunc("GET /admin/midia/enviar", gate.Require(s.uploadGet(site, store, true)))
	mux.HandleFunc("POST /admin/midia/enviar", s.uploadPost(site, gate, store, inbox, true))
	mux.HandleFunc("GET /admin/midia/solicitacoes/{id}", gate.Require(s.review(site, inbox)))
	mux.HandleFunc("POST /admin/midia/solicitacoes/{id}", gate.Require(s.promote(site, store, inbox)))
	mux.HandleFunc("GET /admin/midia/quarentena/{id}", gate.Require(s.previewFile(site, inbox)))
	mux.HandleFunc("POST /admin/midia/quarentena/{id}/revogar", gate.Require(s.revokeFile(site, inbox)))
	mux.HandleFunc("GET /admin/uploads", gate.Require(s.uploadSettings(site)))
	mux.HandleFunc("POST /admin/uploads", gate.Require(s.saveUploadSettings(site)))
}

type galleryFilter struct {
	Year, Event, Kind string
	Page              int
	FromGallery       bool
}

func getFilter(q url.Values) (galleryFilter, error) {
	f := galleryFilter{Year: q.Get("ano"), Event: q.Get("evento"), Kind: q.Get("tipo"), Page: 1, FromGallery: q.Get("contexto") == "galeria"}
	if f.Year != "" {
		n, err := strconv.Atoi(f.Year)
		if err != nil || len(f.Year) != 4 || n < 1900 || n > 9999 {
			return f, errors.New("Ano inválido.")
		}
	}
	if f.Event != "" && (len(f.Event) > 100 || !slugFormat.MatchString(f.Event)) {
		return f, errors.New("Evento inválido.")
	}
	if f.Kind != "" && f.Kind != "photo" && f.Kind != "video" {
		return f, errors.New("Tipo de mídia inválido.")
	}
	if q.Has("pagina") {
		p, err := strconv.Atoi(q.Get("pagina"))
		if err != nil || p < 1 || p > 100000 {
			return f, errors.New("Página inválida.")
		}
		f.Page = p
	}
	return f, nil
}

func (f galleryFilter) query() string {
	q := make(url.Values)
	if f.Year != "" {
		q.Set("ano", f.Year)
	}
	if f.Event != "" {
		q.Set("evento", f.Event)
	}
	if f.Kind != "" {
		q.Set("tipo", f.Kind)
	}
	if f.Page > 1 {
		q.Set("pagina", strconv.Itoa(f.Page))
	}
	if len(q) == 0 {
		return ""
	}
	return "?" + q.Encode()
}

func (f galleryFilter) matches(doc content.Document) bool {
	return (f.Year == "" || strings.HasPrefix(doc.Fields["date"], f.Year+"-")) &&
		(f.Event == "" || doc.Fields["event"] == f.Event) &&
		(f.Kind == "" || doc.Fields["kind"] == f.Kind)
}

func (f galleryFilter) detailQuery() string {
	query := f.query()
	if !f.FromGallery {
		return query
	}
	if query == "" {
		return "?contexto=galeria"
	}
	return query + "&contexto=galeria"
}

type galleryItem struct {
	Content   content.Document
	Thumbnail Photo
	Download  bool
}

func (i galleryItem) Date() string {
	value, err := time.Parse(time.DateOnly, i.Content.Fields["date"])
	if err != nil {
		return ""
	}
	return value.Format("02/01/2006")
}

const mediaDate = `json_extract(r.fields_json, '$.date')`
const mediaKind = `json_extract(r.fields_json, '$.kind')`
const publicGallery = ` FROM content_documents d
	JOIN content_revisions r ON r.id = d.public_revision_id
	LEFT JOIN media_assets a ON a.id = json_extract(r.fields_json, '$.asset')
		AND a.kind = 'photo' AND a.publication = 1 AND a.approved_at IS NOT NULL AND a.revoked_at IS NULL
	WHERE d.kind = 'media' AND d.removed_at IS NULL AND r.state = 'published'
		AND json_extract(r.fields_json, '$.publication') = 'true' AND ` + mediaDate + ` >= '1900-01-01'
		AND (` + mediaKind + ` = 'video' OR (` + mediaKind + ` = 'photo' AND a.id IS NOT NULL))`
const galleryFilters = `
	AND (:year = '' OR substr(` + mediaDate + `, 1, 4) = :year)
	AND (:event = '' OR json_extract(r.fields_json, '$.event') = :event)
	AND (:kind = '' OR ` + mediaKind + ` = :kind)`

func (f galleryFilter) queryParams() []any {
	return []any{sql.Named("year", f.Year), sql.Named("event", f.Event), sql.Named("kind", f.Kind)}
}

func (s *Service) galleryItems(ctx context.Context, f galleryFilter) ([]galleryItem, error) {
	args := append(f.queryParams(), sql.Named("offset", (f.Page-1)*pageSize), sql.Named("limit", pageSize+1))
	rows, err := s.db.QueryContext(ctx, `
		SELECT d.slug, r.title, `+mediaDate+`, coalesce(json_extract(r.fields_json, '$.alt'), ''),
			coalesce(a.thumbnail_width, 0), coalesce(a.thumbnail_height, 0)`+publicGallery+galleryFilters+
		` ORDER BY `+mediaDate+` DESC, d.slug LIMIT :limit OFFSET :offset`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []galleryItem
	for rows.Next() {
		var item galleryItem
		var date, alt string
		if err := rows.Scan(&item.Content.Slug, &item.Content.Title, &date, &alt, &item.Thumbnail.Width, &item.Thumbnail.Height); err != nil {
			return nil, err
		}
		item.Content.Fields = map[string]string{"date": date, "alt": alt}
		if item.Thumbnail.Width != 0 {
			item.Thumbnail.URL = mediaURL(item.Content.Slug) + "/miniatura"
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Service) galleryYears(ctx context.Context) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT substr(`+mediaDate+`, 1, 4) AS year`+publicGallery+` ORDER BY year DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var years []string
	for rows.Next() {
		var year string
		if err := rows.Scan(&year); err != nil {
			return nil, err
		}
		years = append(years, year)
	}
	return years, rows.Err()
}

func (s *Service) galleryNeighbours(ctx context.Context, f galleryFilter, doc content.Document) (previous, next string, err error) {
	args := append(f.queryParams(), sql.Named("date", doc.Fields["date"]), sql.Named("slug", doc.Slug))
	err = s.db.QueryRowContext(ctx, `WITH gallery AS (
		SELECT d.slug, `+mediaDate+` AS date`+publicGallery+galleryFilters+`
	) SELECT
		coalesce((SELECT slug FROM gallery WHERE date > :date OR (date = :date AND slug < :slug)
			ORDER BY date, slug DESC LIMIT 1), ''),
		coalesce((SELECT slug FROM gallery WHERE date < :date OR (date = :date AND slug > :slug)
			ORDER BY date DESC, slug LIMIT 1), '')`, args...).Scan(&previous, &next)
	return previous, next, err
}

type galleryPage struct {
	Filter                                          galleryFilter
	Items                                           []galleryItem
	Years                                           []string
	Events                                          []content.Document
	EventTitle, EventCredit, Bundle, Previous, Next string
	BundlePartial                                   bool
}

func (s *Service) gallery(store *content.Store, site *web.Site) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		filter, err := getFilter(r.URL.Query())
		if err != nil {
			site.Error(w, r, http.StatusBadRequest, err.Error())
			return
		}
		items, err := s.galleryItems(r.Context(), filter)
		if err != nil {
			site.Error(w, r, http.StatusServiceUnavailable, "A galeria está indisponível. Tente novamente mais tarde.")
			return
		}
		years, err := s.galleryYears(r.Context())
		if err != nil {
			site.Error(w, r, http.StatusServiceUnavailable, "Não foi possível carregar os anos da galeria.")
			return
		}
		events, err := publishedEvents(r.Context(), store)
		if err != nil {
			site.Error(w, r, http.StatusServiceUnavailable, "Não foi possível carregar os filtros da galeria.")
			return
		}
		data := galleryPage{Filter: filter, Years: years, Events: events}
		data.Filter.FromGallery = true
		if filter.Event != "" {
			for _, event := range events {
				if filter.Event != event.Slug {
					continue
				}
				data.EventTitle, data.EventCredit = event.Title, event.Fields["media_credit"]
				bundle, total, err := s.bundleAssets(r.Context(), event.Slug)
				if err != nil {
					site.Error(w, r, http.StatusServiceUnavailable, "Não foi possível carregar os downloads do evento.")
					return
				}
				if len(bundle) > 0 {
					data.Bundle = "/galeria/evento/" + event.Slug + "/fotos.zip"
					data.BundlePartial = len(bundle) < total
				}
				break
			}
			if data.EventTitle == "" {
				mediaError(w, r, site, sql.ErrNoRows)
				return
			}
		}
		if len(items) == 0 && filter.Page > 1 {
			site.Error(w, r, http.StatusNotFound, "Esta página da galeria não está disponível.")
			return
		}
		data.Items = items[:min(pageSize, len(items))]
		if filter.Page > 1 {
			prev := filter
			prev.Page--
			data.Previous = "/galeria" + prev.query()
		}
		if len(items) > pageSize {
			next := filter
			next.Page++
			data.Next = "/galeria" + next.query()
		}
		meta := web.Meta{Title: "Galeria", Description: "Fotos e registros de encontros da comunidade Criciúma Devs no Sul de Santa Catarina."}
		if data.EventTitle != "" {
			meta.Title = "Galeria de " + data.EventTitle
			meta.Canonical = site.PublicURL("/galeria?evento=" + url.QueryEscape(filter.Event))
		}
		site.Render(w, r, http.StatusOK, meta, galleryTemplate(data, site.Links(r.Context()).WhatsApp))
	}
}

func publishedEvents(ctx context.Context, store *content.Store) ([]content.Document, error) {
	events, err := store.ListPublic(ctx, "event")
	if err != nil {
		return nil, err
	}
	slices.SortFunc(events, func(a, b content.Document) int {
		return strings.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title))
	})
	return events, nil
}

type detailPage struct {
	Item                                                               galleryItem
	Main                                                               Photo
	EventTitle, EventCredit, Previous, Next, List, ShareWhatsApp, Card string
}

func (d detailPage) imageSources() templ.Attributes {
	thumb := d.Item.Thumbnail
	if thumb.Width <= 0 || d.Main.Width <= thumb.Width {
		return nil
	}
	return templ.Attributes{
		"srcset": fmt.Sprintf("%s %dw, %s %dw", thumb.URL, thumb.Width, d.Main.URL, d.Main.Width),
		"sizes":  "(max-width: 48rem) 92vw, 960px",
	}
}

func (s *Service) detail(store *content.Store, site *web.Site) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		filter, err := getFilter(r.URL.Query())
		if err != nil {
			site.Error(w, r, http.StatusBadRequest, err.Error())
			return
		}
		ctx := r.Context()
		doc, err := store.Public(ctx, "media", r.PathValue("slug"))
		if err != nil {
			mediaError(w, r, site, err)
			return
		}
		visible, err := s.Visible(ctx, doc)
		if err != nil || !visible {
			if err == nil {
				err = sql.ErrNoRows
			}
			mediaError(w, r, site, err)
			return
		}
		if !filter.matches(doc) {
			filter = galleryFilter{Page: 1}
		}
		data := detailPage{
			Item:          galleryItem{Content: doc},
			ShareWhatsApp: "https://wa.me/?text=" + url.QueryEscape(site.PublicURL(mediaURL(doc.Slug))),
			Card:          "/compartilhar/galeria/" + doc.Slug + ".png",
		}
		if doc.Fields["kind"] == "photo" {
			data.Main, err = s.Photo(ctx, doc, false)
			if err != nil {
				mediaError(w, r, site, err)
				return
			}
			data.Item.Thumbnail, err = s.Photo(ctx, doc, true)
			if err != nil {
				mediaError(w, r, site, err)
				return
			}
			data.Item.Download = data.Main.Download
		}
		if event := doc.Fields["event"]; event != "" {
			e, err := store.Public(ctx, "event", event)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				mediaError(w, r, site, err)
				return
			}
			data.EventTitle, data.EventCredit = e.Title, e.Fields["media_credit"]
			if errors.Is(err, sql.ErrNoRows) {
				filter.Event = ""
			} else if !filter.FromGallery && filter.Year == "" && filter.Event == "" && filter.Kind == "" {
				filter.Event = event
			}
		}
		data.List = "/galeria" + filter.query()
		previous, next, err := s.galleryNeighbours(ctx, filter, doc)
		if err != nil {
			mediaError(w, r, site, err)
			return
		}
		detailFilter := filter
		detailFilter.Page = 1
		if previous != "" {
			data.Previous = mediaURL(previous) + detailFilter.detailQuery()
		}
		if next != "" {
			data.Next = mediaURL(next) + detailFilter.detailQuery()
		}
		site.Render(w, r, http.StatusOK, web.Meta{
			Title: doc.Title, Description: doc.Fields["summary"], Image: data.Card,
		}, detailTemplate(data))
	}
}

func mediaError(w http.ResponseWriter, r *http.Request, site *web.Site, err error) {
	if errors.Is(err, sql.ErrNoRows) {
		site.Error(w, r, http.StatusNotFound, "Este registro não está disponível.")
		return
	}
	site.Error(w, r, http.StatusServiceUnavailable, "Não foi possível carregar o registro. Tente novamente mais tarde.")
}

func (s *Service) publishedFile(ctx context.Context, store *content.Store, slug, group, kind string, download bool) (content.Document, asset, error) {
	doc, err := store.Public(ctx, group, slug)
	if err != nil {
		return doc, asset{}, err
	}
	if doc.Fields["kind"] != kind || !flag(doc.Fields["publication"]) || kind == "photo" && download && !flag(doc.Fields["download"]) {
		return doc, asset{}, sql.ErrNoRows
	}
	a, err := lookupAsset(ctx, s.db, doc.Fields["asset"])
	if err != nil {
		return doc, a, err
	}
	if !a.usable(kind) || kind == "photo" && download && !a.download {
		return doc, a, sql.ErrNoRows
	}
	return doc, a, nil
}

func (s *Service) servePublic(store *content.Store, site *web.Site, group, kind string, thumbnail, download bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		slug := r.PathValue("slug")
		doc, a, err := s.publishedFile(ctx, store, slug, group, kind, download)
		if err != nil {
			mediaError(w, r, site, err)
			return
		}
		obj := a.object(thumbnail)
		mimeType, extension := a.fileType()
		disposition := "inline"
		if download {
			disposition = "attachment"
		}
		if r.Method == "HEAD" {
			objectHeaders(w, mimeType, disposition, doc.Slug+extension, obj.Bytes)
			return
		}
		body, err := s.OpenObject(ctx, obj)
		if err != nil {
			mediaError(w, r, site, err)
			return
		}
		defer body.Close()
		latest, active, err := s.publishedFile(ctx, store, slug, group, kind, download)
		if err != nil || latest.Revision != doc.Revision || active.id != a.id {
			if err == nil {
				err = sql.ErrNoRows
			}
			mediaError(w, r, site, err)
			return
		}
		objectHeaders(w, mimeType, disposition, doc.Slug+extension, obj.Bytes)
		_ = copyExact(ctx, w, body, obj.Bytes)
	}
}

func (a asset) fileType() (string, string) {
	if a.kind == "pdf" {
		return "application/pdf", ".pdf"
	}
	return "image/jpeg", ".jpg"
}

func objectHeaders(w http.ResponseWriter, mimeType, disposition, name string, bytes int64) {
	h := w.Header()
	h.Set("Content-Type", mimeType)
	h.Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": name}))
	if bytes >= 0 {
		h.Set("Content-Length", strconv.FormatInt(bytes, 10))
	}
	h.Set("Cache-Control", "private, no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "sandbox; default-src 'none'; frame-ancestors 'none'")
}

type bundleItem struct {
	doc   content.Document
	asset asset
}

func (s *Service) bundleAssets(ctx context.Context, slug string) ([]bundleItem, int, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT d.slug, r.id,
		coalesce(json_extract(r.fields_json, '$.credit'), ''), coalesce(json_extract(r.fields_json, '$.download'), ''),
		a.id, a.backend, a.byte_size, a.download, count(*) OVER ()`+publicGallery+`
		AND `+mediaKind+` = 'photo' AND json_extract(r.fields_json, '$.event') = ? ORDER BY r.id DESC`, slug)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var selected []bundleItem
	var size int64
	total := 0
	for rows.Next() {
		var doc content.Document
		var a asset
		var credit, download string
		if err := rows.Scan(&doc.Slug, &doc.Revision, &credit, &download, &a.id, &a.backend, &a.bytes, &a.download, &total); err != nil {
			return nil, 0, err
		}
		if !flag(download) || !a.download || size+a.bytes > zipMaxBytes {
			continue
		}
		doc.Fields = map[string]string{"credit": credit}
		size += a.bytes
		selected = append(selected, bundleItem{doc, a})
		if len(selected) == zipMaxPhotos {
			break
		}
	}
	return selected, total, rows.Err()
}

func (s *Service) downloadBundle(store *content.Store, site *web.Site) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		event, err := store.Public(ctx, "event", r.PathValue("slug"))
		if err != nil {
			mediaError(w, r, site, err)
			return
		}
		items, total, err := s.bundleAssets(ctx, event.Slug)
		if err != nil || len(items) == 0 {
			if err == nil {
				err = sql.ErrNoRows
			}
			mediaError(w, r, site, err)
			return
		}
		if r.Method == http.MethodHead {
			objectHeaders(w, "application/zip", "attachment", event.Slug+"-fotos.zip", -1)
			return
		}
		if !s.allowTransfer("zip", r.RemoteAddr, time.Now()) {
			w.Header().Set("Retry-After", "600")
			site.Error(w, r, http.StatusTooManyRequests, "Muitos pedidos de download. Aguarde alguns minutos.")
			return
		}
		select {
		case s.slots <- struct{}{}:
			defer func() { <-s.slots }()
		default:
			w.Header().Set("Retry-After", "15")
			site.Error(w, r, http.StatusServiceUnavailable, "Estamos processando outros arquivos. Tente novamente em instantes.")
			return
		}
		file, err := os.CreateTemp(s.localDir, ".event-zip-")
		if err != nil {
			mediaError(w, r, site, err)
			return
		}
		defer os.Remove(file.Name())
		defer file.Close()
		if err := s.buildBundle(ctx, zip.NewWriter(file), event, items, total); err != nil {
			mediaError(w, r, site, err)
			return
		}
		current, err := store.Public(ctx, "event", event.Slug)
		if err != nil || current.Revision != event.Revision {
			site.Error(w, r, http.StatusConflict, "O evento foi atualizado. Reabra a galeria para solicitar outro arquivo.")
			return
		}
		for _, item := range items {
			doc, a, err := s.publishedFile(ctx, store, item.doc.Slug, "media", "photo", true)
			if err != nil || doc.Revision != item.doc.Revision || a.id != item.asset.id {
				site.Error(w, r, http.StatusConflict, "As permissões das fotos foram atualizadas. Reabra a galeria para solicitar outro arquivo.")
				return
			}
		}
		size, err := file.Seek(0, io.SeekEnd)
		if err != nil {
			mediaError(w, r, site, err)
			return
		}
		if _, err := file.Seek(0, io.SeekStart); err != nil {
			mediaError(w, r, site, err)
			return
		}
		objectHeaders(w, "application/zip", "attachment", event.Slug+"-fotos.zip", size)
		_ = copyExact(ctx, w, file, size)
	}
}

func (s *Service) buildBundle(ctx context.Context, archive *zip.Writer, event content.Document, items []bundleItem, total int) error {
	var credits strings.Builder
	fmt.Fprintf(&credits, "Fotos de %s\n", event.Title)
	if event.Fields["media_credit"] != "" {
		fmt.Fprintf(&credits, "Crédito do evento: %s\n", event.Fields["media_credit"])
	}
	fmt.Fprintf(&credits, "Inclui %d de %d fotos publicadas. A seleção depende da autorização e dos limites do arquivo ZIP.\n\n", len(items), total)
	for _, item := range items {
		obj := item.asset.object(false)
		body, err := s.OpenObject(ctx, obj)
		if err != nil {
			return err
		}
		name := item.doc.Slug + ".jpg"
		entry, err := archive.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
		if err == nil {
			err = copyExact(ctx, entry, body, obj.Bytes)
		}
		closeError := body.Close()
		if err != nil || closeError != nil {
			return errors.Join(err, closeError)
		}
		credit := item.doc.Fields["credit"]
		if credit == "" {
			credit = "crédito não informado"
		}
		fmt.Fprintf(&credits, "%s — %s\n", name, credit)
	}
	creditFile, err := archive.Create("creditos.txt")
	if err != nil {
		return err
	}
	if _, err := creditFile.Write([]byte(credits.String())); err != nil {
		return err
	}
	return archive.Close()
}
