package catalog

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"cricidev/site/internal/content"
	"cricidev/site/internal/media"
	"cricidev/site/internal/web"

	"github.com/a-h/templ"
)

type catalogServer struct {
	store *content.Store
	cache *Cache
	site  *web.Site
	media *media.Service
}

func Register(mux *http.ServeMux, store *content.Store, cache *Cache, site *web.Site, mediaService *media.Service) {
	catalog := catalogServer{store: store, cache: cache, site: site, media: mediaService}
	mux.HandleFunc("GET /projetos", catalog.projects)
	mux.HandleFunc("GET /projetos/{slug}", catalog.project)
	mux.HandleFunc("GET /ecossistema", catalog.ecosystem)
	mux.HandleFunc("GET /conhecimento", catalog.knowledge)
	mux.HandleFunc("GET /colaboradores", catalog.contributors)
	mux.HandleFunc("GET /novidades/{slug}", catalog.news)
}

func (catalog catalogServer) projects(w http.ResponseWriter, r *http.Request) {
	projects, err := catalog.store.ListPublic(r.Context(), "project")
	if err != nil {
		catalog.unavailable(w, r)
		return
	}
	projects = slices.DeleteFunc(projects, func(doc content.Document) bool {
		return doc.Fields["official"] != "true"
	})
	sortDocuments(projects)
	catalog.site.Render(w, r, http.StatusOK, web.Meta{
		Title: "Projetos oficiais", Description: "Conheça os projetos abertos do Criciúma Devs e saiba como contribuir.",
	}, projectsPage(projects, catalog.site.Links(r.Context()).WhatsApp))
}

type projectView struct {
	Doc         content.Document
	Repos       []repositoryView
	GitHub      string
	WhatsApp    string
	Unverified  bool
	Maintainers []content.Document
	Materials   []content.Document
}

func (catalog catalogServer) project(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	doc, err := catalog.store.Public(ctx, "project", r.PathValue("slug"))
	if err == nil && doc.Fields["official"] != "true" {
		err = sql.ErrNoRows
	}
	if err != nil {
		catalog.handleReadError(w, r, err)
		return
	}
	settings := catalog.site.Links(ctx)
	view := projectView{Doc: doc, GitHub: settings.GitHub, WhatsApp: settings.WhatsApp}
	names, err := repositories(doc.Fields["repositories"])
	if err != nil {
		catalog.unavailable(w, r)
		return
	}
	for _, name := range names {
		if catalog.cache == nil {
			view.Unverified = true
			break
		}
		snapshot, err := catalog.cache.snapshot(ctx, name)
		if err != nil {
			view.Unverified = true
			continue
		}
		view.Repos = append(view.Repos, snapshot)
	}
	view.Maintainers = catalog.references(ctx, "contributor", doc.Fields["maintainers"])
	view.Materials = catalog.references(ctx, "material", doc.Fields["materials"])
	catalog.site.Render(w, r, http.StatusOK, web.Meta{Title: doc.Title, Description: doc.Fields["summary"]}, projectPage(view))
}

type editorialEntry struct {
	content.Document
	Image   string
	Project string
	Event   string
}

type directoryView struct {
	Entries    []editorialEntry
	Cities     []string
	Categories []string
	Type       string
	City       string
	Category   string
}

func (catalog catalogServer) ecosystem(w http.ResponseWriter, r *http.Request) {
	records, err := catalog.store.ListPublic(r.Context(), "ecosystem")
	if err != nil {
		catalog.unavailable(w, r)
		return
	}
	sortDocuments(records)
	records = slices.DeleteFunc(records, func(doc content.Document) bool {
		fields := doc.Fields
		return fields["regional"] != "true" || fields["type"] == "comunidade" && fields["partnership"] != "true"
	})
	query := r.URL.Query()
	view := directoryView{
		Cities: distinctField(records, "city"), Categories: distinctField(records, "category"),
		Type: query.Get("tipo"), City: query.Get("cidade"), Category: query.Get("area"),
	}
	for _, doc := range records {
		fields := doc.Fields
		if (view.Type == "" || fields["type"] == view.Type) &&
			(view.City == "" || fields["city"] == view.City) &&
			(view.Category == "" || fields["category"] == view.Category) {
			view.Entries = append(view.Entries, editorialEntry{Document: doc, Image: catalog.photo(r.Context(), doc)})
		}
	}
	catalog.site.Render(w, r, http.StatusOK, web.Meta{
		Title: "Ecossistema regional", Description: "Empresas de tecnologia, instituições de ensino e comunidades parceiras do Sul de Santa Catarina.",
	}, ecosystemPage(view))
}

