package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestPlatformAnalyticsRejectsInvalidOrUnwantedRequests(t *testing.T) {
	const valid = `{"type":"pageview","session_id":"session-test","path":"/"}`
	for _, tc := range []struct {
		name, header, value, body string
		status                    int
	}{
		{"cross-site", "Sec-Fetch-Site", "cross-site", valid, http.StatusForbidden},
		{"untrusted origin", "Origin", "https://example.test", valid, http.StatusForbidden},
		{"DNT", "DNT", "1", valid, http.StatusNoContent},
		{"GPC", "Sec-GPC", "1", valid, http.StatusNoContent},
		{"multiple documents", "", "", valid + valid, http.StatusBadRequest},
		{"unexpected fields", "", "", `{"unknown":"conteúdo privado"}`, http.StatusBadRequest},
		{"large body", "", "", strings.Repeat(" ", 20<<10) + valid, http.StatusBadRequest},
		{"incorrect content type", "Content-Type", "text/plain", valid, http.StatusUnsupportedMediaType},
	} {
		t.Run(tc.name, func(t *testing.T) {
			handler := platformEventsHandler(nil)
			request := httptest.NewRequest(http.MethodPost, "/api/events", strings.NewReader(tc.body))
			request.Header.Set("Content-Type", "application/json")
			if tc.header != "" {
				request.Header.Set(tc.header, tc.value)
			}
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != tc.status {
				t.Fatalf("got %d want %d", response.Code, tc.status)
			}
		})
	}
}

func TestPlatformAnalyticsLimitsPeerAndTotalTraffic(t *testing.T) {
	now := time.Now()
	var limiter analyticsLimiter
	for i := 0; i < 240; i++ {
		if !limiter.allow("one-peer", now) {
			t.Fatalf("peer quota closed at %d", i)
		}
	}
	if limiter.allow("one-peer", now) || !limiter.allow("other-peer", now) {
		t.Fatal("peer rate limit should apply independently")
	}
	for i := 241; i < 1000; i++ {
		if !limiter.allow(time.Unix(int64(i), 0).String(), now) {
			t.Fatalf("global quota closed at %d", i)
		}
	}
	if limiter.allow("new-peer", now) || !limiter.allow("one-peer", now.Add(time.Minute)) {
		t.Fatal("global rate limit should reset after one minute")
	}
}
