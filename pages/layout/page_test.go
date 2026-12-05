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
			if err := Page(tc.meta, tc.theme, DefaultSettings(), tc.path, body).Render(t.Context(), &output); err != nil {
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
		})
	}
}
