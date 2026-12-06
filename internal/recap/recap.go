package recap

import (
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	"cricidev/site/internal/content"
	"cricidev/site/internal/web"
)

const pageSize = 24

type service struct {
	store *content.Store
	site  *web.Site
	media Media
	slots chan struct{}
}

func Register(mux *http.ServeMux, store *content.Store, site *web.Site, media Media) {
	s := &service{store: store, site: site, media: media, slots: make(chan struct{}, 2)}
	mux.HandleFunc("GET /retrospectiva", s.latest)
	mux.HandleFunc("GET /retrospectiva/{year}", s.retrospective)
	mux.HandleFunc("GET /compartilhar/eventos/{card}", s.limitCardWork(s.eventCard))
	mux.HandleFunc("GET /compartilhar/galeria/{card}", s.limitCardWork(s.mediaCard))
	mux.HandleFunc("GET /compartilhar/retrospectiva/{card}", s.limitCardWork(s.recapCard))
}

func (s *service) latest(w http.ResponseWriter, r *http.Request) {
	years, err := Years(r.Context(), s.store, s.media)
	if err != nil {
		s.unavailable(w, r)
		return
	}
	year := time.Now().In(communityTime).Year()
	if len(years) > 0 {
		year = years[0]
	}
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, yearPath(year), http.StatusFound)
}

func (s *service) retrospective(w http.ResponseWriter, r *http.Request) {
	year, ok := parseYear(r.PathValue("year"))
	if !ok {
		s.site.Error(w, r, http.StatusNotFound, "Essa retrospectiva não foi encontrada.")
		return
	}
	items, err := history(r.Context(), s.store, s.media, time.Now())
	if err != nil {
		s.unavailable(w, r)
		return
	}
	filters := r.URL.Query()
	page, _ := strconv.Atoi(filters.Get("pagina"))
	view := buildView(items, year, filters.Get("tipo"), page)
	meta := web.Meta{
		Title:       "Retrospectiva " + strconv.Itoa(year),
		Description: "Encontros, registros e projetos da comunidade Criciúma Devs no Sul de Santa Catarina.",
		Canonical:   s.site.PublicURL(yearPath(year)),
		NoIndex:     !view.hasHistory || view.filter != "" || page > 1,
	}
	if view.hasHistory {
		meta.Image = s.site.PublicURL(recapCardPath(year))
	}
	view.share = "https://api.whatsapp.com/send?" + url.Values{"text": {meta.Title + "\n" + meta.Canonical}}.Encode()
	w.Header().Set("Cache-Control", "no-store")
	s.site.Render(w, r, http.StatusOK, meta, retrospectiveBody(view))
}

func (s *service) unavailable(w http.ResponseWriter, r *http.Request) {
	s.site.Error(w, r, http.StatusServiceUnavailable, "O acervo está indisponível agora. Tente novamente em instantes.")
}

type kindOption struct {
	key, label       string
	singular, plural string
	count            int
}

var kinds = []kindOption{
	{key: "evento", label: "Eventos", singular: "evento realizado", plural: "eventos realizados"},
	{key: "foto", label: "Fotos", singular: "foto publicada", plural: "fotos publicadas"},
	{key: "video", label: "Vídeos", singular: "vídeo publicado", plural: "vídeos publicados"},
	{key: "material", label: "Materiais", singular: "material publicado", plural: "materiais publicados"},
	{key: "marco", label: "Marcos", singular: "marco da comunidade", plural: "marcos da comunidade"},
	{key: "projeto", label: "Projetos", singular: "projeto divulgado", plural: "projetos divulgados"},
}

type viewModel struct {
	year                          int
	years                         []int
	items                         []entry
	stats                         []kindOption
	hasHistory                    bool
	filter, previous, next, share string
}

func buildView(items []entry, year int, filter string, page int) viewModel {
	options := slices.Clone(kinds)
	if slices.IndexFunc(options, func(option kindOption) bool { return option.key == filter }) == -1 {
		filter = ""
	}
	view := viewModel{year: year, years: historyYears(items), filter: filter}
	var matching []entry
	for _, item := range items {
		if item.when.Year() != year {
			continue
		}
		view.hasHistory = true
		index := slices.IndexFunc(options, func(option kindOption) bool { return option.key == item.kind })
		if index >= 0 {
			options[index].count++
		}
		if filter == "" || filter == item.kind {
			matching = append(matching, item)
		}
	}
	for _, option := range options {
		if option.count > 0 {
			view.stats = append(view.stats, option)
		}
	}
	last := max(1, (len(matching)+pageSize-1)/pageSize)
	page = min(max(page, 1), last)
	first := (page - 1) * pageSize
	view.items = matching[first:min(first+pageSize, len(matching))]
	if page > 1 {
		view.previous = timelinePath(year, filter, page-1)
	}
	if page < last {
		view.next = timelinePath(year, filter, page+1)
	}
	return view
}

func timelinePath(year int, filter string, page int) string {
	query := url.Values{}
	if filter != "" {
		query.Set("tipo", filter)
	}
	if page > 1 {
		query.Set("pagina", strconv.Itoa(page))
	}
	if len(query) == 0 {
		return yearPath(year)
	}
	return yearPath(year) + "?" + query.Encode()
}

func yearPath(year int) string {
	return "/retrospectiva/" + strconv.Itoa(year)
}

func recapCardPath(year int) string {
	return "/compartilhar/retrospectiva/" + strconv.Itoa(year) + ".png"
}

func kindLabel(kind string) string {
	switch kind {
	case "evento":
		return "Evento realizado"
	case "foto":
		return "Foto"
	case "video":
		return "Vídeo"
	case "material":
		return "Material"
	case "marco":
		return "Marco"
	case "projeto":
		return "Projeto"
	default:
		return ""
	}
}
