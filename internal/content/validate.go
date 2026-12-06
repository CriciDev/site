package content

import (
	"context"
	"math"
	"net/mail"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type fieldError string

func (e fieldError) Error() string { return string(e) }

var slugPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
var accents = strings.NewReplacer("á", "a", "à", "a", "â", "a", "ã", "a", "ä", "a", "ç", "c", "é", "e", "ê", "e",
	"í", "i", "ó", "o", "ô", "o", "õ", "o", "ú", "u", "ü", "u")

func validSlug(slug string) bool {
	return len(slug) <= 120 && slugPattern.MatchString(slug)
}

func slugFor(title string) string {
	var slug strings.Builder
	separator := false
	for _, r := range accents.Replace(strings.ToLower(strings.TrimSpace(title))) {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') {
			separator = true
			continue
		}
		if separator && slug.Len() > 0 {
			slug.WriteByte('-')
		}
		separator = false
		slug.WriteRune(r)
		if slug.Len() >= 80 {
			break
		}
	}
	if slug.Len() == 0 {
		return "conteudo"
	}
	return slug.String()
}

func (s *Store) validate(ctx context.Context, db Queries, d *Document, publishing bool) error {
	kind, ok := s.kinds[d.Kind]
	if !ok {
		return fieldError("Tipo de conteúdo desconhecido.")
	}
	d.Title = strings.TrimSpace(d.Title)
	if d.Title == "" || !validText(d.Title, 180, false) {
		return fieldError("Informe um título com até 180 caracteres.")
	}
	fields := make(map[string]string, len(kind.Fields))
	var recognized int
	for _, field := range kind.Fields {
		input, exists := d.Fields[field.Key]
		if exists {
			recognized++
		}
		value, err := parseField(field, input, publishing)
		if err != nil {
			return err
		}
		fields[field.Key] = value
	}
	if recognized != len(d.Fields) {
		return fieldError("Um campo não pertence a este tipo de conteúdo.")
	}
	d.Fields = fields
	if kind.Validate != nil {
		if err := kind.Validate(context.WithValue(ctx, validationKey{}, db), *d, publishing); err != nil {
			return fieldError(err.Error())
		}
	}
	return nil
}

func parseField(field Field, input string, publishing bool) (string, error) {
	value := strings.TrimSpace(strings.ReplaceAll(input, "\r\n", "\n"))
	if field.Type == "checkbox" {
		switch value {
		case "true", "1", "on":
			return "true", nil
		case "", "false", "0":
			if !field.Required || !publishing {
				return "false", nil
			}
			return "", fieldError("Confirme " + field.Label + ".")
		default:
			return "", fieldError("Valor inválido. Confira o campo " + field.Label + ".")
		}
	}
	if value == "" {
		if field.Required && publishing {
			return "", fieldError("Preencha o campo " + field.Label + ".")
		}
		return "", nil
	}
	var valid bool
	switch field.Type {
	case "textarea":
		valid = validText(value, 12000, true)
	case "date":
		_, err := time.Parse(time.DateOnly, value)
		valid = err == nil
	case "datetime-local":
		_, err := time.Parse("2006-01-02T15:04", value)
		valid = err == nil
	case "number":
		number, err := strconv.ParseFloat(value, 64)
		valid = err == nil && !math.IsInf(number, 0) && !math.IsNaN(number)
	case "url":
		link, err := url.ParseRequestURI(value)
		valid = err == nil && len(value) <= 2048 && link.Hostname() != "" && link.User == nil &&
			(link.Scheme == "https" || link.Scheme == "http")
	case "email":
		addr, err := mail.ParseAddress(value)
		valid = err == nil && len(value) <= 254 && addr.Address == value
	case "select":
		for _, option := range field.Options {
			if value == option.Value {
				valid = true
				break
			}
		}
	default:
		valid = validText(value, 1000, false)
	}
	if !valid {
		return "", fieldError("Valor inválido. Confira o campo " + field.Label + ".")
	}
	return value, nil
}

func validText(value string, limit int, multiline bool) bool {
	if !utf8.ValidString(value) || utf8.RuneCountInString(value) > limit {
		return false
	}
	for _, r := range value {
		if unicode.IsControl(r) && !(multiline && (r == '\n' || r == '\t')) {
			return false
		}
	}
	return true
}
