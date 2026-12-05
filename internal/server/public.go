package server

import (
	"context"
	"database/sql"
	"encoding/xml"
	"errors"
	"net/http"
	"net/mail"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"cricidev/site/internal/agenda"
	"cricidev/site/internal/catalog"
	"cricidev/site/internal/content"
	"cricidev/site/internal/recap"
	"cricidev/site/internal/web"
	"cricidev/site/pages/home"
	"cricidev/site/pages/layout"
)

func SiteKinds() []content.Kind {
	return []content.Kind{
		{
			Key: "settings", Label: "Canais e apresentação",
			Fields: []content.Field{
				{Key: "whatsapp", Label: "Convite público do WhatsApp", Type: "url"},
				{Key: "email", Label: "E-mail público de contato", Type: "text"},
				{Key: "intro", Label: "Apresentação na home", Type: "textarea"},
			},
			Validate: validateSiteSettings,
		},
		{
			Key: "policy", Label: "Conduta e privacidade",
			Fields: []content.Field{
				{Key: "summary", Label: "Resumo público", Type: "text", Required: true},
				{Key: "body", Label: "Texto aprovado pelos responsáveis", Type: "textarea", Required: true},
			},
			Validate: func(_ context.Context, doc content.Document, publish bool) error {
				if publish && doc.Slug != "conduta" && doc.Slug != "privacidade" {
					return errors.New("use o identificador conduta ou privacidade")
				}
				return nil
			},
		},
	}
}

func validateSiteSettings(_ context.Context, doc content.Document, publish bool) error {
	if publish && doc.Slug != "site" {
		return errors.New("use o identificador site para as configurações públicas")
	}
	if raw := doc.Fields["whatsapp"]; raw != "" {
		u, err := url.Parse(raw)
		if err != nil || u.Scheme != "https" || u.Host != "chat.whatsapp.com" || u.User != nil ||
			u.RawQuery != "" || u.Fragment != "" || len(u.Path) < 2 || strings.Contains(u.Path[1:], "/") {
			return errors.New("informe o endereço público de convite em chat.whatsapp.com")
		}
	}
	if raw := doc.Fields["email"]; raw != "" {
		address, err := mail.ParseAddress(raw)
		if err != nil || address.Address != raw || strings.ContainsAny(raw, "?#%&\r\n") {
			return errors.New("informe apenas o endereço público de e-mail")
		}
	}
	if len(doc.Fields["intro"]) > 600 {
		return errors.New("a apresentação deve ter até 600 bytes")
	}
	return nil
}

func SiteLinks(store *content.Store) func(context.Context) layout.Settings {
	return func(ctx context.Context) layout.Settings {
		links := layout.DefaultSettings()
		if doc, err := store.Public(ctx, "settings", "site"); err == nil {
			if doc.Fields["whatsapp"] != "" {
				links.WhatsApp = doc.Fields["whatsapp"]
			}
			if doc.Fields["email"] != "" {
				links.Email = doc.Fields["email"]
			}
		}
		return links
	}
}

func (p *Platform) homepage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	data, err := p.homeData(ctx, time.Now())
	if err != nil {
		p.Site.Error(w, r, http.StatusInternalServerError, "Não foi possível carregar a página inicial.")
		return
	}
	p.Site.Render(w, r, http.StatusOK, web.Meta{
		Title: "Código, gente e Criciúma.",
		Description: "Comunidade de tecnologia em Criciúma e no Sul de Santa Catarina. " +
			"Participe pelo WhatsApp, descubra encontros e contribua com projetos abertos.",
		Structured: map[string]any{
			"@context": "https://schema.org", "@type": "Organization", "name": "Criciúma Devs",
			"url": p.Site.PublicURL("/"), "sameAs": []string{"https://github.com/CriciDev"},
			"areaServed": "Criciúma e Sul de Santa Catarina, Brasil",
		},
	}, home.Body(data))
}

