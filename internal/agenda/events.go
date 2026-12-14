package agenda

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"
	_ "time/tzdata"

	"cricidev/site/internal/content"
)

const (
	zoneName  = "America/Sao_Paulo"
	scheduled = "scheduled"
	updated   = "updated"
	completed = "completed"
	canceled  = "canceled"
)

var localZone = func() *time.Location {
	location, err := time.LoadLocation(zoneName)
	if err != nil {
		panic(err)
	}
	return location
}()

type Event struct {
	Document  content.Document
	StartsAt  time.Time
	EndsAt    time.Time
	UpdatedAt time.Time
	Category  string
}

func ParseTime(value string) (time.Time, error) {
	if date, err := time.Parse(time.RFC3339, value); err == nil && date.Year() > 0 {
		return date.In(localZone), nil
	}
	const datetimeLocal = "2006-01-02T15:04"
	date, err := time.ParseInLocation(datetimeLocal, value, localZone)
	if err != nil || date.Year() < 1 || date.Format(datetimeLocal) != value {
		return time.Time{}, errors.New("informe uma data e um horário válidos de Brasília")
	}
	return date, nil
}

func (e Event) URL() string { return "/eventos/" + e.Document.Slug }

func (e Event) Status() string { return e.Document.Fields["status"] }

func (e Event) Past(now time.Time) bool {
	return e.Status() == completed || !now.Before(e.EndsAt)
}

func (e Event) DateLabel() string {
	if e.StartsAt.Format(time.DateOnly) == e.EndsAt.Format(time.DateOnly) {
		return e.StartsAt.Format("02/01/2006, 15:04") + "–" + e.EndsAt.Format("15:04")
	}
	return e.StartsAt.Format("02/01/2006, 15:04") + " a " + e.EndsAt.Format("02/01/2006, 15:04")
}

func (e Event) StatusLabel(now time.Time) string {
	switch e.Status() {
	case canceled:
		return "Cancelado"
	case completed:
		return "Realizado"
	case updated:
		return "Informações atualizadas"
	default:
		if e.Past(now) {
			return "Data passada"
		}
		return ""
	}
}

func Kinds() []content.Kind {
	return []content.Kind{
		{
			Key: "event", Label: "Eventos",
			Fields: []content.Field{
				{Key: "summary", Label: "Resumo", Type: "text", Required: true},
				{Key: "description", Label: "Descrição", Type: "textarea"},
				{Key: "start", Label: "Início (horário de Brasília)", Type: "datetime-local", Required: true},
				{Key: "end", Label: "Fim (horário de Brasília)", Type: "datetime-local", Required: true},
				{Key: "category", Label: "Identificador da categoria", Type: "text", Required: true, Hint: "Use o slug de uma categoria publicada, como meetup."},
				{Key: "status", Label: "Situação do evento", Type: "select", Required: true, Options: []content.Option{
					{Value: scheduled, Label: "Agendado"},
					{Value: updated, Label: "Informações atualizadas"},
					{Value: completed, Label: "Realizado"},
					{Value: canceled, Label: "Cancelado"},
				}},
				{Key: "notice", Label: "Aviso público de alteração ou cancelamento", Type: "textarea"},
				{Key: "origin", Label: "Origem", Type: "select", Required: true, Options: []content.Option{
					{Value: "official", Label: "Criciúma Devs"},
					{Value: "partner", Label: "Comunidade parceira"},
				}},
				{Key: "organizer", Label: "Organização", Type: "text", Required: true},
				{Key: "organizer_url", Label: "Site ou canal oficial da organização", Type: "url"},
				{Key: "format", Label: "Formato", Type: "select", Required: true, Options: []content.Option{
					{Value: "onsite", Label: "Presencial"},
					{Value: "online", Label: "Online"},
					{Value: "hybrid", Label: "Híbrido"},
				}},
				{Key: "place", Label: "Local e endereço público", Type: "text"},
				{Key: "place_url", Label: "Como chegar", Type: "url"},
				{Key: "online_url", Label: "Acesso online público", Type: "url"},
				{Key: "accessibility", Label: "Informações de acessibilidade", Type: "textarea"},
				{Key: "admission", Label: "Ingresso", Type: "select", Required: true, Options: []content.Option{
					{Value: "free", Label: "Gratuito"},
					{Value: "paid", Label: "Pago"},
					{Value: "unspecified", Label: "A confirmar"},
				}},
				{Key: "price", Label: "Preço informado pela organização", Type: "text"},
				{Key: "registration", Label: "Inscrição externa ou pelo WhatsApp", Type: "url"},
				{Key: "program", Label: "Programação", Type: "textarea", Hint: "Use uma linha por atividade com HH:MM | Título | Descrição opcional | Palestrante autorizado opcional. Em eventos com mais de um dia, use AAAA-MM-DD HH:MM."},
				{Key: "speakers", Label: "Palestrantes", Type: "textarea", Hint: "Use uma linha por pessoa com Nome público | Bio opcional | Link opcional."},
				{Key: "speaker_rights", Label: "Tenho autorização para publicar os nomes e dados de palestrantes mencionados", Type: "checkbox"},
				{Key: "cover", Label: "Identificador da foto de capa publicada", Type: "text", Hint: "Use o slug de uma foto da galeria vinculada a este evento."},
				{Key: "media_credit", Label: "Crédito geral dos registros do evento", Type: "text"},
			},
			Validate:  validateEvent,
			Duplicate: duplicateEvent,
		},
		{
			Key: "category", Label: "Categorias da agenda",
			Fields: []content.Field{
				{Key: "inactive", Label: "Desativada para novos eventos", Type: "checkbox", Hint: "Eventos anteriores conservam a categoria."},
			},
		},
	}
}

