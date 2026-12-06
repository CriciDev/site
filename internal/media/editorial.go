package media

import (
	"context"
	"database/sql"
	"errors"
	"image"
	"net"
	"net/url"
	"regexp"
	"strings"
	"time"

	"cricidev/site/internal/content"
)

var slugFormat = regexp.MustCompile("^[a-z0-9]+(?:-[a-z0-9]+)*$")

func (s *Service) Kinds() []content.Kind {
	mediaFields := []content.Field{
		{Key: "kind", Label: "Tipo de registro", Type: "select", Required: true, Options: []content.Option{{Value: "photo", Label: "Foto"}, {Value: "video", Label: "Vídeo externo"}}},
		{Key: "summary", Label: "Legenda", Type: "textarea"},
		{Key: "date", Label: "Data do registro", Type: "date", Required: true},
		{Key: "event", Label: "Identificador do evento", Type: "text", Hint: "Opcional. Use o final da URL de um evento publicado."},
		{Key: "credit", Label: "Crédito público", Type: "text"},
		{Key: "alt", Label: "Descrição da foto", Type: "text", Hint: "Descreva o que aparece na foto para quem usa leitor de tela."},
		{Key: "asset", Label: "Identificador da foto aprovada", Type: "text", Hint: "Use o identificador gerado pela moderação. Vídeo não recebe arquivo."},
		{Key: "url", Label: "Link público do vídeo", Type: "url"},
		{Key: "publication", Label: "Autorização de publicação conferida", Type: "checkbox"},
		{Key: "download", Label: "Autorização de download conferida", Type: "checkbox"},
		{Key: "card", Label: "Autorização de uso no card conferida", Type: "checkbox"},
	}
	materialFields := []content.Field{
		{Key: "kind", Label: "Tipo", Type: "select", Required: true, Options: []content.Option{{Value: "pdf", Label: "PDF"}, {Value: "link", Label: "Link"}, {Value: "article", Label: "Artigo"}, {Value: "tutorial", Label: "Tutorial"}}},
		{Key: "summary", Label: "Resumo", Type: "textarea"},
		{Key: "date", Label: "Data do material", Type: "date", Required: true},
		{Key: "event", Label: "Identificador do evento", Type: "text", Hint: "Opcional. Use o final da URL de um evento publicado."},
		{Key: "topic", Label: "Tema", Type: "text"},
		{Key: "author", Label: "Autoria", Type: "text"},
		{Key: "license", Label: "Licença ou autorização editorial", Type: "text"},
		{Key: "asset", Label: "Identificador do PDF aprovado", Type: "text", Hint: "Use o identificador gerado pela moderação."},
		{Key: "url", Label: "Link da fonte", Type: "url"},
		{Key: "publication", Label: "Autorização ou fonte conferida", Type: "checkbox"},
	}
	return []content.Kind{
		{Key: "media", Label: "Galeria", Fields: mediaFields, Validate: s.validateDocument},
		{Key: "material", Label: "Materiais e conhecimento", Fields: materialFields, Validate: s.validateDocument},
	}
}

func (s *Service) validateDocument(ctx context.Context, doc content.Document, publishing bool) error {
	f := doc.Fields
	db := content.ValidationDB(ctx)
	if db == nil {
		db = s.db
	}
	if !publishing {
		if f["asset"] != "" {
			a, err := lookupAsset(ctx, db, f["asset"])
			if errors.Is(err, sql.ErrNoRows) || err == nil && !a.usable(a.kind) {
				return errors.New("Selecione um arquivo aprovado e disponível.")
			}
			return err
		}
		return nil
	}
	if !flag(f["publication"]) {
		return errors.New("Confirme a autorização ou a fonte antes da publicação.")
	}
	if !validDate(f["date"]) {
		return errors.New("Informe uma data válida.")
	}
	if f["event"] != "" {
		if _, err := content.Reference(ctx, "event", f["event"]); err != nil {
			if !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			return errors.New("Use o identificador de um evento publicado.")
		}
	}
	switch f["kind"] {
	case "photo":
		if f["alt"] == "" || f["url"] != "" {
			return errors.New("Informe a descrição da foto e mantenha o link de vídeo vazio.")
		}
	case "video":
		if !validVideo(f["url"]) || f["asset"] != "" || flag(f["download"]) || flag(f["card"]) {
			return errors.New("Use um link público de vídeo, sem arquivo e sem permissões de download ou card.")
		}
		return nil
	case "pdf":
		if f["author"] == "" || f["license"] == "" || f["url"] != "" {
			return errors.New("Informe a autoria e a autorização editorial do PDF. Mantenha o link externo vazio.")
		}
	case "link", "article", "tutorial":
		if !validExternalURL(f["url"]) || f["asset"] != "" || f["author"] == "" {
			return errors.New("Informe a autoria e o link HTTPS da fonte. Mantenha o campo de arquivo vazio.")
		}
		return nil
	default:
		return errors.New("Selecione um tipo reconhecido.")
	}
	a, err := lookupAsset(ctx, db, f["asset"])
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if !a.usable(f["kind"]) {
		return errors.New("Selecione um arquivo aprovado com autorização de publicação ativa.")
	}
	if flag(f["download"]) && !a.download || flag(f["card"]) && !a.card {
		return errors.New("O arquivo não possui as permissões adicionais selecionadas.")
	}
	return nil
}