func (p *Platform) homeData(ctx context.Context, now time.Time) (home.Data, error) {
	data := home.Data{Settings: p.Site.Links(ctx)}
	if doc, err := p.Content.Public(ctx, "settings", "site"); err == nil {
		data.Intro = doc.Fields["intro"]
	} else if !errors.Is(err, sql.ErrNoRows) {
		return data, err
	}
	events, err := agenda.Upcoming(ctx, p.Content, now)
	if err != nil {
		return data, err
	}
	for _, e := range events[:min(len(events), 4)] {
		label := e.Category
		place := e.Document.Fields["place"]
		if place == "" && e.Document.Fields["format"] == "online" {
			place = "Online"
		}
		if place != "" {
			label += " · " + place
		}
		data.Events = append(data.Events, home.Entry{
			Title: e.Document.Title, Summary: e.Document.Fields["summary"], URL: e.URL(), Label: label,
			Date: e.DateLabel(), DateISO: e.StartsAt.Format(time.RFC3339),
		})
	}
	media, err := p.Content.ListPublic(ctx, "media")
	if err != nil {
		return data, err
	}
	slices.SortStableFunc(media, func(a, b content.Document) int { return strings.Compare(b.Fields["date"], a.Fields["date"]) })
	for _, doc := range media {
		if doc.Fields["kind"] != "photo" {
			continue
		}
		photo, err := p.Media.Photo(ctx, doc, true)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return data, err
		}
		if photo.URL == "" {
			continue
		}
		data.Photos = append(data.Photos, home.Entry{
			Title: doc.Title, Summary: doc.Fields["summary"], URL: "/galeria/midia/" + doc.Slug,
			DateISO: doc.Fields["date"], Image: photo.URL, Alt: doc.Fields["alt"], Width: photo.Width, Height: photo.Height,
		})
		if len(data.Photos) == 4 {
			break
		}
	}
	projects, err := p.Content.ListPublic(ctx, "project")
	if err != nil {
		return data, err
	}
	for _, doc := range projects {
		if !isOfficial(doc) {
			continue
		}
		data.Projects = append(data.Projects, home.Entry{
			Title: doc.Title, Summary: doc.Fields["summary"], URL: "/projetos/" + doc.Slug, Label: catalog.ProjectStatus(doc.Fields["status"]),
		})
		if len(data.Projects) == 4 {
			break
		}
	}
	news, err := p.Content.ListPublic(ctx, "news")
	if err != nil {
		return data, err
	}
	for _, doc := range news[:min(len(news), 4)] {
		entry := home.Entry{Title: doc.Title, Summary: doc.Fields["summary"], URL: "/novidades/" + doc.Slug}
		if date, err := time.Parse(time.DateOnly, doc.Fields["date"]); err == nil {
			entry.Date, entry.DateISO = date.Format("02/01/2006"), doc.Fields["date"]
		}
		data.News = append(data.News, entry)
	}
	partners, err := p.Content.ListPublic(ctx, "partner")
	if err != nil {
		return data, err
	}
	for _, doc := range partners[:min(len(partners), 4)] {
		data.Partners = append(data.Partners, home.Entry{Title: doc.Title, Summary: doc.Fields["summary"], URL: "/apoie"})
	}
	return data, nil
}

func isOfficial(doc content.Document) bool {
	return doc.Fields["official"] == "true" || doc.Fields["official"] == "1"
}

func (p *Platform) publicRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /{$}", p.homepage)
	mux.HandleFunc("POST /tema", p.Site.Theme)
	mux.HandleFunc("GET /sobre", func(w http.ResponseWriter, r *http.Request) {
		p.Site.Render(w, r, http.StatusOK, web.Meta{Title: "Sobre", Description: "Propósito, participação e colaboração na comunidade Criciúma Devs."}, aboutPage(p.Site.Links(r.Context())))
	})
	mux.HandleFunc("GET /vagas", func(w http.ResponseWriter, r *http.Request) {
		p.Site.Render(w, r, http.StatusOK, web.Meta{Title: "Vagas | Em construção", Description: "Contribua com o projeto independente de vagas do Criciúma Devs."}, jobsPage(p.Site.Links(r.Context())))
	})
	mux.HandleFunc("GET /apoie", p.support)
	mux.HandleFunc("GET /contato", func(w http.ResponseWriter, r *http.Request) {
		p.Site.Render(w, r, http.StatusOK, web.Meta{Title: "Contato", Description: "Canais oficiais para falar com a comunidade Criciúma Devs."}, contactPage(p.Site.Links(r.Context())))
	})
	mux.HandleFunc("GET /conduta", p.policy("conduta", "Código de conduta", "/conduta/denunciar", "Fazer uma denúncia privada"))
	mux.HandleFunc("GET /privacidade", p.policy("privacidade", "Privacidade", "/privacidade/solicitar", "Enviar uma solicitação de privacidade"))
	mux.HandleFunc("GET /sitemap.xml", p.sitemap)
	mux.HandleFunc("GET /robots.txt", p.robots)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		var allowed []string
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			probe := *r
			probe.Method = method
			if _, route := mux.Handler(&probe); route != "" && route != "/" {
				allowed = append(allowed, method)
				if method == http.MethodGet {
					allowed = append(allowed, http.MethodHead)
				}
			}
		}
		if len(allowed) > 0 {
			w.Header().Set("Allow", strings.Join(allowed, ", "))
			p.Site.Error(w, r, http.StatusMethodNotAllowed, "Método indisponível para esta página.")
			return
		}
		p.Site.Error(w, r, http.StatusNotFound, "Página não encontrada.")
	})
}

