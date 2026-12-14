package content

import "context"

func (h admin) referenceOptions(ctx context.Context, kind Kind, document Document) (map[string][]Option, error) {
	options := make(map[string][]Option)
	for _, field := range kind.Fields {
		var target string
		switch field.Key {
		case "category":
			if kind.Key == "event" {
				target = "category"
			}
		case "cover", "image":
			target = "media"
		case "event", "project":
			target = field.Key
		case "materials":
			target = "material"
		case "maintainers":
			target = "contributor"
		}
		if target == "" {
			continue
		}

		// shortcut: suggestions list the first 200 matches; add server-side autocomplete when the catalog outgrows the list.
		args := []any{target}
		filter := ""
		switch field.Key {
		case "category":
			filter = ` AND (coalesce(json_extract(v.fields_json, '$.inactive'), '') NOT IN ('true','1','on') OR d.slug=?)`
			args = append(args, document.Fields[field.Key])
		case "cover":
			filter = ` AND json_extract(v.fields_json, '$.kind')='photo' AND json_extract(v.fields_json, '$.event')=?`
			args = append(args, document.Slug)
		case "image":
			filter = ` AND json_extract(v.fields_json, '$.kind')='photo'`
		}
		rows, err := h.store.db.QueryContext(ctx, `
			SELECT d.slug, v.title FROM content_documents d
			JOIN content_revisions v ON v.id=d.public_revision_id
			WHERE d.kind=? AND d.removed_at IS NULL AND v.state='published'`+filter+`
			ORDER BY v.title COLLATE NOCASE, d.slug LIMIT 200`, args...)
		if err != nil {
			return nil, err
		}
		var choices []Option
		for rows.Next() {
			var choice Option
			if err := rows.Scan(&choice.Value, &choice.Label); err != nil {
				rows.Close()
				return nil, err
			}
			choices = append(choices, choice)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		if err := rows.Close(); err != nil {
			return nil, err
		}
		options[field.Key] = choices
	}
	return options, nil
}
