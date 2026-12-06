package analytics

import (
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"
)

type EventType string

const (
	EventPageview     EventType = "pageview"
	EventClick        EventType = "click"
	EventSessionStart EventType = "session_start"
	EventSessionEnd   EventType = "session_end"
	EventHeartbeat    EventType = "heartbeat"
)

type Event struct {
	ID         string    `json:"id"`
	Type       EventType `json:"type"`
	SessionID  string    `json:"session_id"`
	Path       string    `json:"path"`
	Target     string    `json:"target,omitempty"`
	Sequence   int64     `json:"sequence,omitempty"`
	DurationMS int64     `json:"duration_ms,omitempty"`

	// Older clients still send these fields. Ingest never stores them.
	Label     string          `json:"label,omitempty"`
	Referrer  string          `json:"referrer,omitempty"`
	Metadata  json.RawMessage `json:"metadata,omitempty"`
	CreatedAt time.Time       `json:"created_at,omitempty"`
}

const WhatsApp = "whatsapp"

var (
	ErrUntrackedPath = errors.New("untracked path")
	ErrInvalidEvent  = errors.New("invalid event")
	identifier       = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,128}$`)
	publicSlug       = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
)

func (e Event) Validate() error {
	if e.Type == "" {
		return errors.New("event type is required")
	}

	switch e.Type {
	case EventPageview, EventClick, EventSessionStart, EventSessionEnd, EventHeartbeat:
	default:
		return errors.New("invalid event type")
	}

	if !identifier.MatchString(e.SessionID) || (e.ID != "" && !identifier.MatchString(e.ID)) {
		return errors.New("invalid event or session id")
	}
	if e.Sequence < 0 || e.Sequence > 1_000_000 {
		return errors.New("invalid event sequence")
	}

	if strings.TrimSpace(e.Path) == "" {
		return errors.New("path is required")
	}
	if len(e.Path) > 2048 {
		return errors.New("path is too long")
	}

	if e.DurationMS < 0 {
		return errors.New("duration must be positive")
	}
	if e.DurationMS > int64(24*time.Hour/time.Millisecond) {
		return errors.New("duration is too long")
	}

	if len(e.Target) > 256 {
		return errors.New("target is too long")
	}
	if len(e.Label) > 256 {
		return errors.New("label is too long")
	}
	if len(e.Referrer) > 2048 {
		return errors.New("referrer is too long")
	}
	if len(e.Metadata) > 8192 {
		return errors.New("metadata is too large")
	}

	return nil
}

func trackedPath(raw string) string {
	path := strings.TrimRight(strings.SplitN(strings.SplitN(raw, "?", 2)[0], "#", 2)[0], "/")
	if path == "" && strings.HasPrefix(raw, "/") {
		return "/"
	}
	switch path {
	case "/eventos", "/galeria", "/projetos", "/vagas", "/sobre", "/apoie", "/contato",
		"/conduta", "/privacidade", "/ecossistema", "/conhecimento", "/colaboradores",
		"/eventos/:evento", "/galeria/midia/:registro", "/projetos/:projeto", "/retrospectiva/:ano":
		return path
	case "/eventos/sugerir", "/eventos/palestrar", "/projetos/sugerir":
		return ""
	}
	// A client can put private data in a slug, so store only the public route pattern.
	for _, route := range []struct{ prefix, pattern string }{
		{"/eventos/", "/eventos/:evento"},
		{"/galeria/midia/", "/galeria/midia/:registro"},
		{"/projetos/", "/projetos/:projeto"},
		{"/retrospectiva/", "/retrospectiva/:ano"},
	} {
		if slug, ok := strings.CutPrefix(path, route.prefix); ok && publicSlug.MatchString(slug) {
			return route.pattern
		}
	}
	return ""
}

func clickTarget(target string) string {
	switch {
	case target == WhatsApp || strings.HasPrefix(target, "cta_join_"):
		return WhatsApp
	case target == "github" || strings.HasPrefix(target, "cta_github_") || strings.HasPrefix(target, "cta_project_"):
		return "github"
	case target == "registration":
		return "registration"
	default:
		return "other"
	}
}
