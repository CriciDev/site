package mail

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"cricidev/site/db"
	"cricidev/site/internal/auth"
	"cricidev/site/internal/web"
	_ "modernc.org/sqlite"
)

func testService(t *testing.T, allow func(context.Context, int64, int64) (bool, error)) *Service {
	t.Helper()
	conn, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	conn.SetMaxOpenConns(1)
	schema, err := os.ReadFile("../../db/schema.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec("PRAGMA foreign_keys=ON; " + string(schema)); err != nil {
		t.Fatal(err)
	}
	if err := db.Apply(t.Context(), conn); err != nil {
		t.Fatal(err)
	}
	service, err := New(conn, &web.Site{BaseURL: "https://portal.example.test"}, Config{
		Key:          base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{42}, 32)),
		AllowedHosts: []string{"relay.example.test", "other.example.test"},
	}, allow)
	if err != nil {
		t.Fatal(err)
	}
	return service
}

func perform(t *testing.T, s *Service, query string, args ...any) {
	t.Helper()
	if _, err := s.db.ExecContext(t.Context(), query, args...); err != nil {
		t.Fatal(err)
	}
}

func TestCredentialSavedEncryptedAndNeverRendered(t *testing.T) {
	s := testService(t, func(context.Context, int64, int64) (bool, error) { return false, nil })
	first := settings{
		Host: "relay.example.test", Port: 587, Mode: "starttls", Sender: "notify@example.test",
		Username: "mailer", Password: "TEST-CREDENTIAL-738392-DO-NOT-EMIT",
	}
	if err := s.save(t.Context(), first, false, 9); err != nil {
		t.Fatal(err)
	}
	got, err := s.load(t.Context())
	if err != nil || got.Password != "" || got.Revision != 1 || len(got.Secret) == 0 || bytes.Contains(got.Secret, []byte(first.Password)) {
		t.Fatal("stored settings did not isolate the encrypted credential")
	}
	if secret, err := s.password(got); err != nil || secret != first.Password {
		t.Fatal("saved SMTP credential could not be decrypted")
	}
	response := httptest.NewRecorder()
	s.renderConfig(response, httptest.NewRequest(http.MethodGet, "https://portal.example.test/admin/smtp", nil), http.StatusOK, "", "")
	if response.Code != 200 || strings.Contains(response.Body.String(), first.Password) {
		t.Fatalf("unsafe or unsuccessful SMTP view, status %d", response.Code)
	}
	if err := s.save(t.Context(), first, false, 9); !errors.Is(err, errConflict) {
		t.Fatalf("stale revision accepted: %v", err)
	}
	got.Host = "other.example.test"
	if _, err := s.password(got); !errors.Is(err, errUnreadableSecret) {
		t.Fatalf("secret accepted for a different relay: %v", err)
	}
	if err := s.save(t.Context(), got, false, 9); err == nil {
		t.Fatal("previous credential silently copied to another relay")
	}
	got.Username = ""
	if err := s.save(t.Context(), got, true, 9); err != nil {
		t.Fatalf("could not explicitly clear the credential: %v", err)
	}
	cleared, err := s.load(t.Context())
	if err != nil || len(cleared.Secret) != 0 || cleared.Revision != 2 {
		t.Fatal("credential was not cleared or history revision was lost")
	}
	var versions int
	if err := s.db.QueryRow("SELECT count(*) FROM smtp_settings_history").Scan(&versions); err != nil || versions != 2 {
		t.Fatalf("history count %d, error %v", versions, err)
	}
}

