package content

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestEditorialListingFiltersPermissionsBeforePaging(t *testing.T) {
	store := testStore(t, Kind{Key: "event"}, Kind{Key: "policy"})
	h := admin{store: store}
	reference := draft(t, store, "event", "Oficina de Criciúma")
	revise(t, store, reference, "review", reference.Title, nil)
	if _, err := store.db.Exec("UPDATE content_documents SET slug='endereco-curto' WHERE id=?", reference.ID); err != nil {
		t.Fatal(err)
	}
	for i := range editorialPageSize + 1 {
		reference := draft(t, store, "event", fmt.Sprintf("Evento de teste %d", i))
		revise(t, store, reference, "review", reference.Title, nil)
	}
	unrelated := draft(t, store, "policy", "Política pendente")
	revise(t, store, unrelated, "review", unrelated.Title, nil)
	draft(t, store, "event", "Rascunho fora da revisão")

	first, err := h.listing(httptest.NewRequest(http.MethodGet, "/admin/aprovacoes", nil), []string{"event"}, true)
	if err != nil || len(first.Documents) != editorialPageSize || first.Documents[0].ID != reference.ID || first.Next == "" {
		t.Fatalf("first page: %+v (%v)", first, err)
	}
	second, err := h.listing(httptest.NewRequest(http.MethodGet, first.Next, nil), []string{"event"}, true)
	if err != nil || len(second.Documents) != 2 || second.Next != "" || second.Prev == "" {
		t.Fatalf("second page: %+v (%v)", second, err)
	}
	found, err := h.listing(httptest.NewRequest(http.MethodGet, "/admin/conteudo/event?q=CRICIUMA&estado=review", nil), []string{"event"}, false)
	if err != nil || len(found.Documents) != 1 || found.Documents[0].ID != reference.ID {
		t.Fatalf("search by title/slug: %+v (%v)", found, err)
	}
}

func TestReferenceSuggestionsUsePublishedContent(t *testing.T) {
	kind := Kind{Key: "event", Fields: []Field{{Key: "category"}, {Key: "cover"}}}
	store := testStore(t, kind, Kind{Key: "category", Fields: []Field{{Key: "inactive", Type: "checkbox"}}},
		Kind{Key: "media", Fields: []Field{{Key: "kind", Type: "text"}, {Key: "event", Type: "text"}}})
	h := admin{store: store}
	event := draft(t, store, "event", "Oficina de teste")
	category := draft(t, store, "category", "Oficinas")
	category = revise(t, store, category, "publish", category.Title, nil)
	old := draft(t, store, "category", "Categoria encerrada")
	revise(t, store, old, "publish", old.Title, map[string]string{"inactive": "true"})
	draft(t, store, "category", "Categoria não publicada")
	for _, fixture := range []struct{ title, media, event string }{
		{"Foto certa", "photo", event.Slug}, {"Vídeo", "video", event.Slug}, {"Foto em outro evento", "photo", "outro"},
	} {
		photo := draft(t, store, "media", fixture.title)
		revise(t, store, photo, "publish", photo.Title, map[string]string{"kind": fixture.media, "event": fixture.event})
	}
	choices, err := h.referenceOptions(t.Context(), kind, event)
	if err != nil || len(choices["category"]) != 1 || choices["category"][0].Value != category.Slug ||
		len(choices["cover"]) != 1 || !strings.Contains(choices["cover"][0].Label, "Foto certa") {
		t.Fatalf("unexpected reference choices: %+v (%v)", choices, err)
	}
}
