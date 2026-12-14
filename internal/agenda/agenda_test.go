package agenda

import (
	"net/url"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"cricidev/site/internal/content"
)

func TestMonthUsesSaoPauloDatesAndExclusiveEnd(t *testing.T) {
	now := time.Date(2027, 1, 1, 1, 0, 0, 0, time.UTC)
	filter, err := readFilters(url.Values{"visualizacao": {"calendario"}}, now)
	if err != nil {
		t.Fatal(err)
	}
	event := func(slug, start, end string) Event {
		t.Helper()
		value, err := parseEvent(content.Document{Slug: slug, Fields: map[string]string{
			"start": start, "end": end, "status": scheduled,
		}}, "")
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	endsAtMidnight := event("meia-noite", "2026-12-31T22:00", "2027-01-01T00:00")
	spansMonths := event("virada", "2026-12-31T23:00", "2027-01-01T01:00")
	december := buildSchedule(filter, now, nil, []Event{endsAtMidnight, spansMonths})
	if december.MonthLabel != "dezembro de 2026" || len(december.MonthEvents) != 2 {
		t.Fatalf("dezembro = %+v", december)
	}
	last := december.Weeks[len(december.Weeks)-1][time.Thursday]
	if last.Day != "31" || !last.Today || len(last.Events) != 2 {
		t.Fatalf("agenda do dia 31 = %+v", last)
	}
	januaryFilter, err := readFilters(url.Values{"visualizacao": {"calendario"}, "mes": {"2027-01"}}, now)
	if err != nil {
		t.Fatal(err)
	}
	january := buildSchedule(januaryFilter, now, nil, []Event{endsAtMidnight, spansMonths})
	if len(january.MonthEvents) != 1 || january.MonthEvents[0].Document.Slug != "virada" {
		t.Fatalf("janeiro = %+v", january.MonthEvents)
	}
	if _, err := ParseTime("2018-11-04T00:30"); err == nil {
		t.Fatal("hora inexistente no horário de verão brasileiro aceita")
	}
}

func TestCalendarTextEscapesAndFoldsCancellation(t *testing.T) {
	title := strings.Repeat("Ação em Criciúma, ", 10) + "\\; \r\nSTATUS:INJETADO"
	event, err := parseEvent(content.Document{
		ID: 45, Slug: "evento-de-teste", Title: title, Revision: 9,
		UpdatedAt: time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC),
		Fields: map[string]string{
			"start": "2026-12-05T18:00", "end": "2026-12-05T20:00",
			"status": canceled, "place": "Sala 1, rua B; 3", "summary": "Resumo do evento.",
		},
	}, "Teste")
	if err != nil {
		t.Fatal(err)
	}
	body := calendarText(event, "https://comunidade.example/eventos/evento-de-teste")
	for _, line := range strings.Split(body, "\r\n") {
		if len(line) > 75 || !utf8.ValidString(line) {
			t.Fatalf("linha inválida: %q (%d bytes)", line, len(line))
		}
	}
	unfolded := strings.ReplaceAll(body, "\r\n ", "")
	for _, line := range []string{
		"UID:evento-45@comunidade.example", "DTSTAMP:20261203T120000Z",
		"DTSTART:20261205T210000Z", "DTEND:20261205T230000Z",
		"STATUS:CANCELLED", "SEQUENCE:9", "LOCATION:Sala 1\\, rua B\\; 3",
	} {
		if !strings.Contains(unfolded, "\r\n"+line+"\r\n") {
			t.Errorf("linha ausente: %s", line)
		}
	}
	if strings.Contains(unfolded, "\r\nSTATUS:INJETADO") || !strings.Contains(unfolded, "\\nSTATUS:INJETADO") {
		t.Fatal("quebra de linha do título não foi escapada")
	}
}

func TestDuplicateAndValidateProgramDoNotCarryOldEdition(t *testing.T) {
	original := map[string]string{
		"summary": "Tema", "category": "workshop", "status": completed, "start": "2026-12-05T18:00",
		"place": "Sala", "registration": "https://dominio.example/teste",
		"program": "18:30 | Oficina", "cover": "foto-antiga", "speaker_rights": "true",
	}
	duplicate := duplicateEvent(original)
	if duplicate["category"] != "workshop" || duplicate["status"] != scheduled {
		t.Fatalf("a cópia não preservou a categoria e o estado inicial: %v", duplicate)
	}
	for _, key := range []string{"summary", "start", "place", "registration", "program", "cover", "speaker_rights"} {
		if duplicate[key] != "" {
			t.Errorf("campo %s herdado da edição anterior", key)
		}
	}
	doc := content.Document{Fields: map[string]string{
		"start": "2026-12-05T18:00", "end": "2026-12-05T20:00",
		"program": "17:30 | Horário anterior ao evento",
	}}
	if err := validateEvent(t.Context(), doc, false); err == nil {
		t.Fatal("programação fora do período do evento foi aceita")
	}
	doc.Fields["program"] = "18:30 | Oficina | Descrição"
	if err := validateEvent(t.Context(), doc, false); err != nil {
		t.Fatal(err)
	}
}