func (p *Platform) support(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	docs, err := p.Content.ListPublic(ctx, "partner")
	if err != nil {
		p.Site.Error(w, r, http.StatusInternalServerError, "Não foi possível carregar os apoiadores.")
		return
	}
	p.Site.Render(w, r, http.StatusOK, web.Meta{Title: "Apoie", Description: "Veja como apoiar encontros e projetos do Criciúma Devs."},
		supportPage(p.Site.Links(ctx), catalog.Supporters(ctx, p.Content, p.Media, docs)))
}

func (p *Platform) policy(slug, title, formURL, formLabel string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		doc, err := p.Content.Public(r.Context(), "policy", slug)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			p.Site.Error(w, r, http.StatusInternalServerError, "Não foi possível carregar esta página.")
			return
		}
		pageTitle := title
		if doc.Title != "" {
			pageTitle = doc.Title
		}
		p.Site.Render(w, r, http.StatusOK, web.Meta{Title: pageTitle, Description: doc.Fields["summary"]},
			policyPage(slug, pageTitle, doc.Fields["body"], formURL, formLabel))
	}
}

var privatePaths = []string{"/admin", "/api/", "/tema", "/eventos/palestrar", "/eventos/sugerir", "/galeria/enviar", "/projetos/sugerir", "/conduta/denunciar", "/privacidade/solicitar"}

func (p *Platform) robots(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	if p.Site.NoIndex {
		_, _ = w.Write([]byte("User-agent: *\nDisallow: /\n"))
		return
	}
	lines := []string{"User-agent: *"}
	for _, path := range privatePaths {
		lines = append(lines, "Disallow: "+path)
	}
	lines = append(lines, "Sitemap: "+p.Site.PublicURL("/sitemap.xml"), "")
	_, _ = w.Write([]byte(strings.Join(lines, "\n")))
}

type sitemapLocation struct {
	Location string `xml:"loc"`
}

type urlSet struct {
	XMLName   xml.Name          `xml:"http://www.sitemaps.org/schemas/sitemap/0.9 urlset"`
	Locations []sitemapLocation `xml:"url"`
}

func (p *Platform) sitemap(w http.ResponseWriter, r *http.Request) {
	if p.Site.NoIndex {
		http.NotFound(w, r)
		return
	}
	ctx := r.Context()
	paths := []string{"/", "/eventos", "/galeria", "/projetos", "/vagas", "/sobre", "/apoie", "/contato", "/ecossistema", "/conhecimento", "/colaboradores", "/conduta", "/privacidade"}
	for kind, base := range map[string]string{"event": "/eventos/", "media": "/galeria/midia/", "project": "/projetos/", "news": "/novidades/"} {
		docs, err := p.Content.ListPublic(ctx, kind)
		if err != nil {
			http.Error(w, "Sitemap indisponível.", http.StatusInternalServerError)
			return
		}
		for _, doc := range docs {
			if kind == "project" && !isOfficial(doc) {
				continue
			}
			if kind == "media" {
				visible, err := p.Media.Visible(ctx, doc)
				if err != nil {
					http.Error(w, "Sitemap indisponível.", http.StatusInternalServerError)
					return
				}
				if !visible {
					continue
				}
			}
			paths = append(paths, base+doc.Slug)
		}
	}
	years, err := recap.Years(ctx, p.Content, p.Media)
	if err != nil {
		http.Error(w, "Sitemap indisponível.", http.StatusInternalServerError)
		return
	}
	for _, year := range years {
		paths = append(paths, "/retrospectiva/"+strconv.Itoa(year))
	}
	slices.Sort(paths)
	var sitemap urlSet
	for _, path := range paths {
		sitemap.Locations = append(sitemap.Locations, sitemapLocation{Location: p.Site.PublicURL(path)})
	}
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	_, _ = w.Write([]byte(xml.Header))
	_ = xml.NewEncoder(w).Encode(sitemap)
}