var materialTypes = []content.Option{
	{Value: "pdf", Label: "PDF"},
	{Value: "link", Label: "Link"},
	{Value: "article", Label: "Artigo"},
	{Value: "tutorial", Label: "Tutorial"},
}

type knowledgeView struct {
	Entries  []editorialEntry
	Topics   []string
	Type     string
	Topic    string
	Search   string
	Filtered bool
}

func (catalog catalogServer) knowledge(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	records, err := catalog.store.ListPublic(ctx, "material")
	if err != nil {
		catalog.unavailable(w, r)
		return
	}
	slices.SortStableFunc(records, func(a, b content.Document) int { return strings.Compare(b.Fields["date"], a.Fields["date"]) })
	records = slices.DeleteFunc(records, func(doc content.Document) bool { return !catalog.publicMaterial(ctx, doc) })
	query := r.URL.Query()
	search := []rune(strings.TrimSpace(query.Get("q")))
	view := knowledgeView{
		Topics: distinctField(records, "topic"), Type: query.Get("tipo"),
		Topic: query.Get("tema"), Search: string(search[:min(120, len(search))]),
	}
	view.Filtered = view.Type != "" || view.Topic != "" || view.Search != ""
	for _, doc := range records {
		fields := doc.Fields
		if !matchesMaterial(doc, view) {
			continue
		}
		entry := editorialEntry{Document: doc}
		if events := catalog.references(ctx, "event", fields["event"]); len(events) > 0 {
			entry.Event = events[0].Slug
		}
		view.Entries = append(view.Entries, entry)
	}
	catalog.site.Render(w, r, http.StatusOK, web.Meta{
		Title: "Conhecimento", Description: "Materiais de encontros, artigos e tutoriais selecionados pelo Criciúma Devs.",
	}, knowledgePage(view))
}

func matchesMaterial(doc content.Document, view knowledgeView) bool {
	fields := doc.Fields
	if (view.Type != "" && fields["kind"] != view.Type) || (view.Topic != "" && fields["topic"] != view.Topic) {
		return false
	}
	words := strings.Fields(strings.ToLower(view.Search))
	text := strings.ToLower(strings.Join([]string{doc.Title, fields["summary"], fields["author"], fields["topic"]}, " "))
	for _, word := range words {
		if !strings.Contains(text, word) {
			return false
		}
	}
	return true
}

func (catalog catalogServer) contributors(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	records, err := catalog.store.ListPublic(ctx, "contributor")
	if err != nil {
		catalog.unavailable(w, r)
		return
	}
	sortDocuments(records)
	var entries []editorialEntry
	for _, doc := range records {
		if doc.Fields["authorized"] != "true" {
			continue
		}
		entry := editorialEntry{Document: doc, Image: catalog.photo(ctx, doc)}
		if projects := catalog.references(ctx, "project", doc.Fields["project"]); len(projects) > 0 {
			entry.Project = projects[0].Slug
		}
		if events := catalog.references(ctx, "event", doc.Fields["event"]); len(events) > 0 {
			entry.Event = events[0].Slug
		}
		entries = append(entries, entry)
	}
	catalog.site.Render(w, r, http.StatusOK, web.Meta{
		Title: "Colaboradores", Description: "Conheça as contribuições de quem organiza, ensina e constrói com o Criciúma Devs.",
	}, contributorsPage(entries))
}

func (catalog catalogServer) news(w http.ResponseWriter, r *http.Request) {
	doc, err := catalog.store.Public(r.Context(), "news", r.PathValue("slug"))
	if err != nil {
		catalog.handleReadError(w, r, err)
		return
	}
	catalog.site.Render(w, r, http.StatusOK, web.Meta{Title: doc.Title, Description: doc.Fields["summary"]}, newsPage(doc))
}

