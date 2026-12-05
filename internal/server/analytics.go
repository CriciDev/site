package server

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"sync"
	"time"

	"cricidev/site/internal/analytics"
)

func platformEventsHandler(store *analytics.Store) http.HandlerFunc {
	var limiter analyticsLimiter
	var origin http.CrossOriginProtection
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if origin.Check(r) != nil {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if r.Header.Get("DNT") == "1" || r.Header.Get("Sec-GPC") == "1" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		now := time.Now().UTC()
		peer, _, _ := net.SplitHostPort(r.RemoteAddr)
		if !limiter.allow(peer, now) {
			w.Header().Set("Retry-After", "60")
			http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
			return
		}
		mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if mediaType != "application/json" {
			http.Error(w, "expected application/json", http.StatusUnsupportedMediaType)
			return
		}
		var event analytics.Event
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&event); err != nil || decoder.Decode(new(any)) != io.EOF {
			http.Error(w, "invalid event body", http.StatusBadRequest)
			return
		}
		if err := store.Ingest(r.Context(), event, now); err != nil {
			switch {
			case errors.Is(err, analytics.ErrUntrackedPath):
				w.WriteHeader(http.StatusNoContent)
			case errors.Is(err, analytics.ErrInvalidEvent):
				http.Error(w, "invalid event", http.StatusBadRequest)
			default:
				http.Error(w, "failed to store event", http.StatusServiceUnavailable)
			}
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)
		_, _ = io.WriteString(w, "{\"ok\":true}\n")
	}
}

type analyticsLimiter struct {
	mu      sync.Mutex
	started time.Time
	count   int
	peers   map[string]int
}

func (l *analyticsLimiter) allow(peer string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.started.IsZero() || now.Sub(l.started) >= time.Minute {
		l.started = now
		l.count = 0
		l.peers = make(map[string]int)
	}
	// Direct peers are counted together behind a proxy. Forwarding headers are untrusted.
	if l.count >= 1_000 || l.peers[peer] >= 240 {
		return false
	}
	l.count++
	l.peers[peer]++
	return true
}
