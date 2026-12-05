package layout

import "strings"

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

type navItem struct {
	URL, Label string
}

var publicNav = []navItem{
	{"/eventos", "Eventos"},
	{"/galeria", "Galeria"},
	{"/projetos", "Projetos"},
	{"/vagas", "Vagas"},
	{"/sobre", "Sobre"},
}

var adminNav = []navItem{
	{"/admin", "Painel"},
	{"/admin/solicitacoes", "Solicitações"},
	{"/admin/aprovacoes", "Aprovações"},
}

func route(path string) string {
	path, _, _ = strings.Cut(path, "?")
	return path
}

func activeSection(path, target string) bool {
	return path == target || (target != "/admin" && strings.HasPrefix(path, target+"/"))
}
