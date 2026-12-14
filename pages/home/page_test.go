package home

import (
	"strings"
	"testing"

	"cricidev/site/pages/layout"
)

func TestEmptyHomeKeepsCoreJourneys(t *testing.T) {
	settings := layout.DefaultSettings()
	var output strings.Builder
	if err := Body(Data{Settings: settings}).Render(t.Context(), &output); err != nil {
		t.Fatal(err)
	}
	html := output.String()
	for _, want := range []string{
		settings.WhatsApp, "Conhecer a comunidade", "/eventos/palestrar",
		"Sua palestra pode ser o nosso próximo evento.", "Nenhum encontro marcado ainda.",
		"A galeria ainda está compilando.", "terminalWindow",
		"id=\"eventos\"", "id=\"participar\"", "id=\"apoio\"", "id=\"quem-mantem\"", "id=\"contato\"",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(html, "data-carousel") || strings.Contains(html, "contrib.rocks") {
		t.Error("empty home includes third-party or placeholder gallery content")
	}
}

func TestHomeRendersPublishedPhotoControlsAndEditorialText(t *testing.T) {
	data := Data{
		Intro: "Texto editorial em destaque.",
		Photos: []Entry{
			{Title: "Primeiro registro", Image: "/galeria/arquivos/1", Alt: "Sala em um encontro", Width: 800, Height: 600},
			{Title: "Segundo registro", Image: "/galeria/arquivos/2", Alt: "Cadeiras perto do palco"},
			{Title: "Vídeo sem foto", URL: "/galeria/midia/video"},
		},
		Events: []Entry{{Title: "Encontro de teste", URL: "/eventos/teste", Date: "12 dez.", DateISO: "2026-12-12"}},
	}
	var output strings.Builder
	if err := Body(data).Render(t.Context(), &output); err != nil {
		t.Fatal(err)
	}
	html := output.String()
	for _, want := range []string{
		data.Intro, "data-carousel", "\"#registro-2\"", "Foto 2 de 2", "loading=\"lazy\"",
		"width=\"800\" height=\"600\"", "Sala em um encontro", "datetime=\"2026-12-12\"",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(html, "Foto 3") || strings.Contains(html, "terminalWindow") {
		t.Error("a non-photo entry affects the carousel or terminal fallback")
	}
}
