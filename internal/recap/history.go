package recap

import (
	"context"
	"errors"
	"image"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"

	"cricidev/site/internal/agenda"
	"cricidev/site/internal/content"
)

const dateLayout = "2006-01-02"

var communityTime = func() *time.Location {
	location, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		panic(err)
	}
	return location
}()

type Media interface {
	Visible(context.Context, content.Document) (bool, error)
	CardAllowed(context.Context, content.Document) (bool, error)
	CardPhoto(context.Context, content.Document) (image.Image, error)
}

type entry struct {
	kind, title, summary, url string
	photo, alt, credit        string
	when                      time.Time
	card                      bool
}

// shortcut: scans the published catalog, move pagination to SQLite if the real archive outgrows this query.
func history(ctx context.Context, store *content.Store, media Media, today time.Time) ([]entry, error) {
	events, err := agenda.Published(ctx, store)
	if err != nil {
		return nil, err
	}
	items := make([]entry, 0, len(events))
	for _, event := range events {
		if event.Status() != "completed" || event.StartsAt.Year() < 1000 || event.StartsAt.After(today) {
			continue
		}
		doc := event.Document
		items = append(items, entry{
			kind: "evento", title: doc.Title, summary: doc.Fields["summary"], url: event.URL(), when: event.StartsAt,
		})
	}

	lastDate := today.In(communityTime).Format(dateLayout)
	for _, kind := range []string{"media", "material", "milestone", "project"} {
		docs, err := store.ListPublic(ctx, kind)
		if err != nil {
			return nil, err
		}
		for _, doc := range docs {
			item := documentEntry(doc)
			if item.when.Year() < 1000 || item.when.Format(dateLayout) > lastDate {
				continue
			}
			switch kind {
			case "media", "material":
				if media == nil {
					continue
				}
				visible, err := media.Visible(ctx, doc)
				if err != nil {
					return nil, err
				}
				if !visible {
					continue
				}
			}
			items = append(items, item)
		}
	}
	slices.SortStableFunc(items, func(a, b entry) int {
		if day := strings.Compare(b.when.Format(dateLayout), a.when.Format(dateLayout)); day != 0 {
			return day
		}
		return b.when.Compare(a.when)
	})
	return items, nil
}

func documentEntry(doc content.Document) entry {
	item := entry{title: doc.Title, summary: doc.Fields["summary"]}
	date := doc.Fields["date"]
	if doc.Kind == "project" || (doc.Kind == "material" && date == "") {
		if !doc.PublishedAt.IsZero() {
			date = doc.PublishedAt.In(communityTime).Format(dateLayout)
		} else {
			date = ""
		}
	}
	item.when, _ = time.Parse(dateLayout, date)
	switch doc.Kind {
	case "media":
		item.url = "/galeria/midia/" + doc.Slug
		item.credit = doc.Fields["credit"]
		if doc.Fields["kind"] == "photo" {
			item.kind = "foto"
			item.photo = doc.Slug
			item.alt = doc.Fields["alt"]
			item.card = doc.Fields["card"] == "true"
		} else if doc.Fields["kind"] == "video" {
			item.kind = "video"
		}
	case "material":
		item.kind = "material"
		item.url = "/conhecimento#material-" + doc.Slug
		item.credit = doc.Fields["author"]
	case "milestone":
		item.kind = "marco"
		if safeLink(doc.Fields["url"]) {
			item.url = doc.Fields["url"]
		}
	case "project":
		item.kind = "projeto"
		item.url = "/projetos/" + doc.Slug
	}
	if item.kind == "" {
		return entry{}
	}
	return item
}

func Years(ctx context.Context, store *content.Store, media Media) ([]int, error) {
	items, err := history(ctx, store, media, time.Now())
	if err != nil {
		return nil, err
	}
	return historyYears(items), nil
}

func historyYears(items []entry) []int {
	var years []int
	for _, item := range items {
		year := item.when.Year()
		if len(years) == 0 || years[len(years)-1] != year {
			years = append(years, year)
		}
	}
	return years
}

func parseYear(value string) (int, bool) {
	year, err := strconv.Atoi(value)
	return year, err == nil && year >= 1000 && len(value) == 4 && strconv.Itoa(year) == value
}

func locationDate(when time.Time) string {
	months := [...]string{"janeiro", "fevereiro", "março", "abril", "maio", "junho", "julho", "agosto", "setembro", "outubro", "novembro", "dezembro"}
	return strconv.Itoa(when.Day()) + " de " + months[when.Month()-1]
}

func Kinds() []content.Kind {
	return []content.Kind{{
		Key:   "milestone",
		Label: "Marcos da retrospectiva",
		Fields: []content.Field{
			{Key: "date", Label: "Data do marco", Type: "date", Required: true},
			{Key: "summary", Label: "O que aconteceu", Type: "textarea", Required: true},
			{Key: "url", Label: "Link de referência", Type: "url"},
		},
		Validate: validateMilestone,
	}}
}

func validateMilestone(_ context.Context, doc content.Document, publishing bool) error {
	date := doc.Fields["date"]
	if date != "" || publishing {
		when, err := time.Parse(dateLayout, date)
		if err != nil || when.Year() < 1000 {
			return errors.New("informe uma data válida para o marco")
		}
	}
	if raw := doc.Fields["url"]; raw != "" && !safeLink(raw) {
		return errors.New("informe um link HTTPS válido para o marco")
	}
	return nil
}

func safeLink(raw string) bool {
	parsed, err := url.Parse(raw)
	return err == nil && parsed.Scheme == "https" && parsed.Hostname() != "" && parsed.User == nil
}