func TestOutboxRetriesAndRechecksRecipient(t *testing.T) {
	allowed := true
	s := testService(t, func(context.Context, int64, int64) (bool, error) { return allowed, nil })
	perform(t, s, "INSERT INTO admins(github_id, role, active, notification_email) VALUES (42,'admin',1,'owner@example.test')")
	queue := func(id int64) {
		t.Helper()
		perform(t, s, `INSERT INTO admin_requests(id,type,origin,name,contact,title,description,extra)
			VALUES (?,'privacy','web','PRIVATE REPORTER','PERSONAL CONTACT','PRIVATE TITLE','PRIVATE CASE','{}')`, id)
		perform(t, s, "INSERT INTO email_outbox(request_id,recipient_id) VALUES (?,42)", id)
	}
	assertState := func(id int64, attempts int, reason string, sent, failed bool) {
		t.Helper()
		var gotAttempts int
		var gotReason string
		var gotSent, gotFailed bool
		err := s.db.QueryRow(`SELECT attempts,last_error,sent_at IS NOT NULL,failed_at IS NOT NULL
			FROM email_outbox WHERE request_id = ?`, id).Scan(&gotAttempts, &gotReason, &gotSent, &gotFailed)
		if err != nil || gotAttempts != attempts || gotReason != reason || gotSent != sent || gotFailed != failed {
			t.Fatalf("request %d state (%d, %q, %t, %t), %v", id, gotAttempts, gotReason, gotSent, gotFailed, err)
		}
	}
	process := func() {
		t.Helper()
		if err := s.process(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	queue(101)
	process()
	assertState(101, 0, "", false, false)
	if err := s.save(t.Context(), settings{Host: "relay.example.test", Port: 465, Mode: "tls", Sender: "notify@example.test"}, false, 42); err != nil {
		t.Fatal(err)
	}
	calls := 0
	s.send = func(_ context.Context, _ settings, recipient string, msg []byte, prepare func() error) error {
		calls++
		if calls == 1 {
			return errors.New("temporary transport failure")
		}
		if recipient != "owner@example.test" || !bytes.Contains(msg, []byte("https://portal.example.test/admin/solicitacoes/101")) || bytes.Contains(msg, []byte("PRIVATE")) || bytes.Contains(msg, []byte("PERSONAL")) {
			t.Fatal("notification is missing the protected link or includes private content")
		}
		if err := prepare(); err != nil {
			return err
		}
		assertState(101, 2, "ambiguous", false, true)
		return nil
	}
	process()
	assertState(101, 1, "retry", false, false)
	process()
	if calls != 1 {
		t.Fatal("queue ignored the retry interval")
	}
	perform(t, s, "UPDATE email_outbox SET next_attempt_at = 0")
	process()
	process()
	assertState(101, 2, "", true, false)
	if calls != 2 {
		t.Fatal("already accepted message was sent again")
	}

	queue(102)
	allowed = false
	process()
	assertState(102, 1, "denied", false, true)
	if calls != 2 {
		t.Fatal("sent a revoked recipient a notification")
	}
	if entries, err := s.recentDeliveries(t.Context(), 42); err != nil || len(entries) != 0 {
		t.Fatalf("delivery list leaked newly restricted requests: %v", err)
	}

	queue(103)
	allowed = true
	s.send = func(_ context.Context, _ settings, _ string, _ []byte, prepare func() error) error {
		calls++
		if err := prepare(); err != nil {
			return err
		}
		return errAmbiguousDelivery
	}
	process()
	assertState(103, 1, "ambiguous", false, true)
	perform(t, s, "UPDATE email_outbox SET next_attempt_at = 0")
	process()
	if calls != 3 {
		t.Fatal("uncertain SMTP acceptance retried without checking the relay")
	}
	list, err := s.recentDeliveries(t.Context(), 42)
	if err != nil || len(list) != 2 || list[0].URL != fmt.Sprintf("/admin/solicitacoes/%d", 103) {
		t.Fatalf("delivery list hid eligible jobs or showed denied jobs: %v", err)
	}

	queue(104)
	s.send = func(_ context.Context, _ settings, _ string, _ []byte, prepare func() error) error {
		allowed = false
		return prepare()
	}
	process()
	assertState(104, 1, "denied", false, true)
}

func TestSMTPFormsRequireAdminCSRFAndApprovedRecipient(t *testing.T) {
	s := testService(t, func(context.Context, int64, int64) (bool, error) { return false, nil })
	s.site.BaseURL = "http://localhost"
	s.testRecipients = []string{"smtp-test@example.test"}
	csrf := base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{70}, 32))
	session := func(id int64, role string) string {
		t.Helper()
		token := base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{byte(id)}, 32))
		hash := sha256.Sum256([]byte(token))
		perform(t, s, "INSERT INTO admins(github_id,role,active) VALUES (?,?,1)", id, role)
		perform(t, s, `INSERT INTO sessions_admin(token_hash,github_id,csrf,expires_at,idle_until)
			VALUES (?,?,?,unixepoch()+3600,unixepoch()+3600)`, hash[:], id, csrf)
		return token
	}
	admin := session(71, auth.Admin)
	organizer := session(72, auth.Organizer)
	gate, err := auth.New(t.Context(), s.db, s.site, auth.Config{ClientID: "test-only", ClientSecret: "test-only"})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	s.Register(mux, gate)
	do := func(path string, form url.Values, token string, expected int) {
		t.Helper()
		r := httptest.NewRequest(http.MethodPost, "http://localhost"+path, strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("Origin", "http://localhost")
		if token != "" {
			r.AddCookie(&http.Cookie{Name: "cricidev_admin_session", Value: token})
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != expected || !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
			t.Fatalf("%s returned HTTP %d instead of %d or incorrect cache control", path, w.Code, expected)
		}
	}
	form := url.Values{
		"revision": {"0"}, "host": {testRelay}, "port": {"587"}, "mode": {"starttls"}, "sender": {"notify@example.test"},
	}
	do("/admin/smtp", form, "", http.StatusForbidden)
	do("/admin/smtp", form, admin, http.StatusForbidden)
	form.Set("csrf", csrf)
	do("/admin/smtp", form, organizer, http.StatusForbidden)
	form.Set("host", "outside.example.test")
	do("/admin/smtp", form, admin, http.StatusUnprocessableEntity)
	form.Set("host", testRelay)
	do("/admin/smtp", form, admin, http.StatusOK)

	sends := 0
	s.send = func(_ context.Context, _ settings, to string, _ []byte, _ func() error) error {
		if to != "smtp-test@example.test" {
			t.Fatal("test sent to an address outside the infrastructure allowlist")
		}
		sends++
		return nil
	}
	test := url.Values{"csrf": {csrf}, "recipient": {"other@example.test"}}
	do("/admin/smtp/testar", test, admin, http.StatusForbidden)
	test.Set("recipient", "smtp-test@example.test")
	do("/admin/smtp/testar", test, organizer, http.StatusForbidden)
	do("/admin/smtp/testar", test, admin, http.StatusOK)
	do("/admin/smtp/testar", test, admin, http.StatusTooManyRequests)
	if sends != 1 {
		t.Fatalf("expected one controlled delivery, got %d", sends)
	}
}