func duplicateEvent(fields map[string]string) map[string]string {
	duplicate := make(map[string]string)
	for _, key := range []string{"category", "origin", "organizer", "organizer_url", "format"} {
		if fields[key] != "" {
			duplicate[key] = fields[key]
		}
	}
	duplicate["status"] = scheduled
	return duplicate
}

func validateEvent(ctx context.Context, doc content.Document, publish bool) error {
	fields := doc.Fields
	if doc.Slug == "sugerir" || doc.Slug == "palestrar" {
		return errors.New("escolha outro endereço para o evento, pois este é usado por um formulário da agenda")
	}
	for _, key := range []string{"organizer_url", "place_url", "online_url", "registration"} {
		if value := fields[key]; value != "" && !isHTTPS(value) {
			return errors.New("informe endereços HTTPS válidos nos campos de link")
		}
	}

	var start, end time.Time
	var err error
	if publish || fields["start"] != "" {
		start, err = ParseTime(fields["start"])
		if err != nil {
			return fmt.Errorf("início do evento: %w", err)
		}
	}
	if publish || fields["end"] != "" {
		end, err = ParseTime(fields["end"])
		if err != nil {
			return fmt.Errorf("fim do evento: %w", err)
		}
	}
	if !start.IsZero() && !end.IsZero() && !end.After(start) {
		return errors.New("o fim do evento precisa ser posterior ao início")
	}
	hasProgramSpeakers, err := validateProgram(fields["program"], start, end)
	if err != nil {
		return err
	}
	speakers, err := parseSpeakers(fields["speakers"])
	if err != nil {
		return err
	}
	if !publish {
		return nil
	}
	if (len(speakers) != 0 || hasProgramSpeakers) && !checked(fields["speaker_rights"]) {
		return errors.New("confirme a autorização para publicar a identificação dos palestrantes")
	}
	if (fields["format"] == "onsite" || fields["format"] == "hybrid") && fields["place"] == "" {
		return errors.New("informe o local do evento presencial")
	}
	if (fields["format"] == "online" || fields["format"] == "hybrid") && fields["online_url"] == "" &&
		fields["registration"] == "" && (fields["status"] == scheduled || fields["status"] == updated) {
		return errors.New("informe como acessar a parte online ou indique a inscrição externa")
	}
	if fields["price"] != "" && fields["admission"] != "paid" {
		return errors.New("informe preço somente para evento pago")
	}
	if fields["status"] == completed && end.After(time.Now()) {
		return errors.New("o horário do evento ainda não terminou")
	}
	if err := validateCategory(ctx, doc); err != nil {
		return err
	}
	// Fotos só podem servir como capa depois da publicação e com vínculo ao próprio evento.
	if fields["cover"] != "" {
		cover, err := content.Reference(ctx, "media", fields["cover"])
		if err != nil || cover.Fields["kind"] != "photo" || cover.Fields["event"] != doc.Slug {
			return errors.New("selecione uma foto publicada e vinculada a este evento como capa")
		}
	}
	return nil
}

func validateProgram(value string, start, end time.Time) (bool, error) {
	items, err := parseProgram(value)
	if err != nil {
		return false, err
	}
	hasSpeakers := slices.ContainsFunc(items, func(item programItem) bool { return item.Speaker != "" })
	if start.IsZero() || end.IsZero() {
		return hasSpeakers, nil
	}
	multipleDays := start.Format(time.DateOnly) != end.Format(time.DateOnly)
	for _, item := range items {
		date := strings.Replace(item.When, " ", "T", 1)
		if !strings.Contains(date, "T") {
			if multipleDays {
				return false, errors.New("inclua a data da atividade na programação de eventos com mais de um dia")
			}
			date = start.Format(time.DateOnly) + "T" + item.When
		}
		when, err := ParseTime(date)
		if err != nil || when.Before(start) || !when.Before(end) {
			return false, errors.New("os horários da programação precisam estar dentro do período do evento")
		}
	}
	return hasSpeakers, nil
}

