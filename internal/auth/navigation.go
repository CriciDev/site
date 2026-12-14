package auth

import "cricidev/site/pages/layout"

func adminMenu(role string) []layout.NavItem {
	switch role {
	case Admin, Organizer, Editor:
	default:
		return nil
	}
	items := []layout.NavItem{
		{URL: "/admin", Label: "Painel"},
		{URL: "/admin/conteudo", Label: "Conteúdo"},
		{URL: "/admin/aprovacoes", Label: "Em revisão"},
		{URL: "/admin/solicitacoes", Label: "Solicitações"},
	}
	if role == Admin || role == Organizer {
		items = append(items,
			layout.NavItem{URL: "/admin/midia", Label: "Mídia"},
			layout.NavItem{URL: "/admin/midia/enviar", Label: "Enviar mídia"},
		)
	}
	items = append(items, layout.NavItem{URL: "/admin/smtp/entregas", Label: "Entregas de e-mail"})
	if role == Admin {
		items = append(items,
			layout.NavItem{URL: "/admin/acessos", Label: "Acessos"},
			layout.NavItem{URL: "/admin/smtp", Label: "SMTP"},
			layout.NavItem{URL: "/admin/retencao", Label: "Retenção"},
			layout.NavItem{URL: "/admin/uploads", Label: "Limites de upload"},
			layout.NavItem{URL: "/admin#operacao", Label: "Operação"},
		)
	}
	return items
}
