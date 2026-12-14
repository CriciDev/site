package server

import (
	"net/http"
	"time"

	"cricidev/site/internal/analytics"
	"cricidev/site/internal/auth"
	"cricidev/site/internal/backup"
	"cricidev/site/internal/operations"
	"cricidev/site/internal/web"
)

type dashboardData struct {
	Analytics        analytics.Summary
	Requests, Unread int
	Events, Projects int
	PendingAccess    int
	Backup           backup.Info
	BackupConfigured bool
	Alerts           []operations.Alert
	AlertError       bool
	User             auth.User
}

func (p *Platform) dashboard(stats *analytics.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		data, err := p.dashboardData(r, stats)
		if err != nil {
			p.Site.Error(w, r, http.StatusInternalServerError, "Não foi possível carregar o painel.")
			return
		}
		p.Site.Render(w, r, http.StatusOK, web.Meta{Title: "Painel administrativo", NoIndex: true, Admin: true}, dashboardPage(data))
	}
}

func (p *Platform) dashboardData(r *http.Request, stats *analytics.Store) (data dashboardData, err error) {
	ctx := r.Context()
	data.User = auth.Current(r)
	data.Analytics, err = stats.Summary(ctx, time.Now().AddDate(0, 0, -30))
	if err != nil {
		return data, err
	}
	data.Requests, err = p.Requests.Count(ctx, data.User)
	if err != nil {
		return data, err
	}
	data.Unread, err = p.Requests.Unread(ctx, data.User)
	if err != nil {
		return data, err
	}
	events, err := p.Content.ListPublic(ctx, "event")
	if err != nil {
		return data, err
	}
	data.Events = len(events)
	projects, err := p.Content.ListPublic(ctx, "project")
	if err != nil {
		return data, err
	}
	for _, project := range projects {
		if isOfficial(project) {
			data.Projects++
		}
	}
	if data.User.Role == auth.Admin {
		data.PendingAccess, err = p.Auth.PendingAccessCount(ctx)
		if err != nil {
			return data, err
		}
		data.BackupConfigured = p.Backup != nil
		data.Alerts, err = operations.Alerts(ctx, stats.DB(), data.BackupConfigured, time.Now())
		data.AlertError = err != nil
		if data.BackupConfigured {
			data.Backup, err = p.Backup.Status(ctx)
			data.AlertError = data.AlertError || err != nil
		}
	}
	return data, nil
}

func backupState(state string) string {
	switch state {
	case "running":
		return "Em execução"
	case "verified":
		return "Cópia externa verificada"
	case "error":
		return "Falha na última execução"
	default:
		return "Aguardando primeira execução"
	}
}
