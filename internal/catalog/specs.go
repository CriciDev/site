package catalog

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"strings"
	"unicode"

	"cricidev/site/internal/content"
)

var projectStates = []content.Option{
	{Value: "ideia", Label: "Ideia oficial"},
	{Value: "em-construcao", Label: "Em construção"},
	{Value: "ativo", Label: "Ativo"},
	{Value: "arquivado", Label: "Arquivado"},
}

var ecosystemTypes = []content.Option{
	{Value: "empresa", Label: "Empresa"},
	{Value: "instituicao", Label: "Instituição"},
	{Value: "curso", Label: "Curso"},
	{Value: "iniciativa", Label: "Iniciativa"},
	{Value: "comunidade", Label: "Comunidade parceira"},
}

var contributionTypes = []content.Option{
	{Value: "tecnica", Label: "Contribuição técnica"},
	{Value: "nao-tecnica", Label: "Contribuição não técnica"},
	{Value: "ambas", Label: "Contribuição técnica e não técnica"},
}

var supportTypes = []content.Option{
	{Value: "apoio", Label: "Apoio institucional"},
	{Value: "parceria", Label: "Parceria"},
	{Value: "patrocinio", Label: "Patrocínio"},
}

func Kinds() []content.Kind {
	return []content.Kind{
		{
			Key: "project", Label: "Projetos oficiais", Validate: validateProject,
			Fields: []content.Field{
				{Key: "summary", Label: "Resumo público", Type: "textarea", Required: true},
				{Key: "objective", Label: "Objetivo", Type: "textarea", Required: true},
				{Key: "status", Label: "Situação", Type: "select", Options: projectStates, Required: true},
				{Key: "technologies", Label: "Tecnologias", Type: "text"},
				{Key: "needs", Label: "Como contribuir e necessidades atuais", Type: "textarea"},
				{Key: "repositories", Label: "Repositórios públicos do GitHub", Type: "textarea", Hint: "Informe um proprietário/repositório por linha, até seis."},
				{Key: "maintainers", Label: "Mantenedores e colaboradores autorizados", Type: "textarea", Hint: "Informe um slug de colaborador publicado por linha."},
				{Key: "materials", Label: "Materiais relacionados", Type: "textarea", Hint: "Informe um slug de material publicado por linha."},
				{Key: "url", Label: "Link oficial adicional", Type: "url"},
				{Key: "official", Label: "A adoção como projeto oficial foi aprovada", Type: "checkbox"},
			},
		},
		{
			Key: "ecosystem", Label: "Ecossistema", Validate: validateEcosystem,
			Fields: []content.Field{
				{Key: "type", Label: "Tipo de registro", Type: "select", Options: ecosystemTypes, Required: true},
				{Key: "city", Label: "Cidade ou região", Type: "text", Required: true},
				{Key: "category", Label: "Segmento ou área de atuação", Type: "text", Required: true},
				{Key: "summary", Label: "Descrição institucional", Type: "textarea", Required: true},
				{Key: "reviewed", Label: "Data da última revisão do cadastro", Type: "date", Required: true},
				{Key: "url", Label: "Canal oficial", Type: "url", Required: true},
				{Key: "regional", Label: "Atuação de tecnologia no Sul de Santa Catarina verificada", Type: "checkbox"},
				{Key: "partnership", Label: "Parceria e links confirmados pela comunidade parceira", Type: "checkbox"},
				{Key: "image", Label: "Slug de imagem pública autorizada", Type: "text"},
				{Key: "image_authorized", Label: "Uso deste logotipo no diretório autorizado", Type: "checkbox"},
			},
		},
		{
			Key: "contributor", Label: "Colaboradores", Validate: validateContributor,
			Fields: []content.Field{
				{Key: "type", Label: "Tipo de contribuição", Type: "select", Options: contributionTypes, Required: true},
				{Key: "role", Label: "Papel público (por exemplo, mantenedor)", Type: "text"},
				{Key: "summary", Label: "Contribuição reconhecida", Type: "textarea", Required: true},
				{Key: "url", Label: "Link profissional público", Type: "url"},
				{Key: "project", Label: "Slug de projeto oficial publicado", Type: "text"},
				{Key: "event", Label: "Slug de evento publicado", Type: "text"},
				{Key: "image", Label: "Slug de fotografia pública para avatar", Type: "text"},
				{Key: "image_authorized", Label: "Uso da imagem nesta página autorizado", Type: "checkbox"},
				{Key: "authorized", Label: "A pessoa autorizou nome, contribuição e links exibidos", Type: "checkbox"},
			},
		},
		{
			Key: "partner", Label: "Apoiadores e parceiros", Validate: validatePartner,
			Fields: []content.Field{
				{Key: "type", Label: "Vínculo", Type: "select", Options: supportTypes, Required: true},
				{Key: "summary", Label: "Descrição do apoio", Type: "textarea", Required: true},
				{Key: "period", Label: "Vigência pública (se aplicável)", Type: "text"},
				{Key: "url", Label: "Site institucional", Type: "url"},
				{Key: "image", Label: "Slug de logotipo publicado", Type: "text"},
				{Key: "image_authorized", Label: "Uso deste logotipo autorizado", Type: "checkbox"},
				{Key: "authorized", Label: "Identidade institucional e autorização verificadas", Type: "checkbox"},
			},
		},
		{
			Key: "news", Label: "Novidades", Validate: validateNews,
			Fields: []content.Field{
				{Key: "summary", Label: "Resumo público", Type: "textarea", Required: true},
				{Key: "body", Label: "Texto publicado", Type: "textarea", Required: true},
				{Key: "date", Label: "Data da notícia", Type: "date", Required: true},
				{Key: "url", Label: "Fonte ou link relacionado", Type: "url"},
			},
		},
	}
}

var repositoryPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}/[A-Za-z0-9_.-]{1,100}$`)

func validRepository(value string) bool {
	if !repositoryPattern.MatchString(value) {
		return false
	}
	_, repo, _ := strings.Cut(value, "/")
	return repo != "." && repo != ".." && !strings.HasSuffix(strings.ToLower(repo), ".git")
}

func repositories(value string) ([]string, error) {
	var repos []string
	seen := make(map[string]bool)
	for _, name := range lines(value) {
		key := strings.ToLower(name)
		if !validRepository(name) {
			return nil, errors.New("Informe os repositórios no formato proprietário/repositório.")
		}
		if !seen[key] {
			repos = append(repos, name)
			seen[key] = true
		}
	}
	if len(repos) > 6 {
		return nil, errors.New("Cada projeto pode vincular até seis repositórios públicos.")
	}
	return repos, nil
}

func validateProject(ctx context.Context, doc content.Document, publish bool) error {
	if doc.Slug == "sugerir" {
		return errors.New("Use outro endereço para o projeto. Este caminho é reservado para o formulário de propostas.")
	}
	if _, err := repositories(doc.Fields["repositories"]); err != nil {
		return err
	}
	if err := validateLink(doc.Fields["url"]); err != nil || !publish {
		return err
	}
	if doc.Fields["official"] != "true" {
		return errors.New("Confirme a adoção oficial da iniciativa antes de publicar.")
	}
	if err := validateReferences(ctx, "contributor", doc.Fields["maintainers"]); err != nil {
		return err
	}
	return validateReferences(ctx, "material", doc.Fields["materials"])
}

func validateEcosystem(ctx context.Context, doc content.Document, publish bool) error {
	if err := validateLink(doc.Fields["url"]); err != nil || !publish {
		return err
	}
	if doc.Fields["regional"] != "true" {
		return errors.New("Confirme a atuação de tecnologia no Sul de Santa Catarina.")
	}
	if doc.Fields["type"] == "comunidade" && doc.Fields["partnership"] != "true" {
		return errors.New("Confirme a parceria e o canal oficial antes de publicar.")
	}
	return validateImage(ctx, doc)
}

func validateContributor(ctx context.Context, doc content.Document, publish bool) error {
	if err := validateLink(doc.Fields["url"]); err != nil || !publish {
		return err
	}
	if doc.Fields["authorized"] != "true" {
		return errors.New("Confirme a autorização da pessoa antes de publicar.")
	}
	for _, kind := range []string{"project", "event"} {
		if err := validateReferences(ctx, kind, doc.Fields[kind]); err != nil {
			return err
		}
	}
	return validateImage(ctx, doc)
}

func validatePartner(ctx context.Context, doc content.Document, publish bool) error {
	if err := validateLink(doc.Fields["url"]); err != nil || !publish {
		return err
	}
	if doc.Fields["authorized"] != "true" {
		return errors.New("Confirme o apoio e a autorização institucional antes de publicar.")
	}
	return validateImage(ctx, doc)
}

func validateNews(_ context.Context, doc content.Document, _ bool) error {
	return validateLink(doc.Fields["url"])
}

func validateReferences(ctx context.Context, kind, field string) error {
	for _, slug := range lines(field) {
		if _, err := content.Reference(ctx, kind, slug); err != nil {
			return errors.New("Um dos registros vinculados não está publicado. Confira os slugs.")
		}
	}
	return nil
}

func validateImage(ctx context.Context, doc content.Document) error {
	if doc.Fields["image"] == "" {
		return nil
	}
	if doc.Fields["image_authorized"] != "true" {
		return errors.New("Confirme a autorização de uso da imagem neste cadastro.")
	}
	image, err := content.Reference(ctx, "media", doc.Fields["image"])
	if err != nil || image.Fields["kind"] != "photo" {
		return errors.New("Informe o slug de uma foto publicada na galeria.")
	}
	return nil
}

func validateLink(raw string) error {
	if raw != "" && !validHTTPS(raw) {
		return errors.New("Informe um endereço HTTPS válido.")
	}
	return nil
}

func validHTTPS(raw string) bool {
	if strings.ContainsAny(raw, "\\") || strings.IndexFunc(raw, unicode.IsSpace) >= 0 {
		return false
	}
	link, err := url.Parse(raw)
	return err == nil && link.Scheme == "https" && link.Hostname() != "" && link.User == nil
}

func lines(value string) []string {
	var values []string
	for raw := range strings.SplitSeq(value, "\n") {
		if line := strings.TrimSpace(raw); line != "" {
			values = append(values, line)
		}
	}
	return values
}

func ProjectStatus(value string) string {
	return optionLabel(projectStates, value)
}

func optionLabel(options []content.Option, value string) string {
	for _, item := range options {
		if item.Value == value {
			return item.Label
		}
	}
	return ""
}
