package layout

import (
	"context"
	"strings"
)

type Meta struct {
	Title, Description, Canonical, Image string
	NoIndex, Admin                       bool
	Structured                           any
}

type Settings struct {
	WhatsApp, Email, GitHub string
}

func DefaultSettings() Settings {
	return Settings{
		WhatsApp: "https://chat.whatsapp.com/BfQopKN9ieVAz20FFwP1mb",
		Email:    "contato@criciuma.dev",
		GitHub:   "https://github.com/CriciDev/site",
	}
}

type NavItem struct {
	URL, Label string
}

var publicNav = []NavItem{
	{"/eventos", "Eventos"},
	{"/galeria", "Galeria"},
	{"/projetos", "Projetos"},
	{"/vagas", "Vagas"},
	{"/sobre", "Sobre"},
}

type adminMenuKey struct{}

type adminMenu struct {
	items []NavItem
	csrf  string
}

func WithAdminMenu(ctx context.Context, items []NavItem, csrf string) context.Context {
	return context.WithValue(ctx, adminMenuKey{}, adminMenu{items: items, csrf: csrf})
}

func adminNavigation(ctx context.Context) adminMenu {
	menu, _ := ctx.Value(adminMenuKey{}).(adminMenu)
	return menu
}

func htmxRoute(path string) bool {
	switch path {
	case "/eventos", "/ecossistema", "/conhecimento":
		return true
	}
	return strings.HasPrefix(path, "/retrospectiva/")
}

func route(path string) string {
	path, _, _ = strings.Cut(path, "?")
	return path
}

func navSection(current string, groups ...[]NavItem) string {
	var active string
	for _, items := range groups {
		for _, item := range items {
			if len(item.URL) > len(active) && activeSection(current, item.URL) {
				active = item.URL
			}
		}
	}
	return active
}

func activeSection(path, target string) bool {
	return path == target || (target != "/admin" && strings.HasPrefix(path, target+"/"))
}