func validateCategory(ctx context.Context, doc content.Document) error {
	slug := doc.Fields["category"]
	category, err := content.Reference(ctx, "category", slug)
	if errors.Is(err, sql.ErrNoRows) {
		return errors.New("use uma categoria publicada")
	}
	if err != nil {
		return err
	}
	if !checked(category.Fields["inactive"]) {
		return nil
	}
	previous, err := content.Reference(ctx, "event", doc.Slug)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if previous.Fields["category"] != slug {
		return errors.New("selecione uma categoria ativa para o evento")
	}
	return nil
}

func isHTTPS(value string) bool {
	parsed, err := url.ParseRequestURI(value)
	return err == nil && parsed.Scheme == "https" && parsed.Hostname() != "" && parsed.User == nil &&
		!strings.ContainsAny(value, "\r\n\t\\")
}

func checked(value string) bool {
	return value == "true" || value == "on" || value == "1"
}

type programItem struct {
	When, Title, Details, Speaker string
}

func (p programItem) WhenLabel() string {
	if when, err := time.Parse("2006-01-02 15:04", p.When); err == nil {
		return when.Format("02/01, 15:04")
	}
	return p.When
}

func parseProgram(value string) ([]programItem, error) {
	lines := strings.Split(value, "\n")
	var items []programItem
	for line, raw := range lines {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		parts := strings.Split(raw, "|")
		if len(parts) < 2 || len(parts) > 4 {
			return nil, fmt.Errorf("revise o formato da programação na linha %d", line+1)
		}
		var fields [4]string
		for i, part := range parts {
			fields[i] = strings.TrimSpace(part)
		}
		layout := "15:04"
		if strings.Contains(fields[0], " ") {
			layout = "2006-01-02 15:04"
		}
		parsed, err := time.Parse(layout, fields[0])
		if err != nil || parsed.Format(layout) != fields[0] || fields[1] == "" {
			return nil, fmt.Errorf("informe horário e título na linha %d da programação", line+1)
		}
		items = append(items, programItem{fields[0], fields[1], fields[2], fields[3]})
	}
	return items, nil
}

type speaker struct {
	Name, Bio, URL string
}

func parseSpeakers(value string) ([]speaker, error) {
	var speakers []speaker
	for line, raw := range strings.Split(value, "\n") {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		parts := strings.Split(raw, "|")
		if len(parts) > 3 {
			return nil, fmt.Errorf("revise o formato de palestrantes na linha %d", line+1)
		}
		var fields [3]string
		for i, part := range parts {
			fields[i] = strings.TrimSpace(part)
		}
		if fields[0] == "" || (fields[2] != "" && !isHTTPS(fields[2])) {
			return nil, fmt.Errorf("use um nome público e um link HTTPS válido na linha %d de palestrantes", line+1)
		}
		speakers = append(speakers, speaker{fields[0], fields[1], fields[2]})
	}
	return speakers, nil
}

func parseEvent(doc content.Document, category string) (Event, error) {
	start, err := ParseTime(doc.Fields["start"])
	if err != nil {
		return Event{}, err
	}
	end, err := ParseTime(doc.Fields["end"])
	if err != nil {
		return Event{}, err
	}
	return Event{Document: doc, StartsAt: start, EndsAt: end, UpdatedAt: doc.UpdatedAt, Category: category}, nil
}

func Published(ctx context.Context, store *content.Store) ([]Event, error) {
	categories, err := store.ListPublic(ctx, "category")
	if err != nil {
		return nil, err
	}
	return published(ctx, store, categories)
}

func published(ctx context.Context, store *content.Store, categories []content.Document) ([]Event, error) {
	labels := make(map[string]string, len(categories))
	for _, category := range categories {
		labels[category.Slug] = category.Title
	}
	docs, err := store.ListPublic(ctx, "event")
	if err != nil {
		return nil, err
	}
	events := make([]Event, 0, len(docs))
	for _, doc := range docs {
		event, err := parseEvent(doc, labels[doc.Fields["category"]])
		if err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	slices.SortStableFunc(events, func(a, b Event) int {
		if byTime := a.StartsAt.Compare(b.StartsAt); byTime != 0 {
			return byTime
		}
		return strings.Compare(a.Document.Slug, b.Document.Slug)
	})
	return events, nil
}

func Upcoming(ctx context.Context, store *content.Store, now time.Time) ([]Event, error) {
	events, err := Published(ctx, store)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(events, func(event Event) bool {
		return event.Status() == canceled || event.Past(now)
	}), nil
}
