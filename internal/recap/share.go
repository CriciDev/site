package recap

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"image"
	"image/png"
	"net/http"
	"strconv"
	"strings"
	"time"

	"cricidev/site/internal/agenda"
	"cricidev/site/internal/content"
)

type card struct {
	label, title, description, credit string
	photo                             image.Image
}

func (s *service) eventCard(w http.ResponseWriter, r *http.Request) {
	slug, ok := cardSlug(r.PathValue("card"))
	if !ok {
		s.cardNotFound(w, r)
		return
	}
	ctx := r.Context()
	doc, err := s.store.Public(ctx, "event", slug)
	if err != nil {
		s.cardError(w, r, err)
		return
	}
	when, err := agenda.ParseTime(doc.Fields["start"])
	if err != nil {
		s.unavailable(w, r)
		return
	}
	details := locationDate(when) + " de " + strconv.Itoa(when.Year())
	if place := doc.Fields["place"]; place != "" {
		details += " · " + place
	}
	if doc.Fields["status"] == "canceled" {
		details = "Cancelado · " + details
	}
	spec := card{label: "Evento", title: doc.Title, description: details}

	if cover := doc.Fields["cover"]; cover != "" && s.media != nil {
		photo, err := s.store.Public(ctx, "media", cover)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			s.unavailable(w, r)
			return
		}
		if photo.Fields["event"] == slug && s.eligiblePhoto(ctx, photo) {
			s.writeCard(w, r, spec, doc, photo)
			return
		}
	}
	var candidate content.Document
	if s.media != nil {
		photos, err := s.store.ListPublic(ctx, "media")
		if err != nil {
			s.unavailable(w, r)
			return
		}
		for _, photo := range photos {
			if photo.Fields["event"] == slug && photo.Fields["date"] > candidate.Fields["date"] && s.eligiblePhoto(ctx, photo) {
				candidate = photo
			}
		}
	}
	s.writeCard(w, r, spec, doc, candidate)
}

func (s *service) mediaCard(w http.ResponseWriter, r *http.Request) {
	slug, ok := cardSlug(r.PathValue("card"))
	if !ok {
		s.cardNotFound(w, r)
		return
	}
	ctx := r.Context()
	doc, err := s.store.Public(ctx, "media", slug)
	if err != nil {
		s.cardError(w, r, err)
		return
	}
	visible, err := s.mediaVisible(ctx, doc)
	if err != nil {
		s.unavailable(w, r)
		return
	}
	if !visible {
		s.cardNotFound(w, r)
		return
	}
	item := documentEntry(doc)
	if item.when.IsZero() {
		s.cardNotFound(w, r)
		return
	}
	spec := card{
		label:       kindLabel(item.kind),
		title:       doc.Title,
		description: locationDate(item.when) + " de " + strconv.Itoa(item.when.Year()),
		credit:      item.credit,
	}
	s.writeCard(w, r, spec, doc, doc)
}

func (s *service) recapCard(w http.ResponseWriter, r *http.Request) {
	value, ok := cardSlug(r.PathValue("card"))
	year, validYear := parseYear(value)
	if !ok || !validYear {
		s.cardNotFound(w, r)
		return
	}
	ctx := r.Context()
	items, err := history(ctx, s.store, s.media, time.Now())
	if err != nil {
		s.unavailable(w, r)
		return
	}
	if !buildView(items, year, "", 1).hasHistory {
		s.cardNotFound(w, r)
		return
	}
	var candidate content.Document
	for _, item := range items {
		if !item.card || item.when.Year() != year {
			continue
		}
		photo, err := s.store.Public(ctx, "media", item.photo)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			s.unavailable(w, r)
			return
		}
		if s.eligiblePhoto(ctx, photo) {
			candidate = photo
			break
		}
	}
	spec := card{label: "Memória da comunidade", title: "Retrospectiva " + strconv.Itoa(year)}
	s.writeCard(w, r, spec, content.Document{}, candidate)
}

func (s *service) mediaVisible(ctx context.Context, doc content.Document) (bool, error) {
	if s.media == nil {
		return false, nil
	}
	return s.media.Visible(ctx, doc)
}

func (s *service) eligiblePhoto(ctx context.Context, doc content.Document) bool {
	if s.media == nil || !cardPhotoAllowed(doc) {
		return false
	}
	allowed, err := s.media.CardAllowed(ctx, doc)
	return err == nil && allowed
}

func (s *service) limitCardWork(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		select {
		case s.slots <- struct{}{}:
			defer func() { <-s.slots }()
			next(w, r)
		default:
			w.Header().Set("Retry-After", "1")
			s.unavailable(w, r)
		}
	}
}

func (s *service) writeCard(w http.ResponseWriter, r *http.Request, spec card, source, candidate content.Document) {
	ctx := r.Context()
	var result bytes.Buffer
	if r.Method != http.MethodHead {
		original := spec
		if s.media != nil && cardPhotoAllowed(candidate) {
			spec.photo, _ = s.media.CardPhoto(ctx, candidate)
			if spec.photo != nil {
				spec.credit = candidate.Fields["credit"]
				if spec.credit == "" && source.Kind == "event" {
					spec.credit = source.Fields["media_credit"]
				}
			}
		}
		if err := encodeCard(&result, spec); err != nil {
			s.unavailable(w, r)
			return
		}
		if spec.photo != nil {
			allowed, err := s.current(ctx, candidate, true)
			if err != nil {
				s.unavailable(w, r)
				return
			}
			if !allowed {
				result.Reset()
				if err := encodeCard(&result, original); err != nil {
					s.unavailable(w, r)
					return
				}
			}
		}
	}

	if source.ID != 0 {
		allowed, err := s.current(ctx, source, false)
		if err != nil {
			s.unavailable(w, r)
			return
		}
		if !allowed {
			s.cardNotFound(w, r)
			return
		}
	}
	w.Header().Set("Content-Type", "image/png")
	if r.Method == http.MethodHead {
		w.WriteHeader(http.StatusOK)
		return
	}
	w.Header().Set("Content-Length", strconv.Itoa(result.Len()))
	_, _ = result.WriteTo(w)
}

func encodeCard(buffer *bytes.Buffer, spec card) error {
	img, err := drawCard(spec)
	if err != nil {
		return err
	}
	encoder := png.Encoder{CompressionLevel: png.BestSpeed}
	return encoder.Encode(buffer, img)
}

func (s *service) current(ctx context.Context, doc content.Document, forCard bool) (bool, error) {
	current, err := s.store.Public(ctx, doc.Kind, doc.Slug)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if current.ID != doc.ID || current.Revision != doc.Revision {
		return false, nil
	}
	if forCard {
		if !cardPhotoAllowed(current) || s.media == nil {
			return false, nil
		}
		return s.media.CardAllowed(ctx, current)
	}
	if current.Kind == "media" {
		return s.mediaVisible(ctx, current)
	}
	return true, nil
}

func cardPhotoAllowed(doc content.Document) bool {
	return doc.Fields["kind"] == "photo" && doc.Fields["publication"] == "true" && doc.Fields["card"] == "true"
}

func cardSlug(value string) (string, bool) {
	slug, ok := strings.CutSuffix(value, ".png")
	if !ok || slug == "" || len(slug) > 120 {
		return "", false
	}
	for _, c := range slug {
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' {
			return "", false
		}
	}
	return slug, true
}

func (s *service) cardError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, sql.ErrNoRows) {
		s.cardNotFound(w, r)
		return
	}
	s.unavailable(w, r)
}

func (s *service) cardNotFound(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	s.site.Error(w, r, http.StatusNotFound, "Esse card não está disponível.")
}
