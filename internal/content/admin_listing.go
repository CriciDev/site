package content

import (
	"database/sql/driver"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"modernc.org/sqlite"
)

const editorialPageSize = 25

type editorialList struct {
	Documents                []Document
	Query, State, Prev, Next string
	Page                     int
}

var editorialStates = []string{Draft, Review, Published, Archived}

func init() {
	// SQLite lower only handles ASCII in a standard build.
	if err := sqlite.RegisterDeterministicScalarFunction("cricidev_fold_title", 1,
		func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
			title, _ := args[0].(string)
			return accents.Replace(strings.ToLower(title)), nil
		}); err != nil {
		panic(err)
	}
}

func (h admin) listing(r *http.Request, kinds []string, approvals bool) (editorialList, error) {
	q := r.URL.Query()
	list := editorialList{Page: 1, Query: strings.TrimSpace(q.Get("q"))}
	if utf8.RuneCountInString(list.Query) > 180 {
		return list, fieldError("Informe uma busca de até 180 caracteres.")
	}
	if len(kinds) == 0 {
		return list, nil
	}
	if raw := q.Get("pagina"); raw != "" {
		page, err := strconv.Atoi(raw)
		if err != nil || page < 1 || page > 100000 {
			return list, fieldError("Página inválida.")
		}
		list.Page = page
	}
	switch q.Get("estado") {
	case "", Draft, Review, Published, Archived:
		list.State = q.Get("estado")
	default:
		return list, fieldError("Situação editorial inválida.")
	}
	order := " DESC"
	if approvals {
		list.State = Review
		order = " ASC"
	}

	args := make([]any, 0, len(kinds)+8)
	for _, kind := range kinds {
		args = append(args, kind)
	}
	folded := accents.Replace(strings.ToLower(list.Query))
	slug := slugFor(folded)
	if slug == "conteudo" && folded != slug {
		slug = ""
	}
	args = append(args, list.State, list.State, folded, folded, slug, slug,
		editorialPageSize+1, (list.Page-1)*editorialPageSize)
	documents, err := listDocuments(r.Context(), h.store.db, currentDocuments+`
		WHERE d.removed_at IS NULL AND d.kind IN (`+strings.TrimSuffix(strings.Repeat("?,", len(kinds)), ",")+`)
		  AND (?='' OR v.state=?)
		  AND (?='' OR instr(cricidev_fold_title(v.title), ?)>0 OR (?<>'' AND instr(d.slug, ?)>0))
		ORDER BY v.id`+order+` LIMIT ? OFFSET ?`, args...)
	if err != nil {
		return list, err
	}
	list.Documents = documents[:min(len(documents), editorialPageSize)]
	listPath := func(page int) string {
		query := make(url.Values)
		if list.Query != "" {
			query.Set("q", list.Query)
		}
		if !approvals && list.State != "" {
			query.Set("estado", list.State)
		}
		query.Set("pagina", strconv.Itoa(page))
		return r.URL.Path + "?" + query.Encode()
	}
	if list.Page > 1 {
		list.Prev = listPath(list.Page - 1)
	}
	if len(documents) > editorialPageSize {
		list.Next = listPath(list.Page + 1)
	}
	return list, nil
}
