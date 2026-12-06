package content

import (
	"context"
	"net"
	"net/url"
	"strings"
)

type originKey struct{}

// WithReferenceOrigin scopes editorial links to the configured public site.
func WithReferenceOrigin(ctx context.Context, raw string) context.Context {
	origin, err := url.Parse(strings.TrimRight(raw, "/"))
	if err != nil || origin.Hostname() == "" || origin.User != nil || origin.Path != "" ||
		origin.RawQuery != "" || origin.ForceQuery || origin.Fragment != "" {
		return ctx
	}
	if local := net.ParseIP(origin.Hostname()).IsLoopback() || origin.Hostname() == "localhost"; origin.Scheme != "https" &&
		!(origin.Scheme == "http" && local) {
		return ctx
	}
	return context.WithValue(ctx, originKey{}, origin)
}

func (ref revisionReference) destination(ctx context.Context, value string) (string, string) {
	value = strings.TrimSpace(value)
	if ref.target != "" {
		return ref.target, value
	}
	origin, ok := ctx.Value(originKey{}).(*url.URL)
	if !ok {
		return "", ""
	}
	link, err := url.Parse(value)
	if err != nil || link.User != nil || link.Scheme != origin.Scheme || !strings.EqualFold(link.Hostname(), origin.Hostname()) ||
		referencePort(link) != referencePort(origin) {
		return "", ""
	}
	switch link.Path {
	case "/conhecimento":
		if slug, ok := strings.CutPrefix(link.Fragment, "material-"); ok {
			return "material", slug
		}
	case "/galeria":
		return "event", link.Query().Get("evento")
	}
	for _, route := range []struct{ prefix, kind string }{
		{"/eventos/", "event"},
		{"/galeria/evento/", "event"},
		{"/compartilhar/eventos/", "event"},
		{"/galeria/midia/", "media"},
		{"/compartilhar/galeria/", "media"},
		{"/galeria/material/", "material"},
		{"/projetos/", "project"},
		{"/novidades/", "news"},
	} {
		if rest, ok := strings.CutPrefix(link.Path, route.prefix); ok {
			slug, _, _ := strings.Cut(rest, "/")
			return route.kind, strings.TrimSuffix(slug, ".png")
		}
	}
	return "", ""
}

func referencePort(u *url.URL) string {
	if port := u.Port(); port != "" {
		return port
	}
	if u.Scheme == "https" {
		return "443"
	}
	return "80"
}
