package agenda

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"mime"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"cricidev/site/internal/content"
	"cricidev/site/internal/media"
	"cricidev/site/internal/web"
)

type handler struct {
	store *content.Store
	site  *web.Site
	files *media.Service
}

func Register(mux *http.ServeMux, store *content.Store, site *web.Site, files *media.Service) {
	h := handler{store: store, site: site, files: files}
	mux.HandleFunc("GET /eventos", h.index)
	mux.HandleFunc("GET /eventos/{slug}", h.detail)
	mux.HandleFunc("GET /eventos/{slug}/calendario.ics", h.downloadCalendar)
}

func (h handler) index(w http.ResponseWriter, r *http.Request) {
	w.Header().Add("Vary", "HX-Request, HX-History-Restore-Request")
	now := time.Now()
	filter, err := readFilters(r.URL.Query(), now)
	if err != nil {
		h.site.Error(w, r, http.StatusBadRequest, err.Error())
		return
	}
	categories, err := h.store.ListPublic(r.Context(), "category")
	if err != nil {
		h.site.Error(w, r, http.StatusInternalServerError, "Não foi possível abrir as categorias da agenda.")
		return
	}
	events, err := published(r.Context(), h.store, categories)
	if err != nil {
		h.site.Error(w, r, http.StatusInternalServerError, "Não foi possível carregar os eventos.")
		return
	}
	view := buildSchedule(filter, now, categories, events)
	if r.Header.Get("HX-Request") == "true" && r.Header.Get("HX-History-Restore-Request") != "true" {
		var html bytes.Buffer
		if err := scheduleBody(view).Render(r.Context(), &html); err != nil {
			h.site.Error(w, r, http.StatusInternalServerError, "Não foi possível atualizar a agenda.")
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "private, no-cache")
		_, _ = html.WriteTo(w)
		return
	}
	h.site.Render(w, r, http.StatusOK, web.Meta{
		Title: "Eventos | Criciúma Devs", Description: "Veja a agenda, o calendário e o histórico de encontros do Criciúma Devs e de comunidades parceiras no Sul de Santa Catarina.",
		Canonical: h.site.PublicURL("/eventos"),
	}, indexBody(view, h.site.Links(r.Context()).WhatsApp))
}

func (h handler) getEvent(w http.ResponseWriter, r *http.Request) (Event, bool) {
	ctx := r.Context()
	doc, err := h.store.Public(ctx, "event", r.PathValue("slug"))
	if errors.Is(err, sql.ErrNoRows) {
		h.site.Error(w, r, http.StatusNotFound, "Evento não encontrado.")
		return Event{}, false
	}
	if err != nil {
		h.site.Error(w, r, http.StatusInternalServerError, "Não foi possível carregar o evento.")
		return Event{}, false
	}
	category, err := h.store.Public(ctx, "category", doc.Fields["category"])
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		h.site.Error(w, r, http.StatusInternalServerError, "Não foi possível carregar a categoria do evento.")
		return Event{}, false
	}
	event, err := parseEvent(doc, category.Title)
	if err != nil {
		h.site.Error(w, r, http.StatusInternalServerError, "Não foi possível carregar as datas do evento.")
		return Event{}, false
	}
	return event, true
}

type linkedMedia struct {
	Title, URL, Alt, Credit string
	Photo                   media.Photo
}

type linkedMaterial struct {
	Title, URL, Author string
}

type detailView struct {
	Event                  Event
	Now                    time.Time
	Program                []programItem
	Speakers               []speaker
	Cover                  linkedMedia
	Media                  []linkedMedia
	Materials              []linkedMaterial
	Gallery, Downloads     string
	Share, Card, Year      string
	MediaTemporarilyHidden bool
}

func (h handler) detail(w http.ResponseWriter, r *http.Request) {
	event, ok := h.getEvent(w, r)
	if !ok {
		return
	}
	fields := event.Document.Fields
	ctx := r.Context()
	program, err := parseProgram(fields["program"])
	if err != nil {
		h.site.Error(w, r, http.StatusInternalServerError, "Não foi possível carregar a programação do evento.")
		return
	}
	speakers, err := parseSpeakers(fields["speakers"])
	if err != nil {
		h.site.Error(w, r, http.StatusInternalServerError, "Não foi possível carregar os palestrantes do evento.")
		return
	}
	canonical := h.site.PublicURL(event.URL())
	view := detailView{
		Event: event, Now: time.Now(), Program: program, Speakers: speakers,
		Share: "https://api.whatsapp.com/send?" + url.Values{"text": {event.Document.Title + "\n" + canonical}}.Encode(),
		Card:  "/compartilhar/eventos/" + event.Document.Slug + ".png",
	}
	if event.Status() == completed {
		view.Year = strconv.Itoa(event.StartsAt.Year())
	}
	if h.files != nil {
		if err := h.attachments(ctx, &view); err != nil {
			view.MediaTemporarilyHidden = true
		}
	}
	h.site.Render(w, r, http.StatusOK, web.Meta{
		Title: event.Document.Title + " | Criciúma Devs", Description: fields["summary"],
		Canonical: canonical, Image: h.site.PublicURL(view.Card), Structured: event.structured(canonical, view.Now),
	}, detailBody(view))
}

