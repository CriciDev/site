package layout

import (
	"strings"
	"testing"

	"github.com/a-h/templ"
)

func TestPageThemeAndNavigation(t *testing.T) {
	cases := []struct {
		name, theme, path, scheme, target string
		meta                              Meta
	}{
		{"invalid preference", "invalid", "/eventos?mes=2026-12", "dark", "light", Meta{}},
		{"light public page", "light", "/eventos?mes=2026-12", "light", "dark", Meta{}},
		{"light admin page", "light", "/admin/solicitacoes?fila=novas", "light", "dark", Meta{Admin: true}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var output strings.Builder
			body := templ.Raw("<h1>Conteúdo</h1>")
			ctx := t.Context()
			if tc.meta.Admin {
				ctx = WithAdminMenu(ctx, []NavItem{
					{"/admin", "Painel"}, {"/admin/conteudo", "Conteúdo"}, {"/admin/aprovacoes", "Em revisão"},
					{"/admin/solicitacoes", "Solicitações"}, {"/admin/smtp/entregas", "Entregas de e-mail"},
				}, "fixture")
			}
			if err := Page(tc.meta, tc.theme, DefaultSettings(), tc.path, body).Render(ctx, &output); err != nil {
				t.Fatal(err)
			}
			html := output.String()
			for _, want := range []string{
				"data-theme=\"" + tc.scheme + "\"", "name=\"color-scheme\" content=\"" + tc.scheme + "\"",
				"action=\"/tema\"", "name=\"return_to\" value=\"" + tc.path + "\"", "name=\"theme\" value=\"" + tc.target + "\"",
				"aria-current=\"page\"", "href=\"#conteudo\"", "<h1>Conteúdo</h1>",
			} {
				if !strings.Contains(html, want) {
					t.Errorf("missing %q", want)
				}
			}
			if strings.Contains(html, "/assets/js/analytics.js") == tc.meta.Admin {
				t.Error("analytics included in admin or missing from public page")
			}
			if strings.Contains(html, "/assets/js/htmx-2.0.11.min.js") == tc.meta.Admin || strings.Contains(html, "unpkg.com") || strings.Contains(html, "fonts.googleapis.com") {
				t.Error("unexpected HTMX or remote resource")
			}
			if tc.meta.Admin && (!strings.Contains(html, "action=\"/admin/sair\"") || strings.Contains(html, "href=\"/admin/smtp\"")) {
				t.Error("administrative menu ignored supplied scope")
			}
		})
	}
}

func TestNoIndexDoesNotDisablePublicCarousel(t *testing.T) {
	var output strings.Builder
	if err := Page(Meta{NoIndex: true}, "dark", DefaultSettings(), "/", templ.NopComponent).Render(t.Context(), &output); err != nil {
		t.Fatal(err)
	}
	if html := output.String(); !strings.Contains(html, "/assets/js/carousel.js") || strings.Contains(html, "/assets/js/analytics.js") {
		t.Fatal("carrousel missing or analytics loaded on a noindex page")
	}
}