func Supporters(ctx context.Context, store *content.Store, mediaService *media.Service, items []content.Document) templ.Component {
	catalog := catalogServer{store: store, media: mediaService}
	var entries []editorialEntry
	for _, doc := range items {
		if doc.Fields["authorized"] == "true" {
			entries = append(entries, editorialEntry{Document: doc, Image: catalog.photo(ctx, doc)})
		}
	}
	slices.SortStableFunc(entries, func(a, b editorialEntry) int { return compareTitles(a.Document, b.Document) })
	return supportersList(entries)
}

func (catalog catalogServer) photo(ctx context.Context, doc content.Document) string {
	slug := doc.Fields["image"]
	if slug == "" || doc.Fields["image_authorized"] != "true" || catalog.media == nil {
		return ""
	}
	image, err := catalog.store.Public(ctx, "media", slug)
	if err != nil {
		return ""
	}
	photo, err := catalog.media.Photo(ctx, image, true)
	if err != nil {
		return ""
	}
	return photo.URL
}

func (catalog catalogServer) references(ctx context.Context, kind, raw string) []content.Document {
	var out []content.Document
	for _, slug := range lines(raw) {
		doc, err := catalog.store.Public(ctx, kind, slug)
		if err == nil && catalog.approvedReference(ctx, doc) {
			out = append(out, doc)
		}
	}
	return out
}

func (catalog catalogServer) approvedReference(ctx context.Context, doc content.Document) bool {
	switch doc.Kind {
	case "project":
		return doc.Fields["official"] == "true"
	case "contributor":
		return doc.Fields["authorized"] == "true"
	case "material":
		return catalog.publicMaterial(ctx, doc)
	default:
		return true
	}
}

func (catalog catalogServer) publicMaterial(ctx context.Context, doc content.Document) bool {
	if catalog.media == nil || media.MaterialURL(doc) == "" {
		return false
	}
	visible, err := catalog.media.Visible(ctx, doc)
	return err == nil && visible
}

func distinctField(documents []content.Document, key string) []string {
	seen := make(map[string]bool)
	var values []string
	for _, doc := range documents {
		if value := doc.Fields[key]; value != "" && !seen[value] {
			values = append(values, value)
			seen[value] = true
		}
	}
	slices.SortFunc(values, func(a, b string) int { return strings.Compare(strings.ToLower(a), strings.ToLower(b)) })
	return values
}

func sortDocuments(documents []content.Document) {
	slices.SortStableFunc(documents, compareTitles)
}

func compareTitles(a, b content.Document) int {
	return strings.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title))
}

func (catalog catalogServer) unavailable(w http.ResponseWriter, r *http.Request) {
	catalog.site.Error(w, r, http.StatusServiceUnavailable, "Não foi possível carregar esta página. Tente novamente em instantes.")
}

func (catalog catalogServer) handleReadError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, sql.ErrNoRows) {
		catalog.site.Error(w, r, http.StatusNotFound, "Esta página não está disponível.")
		return
	}
	catalog.unavailable(w, r)
}

func dateLabel(date string) string {
	if stamp, err := time.Parse(time.DateOnly, date); err == nil {
		return stamp.Format("02/01/2006")
	}
	return ""
}

func repoLink(name string) string {
	return "https://github.com/" + name
}

func issueLink(name string, number int) string {
	return repoLink(name) + "/issues/" + strconv.Itoa(number)
}

func quantity(total int, singular, plural string) string {
	if total == 1 {
		return "1 " + singular
	}
	return strconv.Itoa(total) + " " + plural
}

func sectionEntries(all []editorialEntry, kinds ...string) []editorialEntry {
	var selected []editorialEntry
	for _, entry := range all {
		if slices.Contains(kinds, entry.Fields["type"]) {
			selected = append(selected, entry)
		}
	}
	return selected
}

func materialSource(doc content.Document) string {
	if doc.Fields["kind"] == "pdf" {
		return "Acervo do Criciúma Devs"
	}
	source, err := url.Parse(media.MaterialURL(doc))
	if err != nil {
		return ""
	}
	return source.Hostname()
}