func (h handler) attachments(ctx context.Context, view *detailView) error {
	slug := view.Event.Document.Slug
	records, err := h.store.ListPublic(ctx, "media")
	if err != nil {
		return err
	}
	for _, record := range records {
		if record.Fields["event"] != slug {
			continue
		}
		visible, err := h.files.Visible(ctx, record)
		if err != nil {
			return err
		}
		if !visible {
			continue
		}
		mediaView := linkedMedia{
			Title: record.Title, URL: "/galeria/midia/" + record.Slug,
			Alt: record.Fields["alt"], Credit: record.Fields["credit"],
		}
		if record.Fields["kind"] == "photo" {
			mediaView.Photo, err = h.files.Photo(ctx, record, true)
			if err != nil {
				return err
			}
			if mediaView.Photo.Download {
				view.Downloads = "/galeria/evento/" + slug + "/fotos.zip"
			}
			if view.Event.Document.Fields["cover"] == record.Slug {
				view.Cover = mediaView
				view.Cover.Photo, err = h.files.Photo(ctx, record, false)
				if err != nil {
					return err
				}
			}
		}
		view.Gallery = "/galeria?" + url.Values{"evento": {slug}}.Encode()
		view.Media = append(view.Media, mediaView)
	}
	materials, err := h.store.ListPublic(ctx, "material")
	if err != nil {
		return err
	}
	for _, record := range materials {
		if record.Fields["event"] != slug {
			continue
		}
		visible, err := h.files.Visible(ctx, record)
		if err != nil {
			return err
		}
		if !visible {
			continue
		}
		if link := media.MaterialURL(record); link != "" {
			view.Materials = append(view.Materials, linkedMaterial{record.Title, link, record.Fields["author"]})
		}
	}
	return nil
}

func (e Event) structured(canonical string, now time.Time) any {
	fields := e.Document.Fields
	event := map[string]any{
		"@context": "https://schema.org", "@type": "Event",
		"name": e.Document.Title, "description": fields["summary"], "url": canonical,
		"startDate": e.StartsAt.Format(time.RFC3339), "endDate": e.EndsAt.Format(time.RFC3339),
	}
	if e.Status() == canceled {
		event["eventStatus"] = "https://schema.org/EventCancelled"
	} else if e.Status() == scheduled && !e.Past(now) {
		event["eventStatus"] = "https://schema.org/EventScheduled"
	}
	organizer := map[string]string{"@type": "Organization", "name": fields["organizer"]}
	if fields["organizer_url"] != "" {
		organizer["url"] = fields["organizer_url"]
	}
	event["organizer"] = organizer
	if mode := map[string]string{
		"onsite": "Offline", "online": "Online", "hybrid": "Mixed",
	}[fields["format"]]; mode != "" {
		event["eventAttendanceMode"] = "https://schema.org/" + mode + "EventAttendanceMode"
	}
	var locations []map[string]string
	if fields["place"] != "" {
		locations = append(locations, map[string]string{"@type": "Place", "name": fields["place"]})
	}
	if fields["online_url"] != "" {
		locations = append(locations, map[string]string{"@type": "VirtualLocation", "url": fields["online_url"]})
	}
	switch len(locations) {
	case 1:
		event["location"] = locations[0]
	case 2:
		event["location"] = locations
	}
	if fields["admission"] == "free" || fields["admission"] == "paid" {
		event["isAccessibleForFree"] = fields["admission"] == "free"
	}
	return event
}

func (h handler) downloadCalendar(w http.ResponseWriter, r *http.Request) {
	event, ok := h.getEvent(w, r)
	if !ok {
		return
	}
	canonical := h.site.PublicURL(event.URL())
	body := calendarText(event, canonical)
	w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": event.Document.Slug + ".ics"}))
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	if r.Method != http.MethodHead {
		_, _ = w.Write([]byte(body))
	}
}

func paragraphs(value string) []string {
	lines := strings.Split(strings.ReplaceAll(value, "\r\n", "\n"), "\n")
	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i])
	}
	return slices.DeleteFunc(lines, func(line string) bool { return line == "" })
}
