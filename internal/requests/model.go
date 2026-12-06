package requests

import (
	"errors"
	"net/mail"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	Event    = "event"
	Talk     = "talk"
	Project  = "project"
	Media    = "media"
	Conduct  = "conduct"
	Privacy  = "privacy"
	Web      = "web"
	WhatsApp = "whatsapp"
)

const (
	received = "received"
	triage   = "triage"
	review   = "review"
	waiting  = "waiting"
	approved = "approved"
	closed   = "closed"
	rejected = "rejected"
	pageSize = 30
)

var (
	ErrDenied = errors.New("solicitação fora do escopo")
	ErrStale  = errors.New("a solicitação foi atualizada por outra pessoa")

	phoneChars = regexp.MustCompile(`^\+?[0-9() -]+$`)
	assetKey   = regexp.MustCompile(`^[A-Za-z0-9_-]{1,80}$`)
)

type Submission struct {
	Type, Origin, Name, Contact, Title, Description, Extra string
	Attachments                                            []string
}

type Request struct {
	Submission
	ID, AssigneeID, LinkedID, Version int64
	Status, Priority, LinkedKind      string
	CreatedAt, UpdatedAt, HoldUntil   time.Time
	HoldReason                        string
	Unread                            bool
}

type option struct {
	Value string
	Label string
}

var kinds = []option{
	{Event, "Sugestão de evento"}, {Talk, "Proposta de palestra"}, {Project, "Proposta de projeto"},
	{Media, "Envio de mídia"}, {Conduct, "Denúncia"}, {Privacy, "Privacidade e remoção"},
}

var statuses = []option{
	{received, "Recebida"}, {triage, "Em triagem"}, {review, "Em análise"},
	{waiting, "Aguardando retorno"}, {approved, "Aprovada para encaminhamento"},
	{closed, "Encerrada"}, {rejected, "Rejeitada"},
}

var priorities = []option{
	{"low", "Baixa"}, {"normal", "Normal"}, {"high", "Alta"}, {"urgent", "Urgente"},
}

func label(options []option, value string) string {
	for _, item := range options {
		if value == item.Value {
			return item.Label
		}
	}
	return ""
}

var transitions = map[string][]string{
	received: {triage, review, rejected},
	triage:   {review, waiting, rejected},
	review:   {waiting, approved, closed, rejected},
	waiting:  {review, approved, closed, rejected},
	approved: {review, closed},
	closed:   {review},
	rejected: {review},
}

func nextStatuses(status string) []option {
	options := []option{{status, label(statuses, status)}}
	for _, value := range transitions[status] {
		options = append(options, option{value, label(statuses, value)})
	}
	return options
}

func restricted(kind string) bool { return kind == Conduct || kind == Privacy }

func draftKind(kind string) string {
	switch kind {
	case Event, Talk:
		return Event
	case Project:
		return Project
	default:
		return ""
	}
}

func cleanSubmission(sub Submission) (Submission, error) {
	sub.Name = strings.TrimSpace(sub.Name)
	sub.Contact = strings.TrimSpace(sub.Contact)
	sub.Title = strings.TrimSpace(sub.Title)
	sub.Description = strings.TrimSpace(sub.Description)
	sub.Extra = strings.TrimSpace(sub.Extra)

	switch {
	case label(kinds, sub.Type) == "" || (sub.Origin != Web && sub.Origin != WhatsApp):
		return sub, errors.New("tipo ou canal inválido")
	case !validText(sub.Name, 120) || (!restricted(sub.Type) && sub.Name == ""):
		return sub, errors.New("informe um nome de até 120 caracteres")
	case !validText(sub.Contact, 180) || !validContact(sub.Contact, sub.Type == Conduct):
		return sub, errors.New("informe um e-mail ou número de WhatsApp válido")
	case !validText(sub.Title, 140) || sub.Title == "":
		return sub, errors.New("informe um assunto de até 140 caracteres")
	case !validText(sub.Description, 6000) || sub.Description == "":
		return sub, errors.New("preencha a descrição com até 6.000 caracteres")
	case !validText(sub.Extra, 900):
		return sub, errors.New("use até 900 caracteres para informações adicionais")
	case len(sub.Attachments) > 10 || (sub.Type != Media && len(sub.Attachments) != 0):
		return sub, errors.New("anexos inválidos")
	}
	for _, key := range sub.Attachments {
		if !assetKey.MatchString(key) {
			return sub, errors.New("referência de anexo inválida")
		}
	}
	return sub, nil
}

func validText(value string, max int) bool {
	if !utf8.ValidString(value) || utf8.RuneCountInString(value) > max {
		return false
	}
	for _, character := range value {
		if unicode.IsControl(character) && character != '\n' && character != '\r' && character != '\t' {
			return false
		}
	}
	return true
}

func validContact(value string, optional bool) bool {
	if value == "" {
		return optional
	}
	if address, err := mail.ParseAddress(value); err == nil && address.Name == "" && address.Address == value {
		return true
	}
	if !phoneChars.MatchString(value) {
		return false
	}
	digits := 0
	for _, character := range value {
		if character >= '0' && character <= '9' {
			digits++
		}
	}
	return digits >= 10 && digits <= 15
}
