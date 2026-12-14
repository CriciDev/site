package mail

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"mime"
	"mime/quotedprintable"
	"strings"
	"time"
)

const maxAttempts = 5

var errDeliveryDenied = errors.New("destinatário já não pode receber esta notificação")

type job struct {
	ID        int64
	RequestID int64
	Recipient int64
	Attempts  int
}

func (s *Service) Run(ctx context.Context) {
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	for ctx.Err() == nil {
		if err := s.process(ctx); err != nil && ctx.Err() == nil {
			log.Print("falha ao processar a fila SMTP")
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func (s *Service) process(ctx context.Context) error {
	now := time.Now().Unix()
	if _, err := s.db.ExecContext(ctx, `UPDATE email_outbox SET failed_at=?, last_error='exhausted'
		WHERE next_attempt_at<=? AND attempts>=? AND sent_at IS NULL AND failed_at IS NULL`, now, now, maxAttempts); err != nil {
		return err
	}
	for range 8 {
		cfg, err := s.load(ctx)
		if err != nil {
			return err
		}
		cfg, err = s.checkedSettings(cfg)
		if err != nil {
			// Keep the queue intact while the relay or decryption key is unavailable.
			return nil
		}
		work, err := s.claim(ctx, time.Now())
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := s.deliver(ctx, cfg, work); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) claim(ctx context.Context, now time.Time) (job, error) {
	var work job
	err := s.db.QueryRowContext(ctx, `UPDATE email_outbox SET next_attempt_at=?, attempts=attempts+1
		WHERE id=(SELECT id FROM email_outbox WHERE next_attempt_at<=? AND attempts<?
			AND sent_at IS NULL AND failed_at IS NULL ORDER BY next_attempt_at, id LIMIT 1)
		RETURNING id, request_id, recipient_id, attempts`, now.Add(time.Minute).Unix(), now.Unix(), maxAttempts).
		Scan(&work.ID, &work.RequestID, &work.Recipient, &work.Attempts)
	return work, err
}

func (s *Service) recipient(ctx context.Context, work job) (string, error) {
	allowed, err := s.recipientAllowed(ctx, work.RequestID, work.Recipient)
	if err != nil {
		return "", err
	}
	if !allowed {
		return "", errDeliveryDenied
	}
	var address string
	err = s.db.QueryRowContext(ctx, `SELECT COALESCE(notification_email, '') FROM admins
		WHERE github_id=? AND active=1`, work.Recipient).Scan(&address)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !validAddress(address)) {
		return "", errDeliveryDenied
	}
	return address, err
}

func (s *Service) deliver(ctx context.Context, cfg settings, work job) error {
	address, err := s.recipient(ctx, work)
	if err == nil {
		path := fmt.Sprintf("/admin/solicitacoes/%d", work.RequestID)
		link := s.site.PublicURL(path)
		msg := emailMessage(cfg.Sender, address, fmt.Sprintf("%s#%d", link, work.ID), "Nova solicitação no Criciúma Devs",
			"Há uma nova solicitação na central. Entre no painel para consultar a referência.\r\n\r\n"+link+"\r\n")
		err = s.send(ctx, cfg, address, msg, func() error {
			current, err := s.recipient(ctx, work)
			if err != nil {
				return err
			}
			if current != address {
				return errDeliveryDenied
			}
			// Persist the uncertain state before sending DATA so a restart cannot resend it blindly.
			result, err := s.db.ExecContext(ctx, `UPDATE email_outbox SET failed_at=unixepoch(), last_error='ambiguous'
				WHERE id=? AND attempts=? AND sent_at IS NULL AND failed_at IS NULL`, work.ID, work.Attempts)
			if err != nil {
				return err
			}
			rows, err := result.RowsAffected()
			if err == nil && rows != 1 {
				return errDeliveryDenied
			}
			return err
		})
	}
	now := time.Now()
	var sentAt, failedAt sql.NullInt64
	next := now.Unix()
	reason := ""
	switch {
	case err == nil:
		sentAt = sql.NullInt64{Int64: next, Valid: true}
	case errors.Is(err, errDeliveryDenied):
		reason = "denied"
	case errors.Is(err, errAmbiguousDelivery):
		reason = "ambiguous"
	case work.Attempts >= maxAttempts:
		reason = "exhausted"
	default:
		reason = "retry"
		delays := [...]time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute, time.Hour}
		next = now.Add(delays[work.Attempts-1]).Unix()
	}
	if reason != "" && reason != "retry" {
		failedAt = sql.NullInt64{Int64: next, Valid: true}
	}
	_, err = s.db.ExecContext(ctx, `UPDATE email_outbox SET sent_at=?, failed_at=?, next_attempt_at=?, last_error=?
		WHERE id=? AND attempts=? AND sent_at IS NULL`, sentAt, failedAt, next, reason, work.ID, work.Attempts)
	return err
}

func emailMessage(sender, recipient, reference, subject, body string) []byte {
	var message bytes.Buffer
	digest := sha256.Sum256([]byte(reference))
	_, domain, _ := strings.Cut(sender, "@")
	fmt.Fprintf(&message, "From: <%s>\r\nTo: <%s>\r\nDate: %s\r\nMessage-ID: <%x@%s>\r\n",
		sender, recipient, time.Now().UTC().Format(time.RFC1123Z), digest[:16], domain)
	fmt.Fprintf(&message, "Subject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n",
		mime.QEncoding.Encode("UTF-8", subject))
	encoded := quotedprintable.NewWriter(&message)
	_, _ = encoded.Write([]byte(body))
	_ = encoded.Close()
	return message.Bytes()
}
