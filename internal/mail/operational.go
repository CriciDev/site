package mail

import (
	"context"
	"net/smtp"
)

// CheckRelay exercises TLS and authentication without submitting a message or using the outbox.
func (s *Service) CheckRelay(ctx context.Context) error {
	cfg, err := s.load(ctx)
	if err != nil || cfg.Revision == 0 {
		return err
	}
	cfg, err = s.checkedSettings(cfg)
	if err != nil {
		return err
	}
	return s.relay.withClient(ctx, cfg, (*smtp.Client).Noop)
}