func flag(value string) bool {
	return value == "true" || value == "1"
}

func validDate(value string) bool {
	t, err := time.Parse(time.DateOnly, value)
	return err == nil && t.Year() >= 1900
}

func validExternalURL(raw string) bool {
	if len(raw) > 2048 || strings.ContainsAny(raw, "\\\t\r\n \x00") {
		return false
	}
	u, err := url.ParseRequestURI(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || (u.Port() != "" && u.Port() != "443") {
		return false
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	return strings.Contains(host, ".") && net.ParseIP(host) == nil && !strings.HasSuffix(host, ".local") && !strings.HasSuffix(host, ".localhost")
}

func validVideo(raw string) bool {
	if !validExternalURL(raw) {
		return false
	}
	u, _ := url.ParseRequestURI(raw)
	switch strings.ToLower(u.Hostname()) {
	case "youtu.be", "youtube.com", "www.youtube.com", "m.youtube.com", "vimeo.com", "www.vimeo.com", "player.vimeo.com", "www.twitch.tv", "www.instagram.com", "www.facebook.com", "www.tiktok.com":
		return u.Path != "" && u.Path != "/"
	default:
		return false
	}
}

func mediaURL(slug string) string {
	return "/galeria/midia/" + slug
}

func MaterialURL(doc content.Document) string {
	switch doc.Fields["kind"] {
	case "pdf":
		return "/galeria/material/" + doc.Slug + "/pdf"
	case "link", "article", "tutorial":
		if validExternalURL(doc.Fields["url"]) {
			return doc.Fields["url"]
		}
	}
	return ""
}

func (s *Service) Visible(ctx context.Context, doc content.Document) (bool, error) {
	if doc.State != content.Published || !flag(doc.Fields["publication"]) {
		return false, nil
	}
	switch doc.Fields["kind"] {
	case "photo", "pdf":
		a, err := lookupAsset(ctx, s.db, doc.Fields["asset"])
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		return err == nil && a.usable(doc.Fields["kind"]), err
	case "video":
		return validVideo(doc.Fields["url"]), nil
	case "link", "article", "tutorial":
		return validExternalURL(doc.Fields["url"]), nil
	default:
		return false, nil
	}
}

func (s *Service) Photo(ctx context.Context, doc content.Document, thumbnail bool) (Photo, error) {
	if doc.Kind != "media" || doc.State != content.Published || doc.Fields["kind"] != "photo" || !flag(doc.Fields["publication"]) {
		return Photo{}, sql.ErrNoRows
	}
	a, err := lookupAsset(ctx, s.db, doc.Fields["asset"])
	if err != nil {
		return Photo{}, err
	}
	if !a.usable("photo") {
		return Photo{}, sql.ErrNoRows
	}
	download := flag(doc.Fields["download"]) && a.download
	if thumbnail {
		return Photo{mediaURL(doc.Slug) + "/miniatura", a.thumbnailWidth, a.thumbnailHeight, download}, nil
	}
	return Photo{mediaURL(doc.Slug) + "/foto", a.width, a.height, download}, nil
}

func (s *Service) cardAsset(ctx context.Context, doc content.Document) (asset, error) {
	if doc.Kind != "media" || doc.State != content.Published || doc.Fields["kind"] != "photo" || !flag(doc.Fields["publication"]) || !flag(doc.Fields["card"]) {
		return asset{}, sql.ErrNoRows
	}
	a, err := lookupAsset(ctx, s.db, doc.Fields["asset"])
	if err != nil {
		return asset{}, err
	}
	if !a.usable("photo") || !a.card {
		return asset{}, sql.ErrNoRows
	}
	return a, nil
}

func (s *Service) CardAllowed(ctx context.Context, doc content.Document) (bool, error) {
	_, err := s.cardAsset(ctx, doc)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

func (s *Service) CardPhoto(ctx context.Context, doc content.Document) (image.Image, error) {
	a, err := s.cardAsset(ctx, doc)
	if err != nil {
		return nil, err
	}
	body, err := s.OpenObject(ctx, a.object(false))
	if err != nil {
		return nil, err
	}
	defer body.Close()
	img, _, err := image.Decode(body)
	return img, err
}
