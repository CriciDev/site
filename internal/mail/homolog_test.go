package mail

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"cricidev/site/internal/requests"
)

func TestHomologacaoSMTP(t *testing.T) {
	password := os.Getenv("CRICIDEV_LAB_SMTP_PASSWORD")
	if password == "" {
		t.Skip("Mailpit disponível somente no laboratório Docker")
	}
	const relay = "smtp.cricidev.test"
	fixture := testService(t, func(context.Context, int64, int64) (bool, error) { return false, nil })
	inbox := requests.New(fixture.db)
	s, err := New(fixture.db, fixture.site, Config{
		Key: os.Getenv("CRICIDEV_LAB_SMTP_KEY"), AllowedHosts: []string{relay},
		AllowedPrivateHosts: []string{relay},
	}, inbox.RecipientAllowed)
	if err != nil {
		t.Fatal(err)
	}
	var runID [6]byte
	rand.Read(runID[:])
	recipient := "operador-" + hex.EncodeToString(runID[:]) + "@example.test"
	perform(t, s, "INSERT INTO admins(github_id, role, active, restricted, notification_email) VALUES(42,'admin',1,1,?)", recipient)
	perform(t, s, "INSERT INTO admins(github_id, role, active, notification_email) VALUES(43,'admin',1,'sem-escopo@example.test')")
	requestID, err := inbox.Submit(t.Context(), requests.Submission{
		Type: requests.Privacy, Origin: requests.Web, Name: "PESSOA-SINTETICA", Contact: "contato-sintetico@example.test",
		Title: "TITULO-SINTETICO", Description: "DETALHE-SINTETICO no laboratório.", Extra: "{}",
	})
	if err != nil {
		t.Fatal(err)
	}
	var recipients int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM email_outbox WHERE request_id=?", requestID).Scan(&recipients); err != nil || recipients != 1 {
		t.Fatalf("destinatários inesperados para a solicitação restrita: %d, %v", recipients, err)
	}

	cfg := settings{
		Host: relay, Port: 1025, Mode: "starttls", Sender: "avisos@example.test",
		Username: "operador", Password: "credencial-sintetica-invalida",
	}
	if err := s.save(t.Context(), cfg, false, 42); err != nil {
		t.Fatal(err)
	}
	if err := s.CheckRelay(t.Context()); err == nil {
		t.Fatal("sondagem de operação aceitou credencial inválida")
	}
	if err := s.process(t.Context()); err != nil {
		t.Fatal(err)
	}
	var attempts int
	var reason string
	var sent bool
	if err := s.db.QueryRow(`SELECT attempts,last_error,sent_at IS NOT NULL FROM email_outbox WHERE request_id=?`, requestID).
		Scan(&attempts, &reason, &sent); err != nil || attempts != 1 || reason != "retry" || sent {
		t.Fatalf("rejeição SMTP não manteve a mensagem na fila: tentativas=%d estado=%q entregue=%v, erro=%v", attempts, reason, sent, err)
	}
	assertCaptured(t, recipient, "")

	cfg.Revision, cfg.Password = 1, password
	if err := s.save(t.Context(), cfg, false, 42); err != nil {
		t.Fatal(err)
	}
	saved, err := s.load(t.Context())
	if err != nil || len(saved.Secret) == 0 || bytes.Contains(saved.Secret, []byte(password)) {
		t.Fatal("a credencial SMTP não ficou cifrada no SQLite")
	}
	if err := s.CheckRelay(t.Context()); err != nil {
		t.Fatal("sondagem de operação SMTP não confirmou a recuperação:", err)
	}
	assertCaptured(t, recipient, "")

	// Avançar somente o relógio de retry da fixture para exercitar a tentativa sem esperar um minuto.
	perform(t, s, "UPDATE email_outbox SET next_attempt_at=0 WHERE request_id=?", requestID)
	for range 2 {
		if err := s.process(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.db.QueryRow(`SELECT attempts,last_error,sent_at IS NOT NULL FROM email_outbox WHERE request_id=?`, requestID).
		Scan(&attempts, &reason, &sent); err != nil || attempts != 2 || reason != "" || !sent {
		t.Fatalf("recuperação SMTP não confirmou a mensagem: tentativas=%d estado=%q entregue=%v, erro=%v", attempts, reason, sent, err)
	}
	assertCaptured(t, recipient, fmt.Sprintf("/admin/solicitacoes/%d", requestID))
}

func assertCaptured(t *testing.T, recipient, expectedPath string) {
	t.Helper()
	var inbox struct {
		Messages []struct {
			ID string
			To []struct{ Address string }
		}
	}
	readCapture(t, "/api/v1/messages", &inbox)
	var matching []string
	for _, msg := range inbox.Messages {
		for _, to := range msg.To {
			if to.Address == recipient {
				matching = append(matching, msg.ID)
			}
		}
	}
	if expectedPath == "" {
		if len(matching) != 0 {
			t.Fatal("o relay capturou e-mail após rejeitar a autenticação")
		}
		return
	}
	if len(matching) != 1 {
		t.Fatalf("esperava uma entrega no capturador, recebidas %d", len(matching))
	}
	var message struct{ Text string }
	readCapture(t, "/api/v1/message/"+url.PathEscape(matching[0]), &message)
	if !strings.Contains(message.Text, expectedPath) || strings.Contains(strings.ToLower(message.Text), "-sintetico") {
		t.Fatal("notificação capturada não contém a referência ou contém dados privados da solicitação")
	}
}

func readCapture(t *testing.T, path string, dest any) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://smtp:8025"+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("Mailpit retornou status %d", res.StatusCode)
	}
	if err := json.NewDecoder(res.Body).Decode(dest); err != nil {
		t.Fatal(err)
	}
}
