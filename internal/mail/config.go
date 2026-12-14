package mail

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	stdmail "net/mail"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"cricidev/site/internal/web"
)

type Config struct {
	Key                 string
	AllowedHosts        []string
	AllowedPrivateHosts []string
	TestRecipients      []string
}

type Service struct {
	db               *sql.DB
	site             *web.Site
	cipher           cipher.AEAD
	allowed          map[string]bool
	private          map[string]bool
	testRecipients   []string
	recipientAllowed func(context.Context, int64, int64) (bool, error)
	send             func(context.Context, settings, string, []byte, func() error) error
	relay            transport
	testMu           sync.Mutex
	nextTest         time.Time
}

type settings struct {
	Revision int64
	Host     string
	Port     int
	Mode     string
	Sender   string
	Username string
	Secret   []byte
	Password string
}

type inputError string

func (e inputError) Error() string { return string(e) }

const (
	errConflict         = inputError("A configuração mudou. Recarregue a página antes de salvar.")
	errNotConfigured    = inputError("Configure o relay SMTP para iniciar as entregas.")
	errMissingKey       = inputError("Configure a chave externa para armazenar ou usar a senha do SMTP.")
	errUnreadableSecret = inputError("A chave atual não lê a senha salva. Informe uma nova senha para trocar a credencial.")
	errCredentialPair   = inputError("Para autenticação, informe usuário e senha. Para usar o relay sem autenticação, deixe o usuário vazio e apague a senha.")
)

func New(db *sql.DB, site *web.Site, cfg Config, recipientAllowed func(context.Context, int64, int64) (bool, error)) (*Service, error) {
	if recipientAllowed == nil {
		return nil, errors.New("SMTP requer uma verificação de acesso às solicitações")
	}
	s := &Service{db: db, site: site, recipientAllowed: recipientAllowed}
	s.allowed = make(map[string]bool)
	s.private = make(map[string]bool)
	for _, name := range cfg.AllowedHosts {
		if !validHost(name) {
			return nil, errors.New("SMTP_ALLOWED_HOSTS contém um nome DNS inválido")
		}
		s.allowed[canonicalHost(name)] = true
	}
	for _, name := range cfg.AllowedPrivateHosts {
		host := canonicalHost(name)
		if !s.allowed[host] {
			return nil, errors.New("SMTP_PRIVATE_RELAY_HOSTS deve listar apenas hosts de SMTP_ALLOWED_HOSTS")
		}
		s.private[host] = true
	}
	for _, address := range cfg.TestRecipients {
		if !validAddress(address) {
			return nil, errors.New("SMTP_TEST_RECIPIENTS contém um endereço inválido")
		}
		if !slices.Contains(s.testRecipients, address) {
			s.testRecipients = append(s.testRecipients, address)
		}
	}
	if cfg.Key != "" {
		key, err := base64.StdEncoding.DecodeString(cfg.Key)
		if err != nil || len(key) != 32 {
			return nil, errors.New("SMTP_MASTER_KEY deve codificar 32 bytes em base64")
		}
		block, err := aes.NewCipher(key)
		clear(key)
		if err != nil {
			return nil, err
		}
		s.cipher, err = cipher.NewGCMWithRandomNonce(block)
		if err != nil {
			return nil, err
		}
	}
	s.relay = transport{private: s.private, resolve: resolveRelay, dial: dialRelay}
	s.send = s.relay.send
	return s, nil
}

func canonicalHost(value string) string {
	return strings.TrimSuffix(strings.ToLower(strings.TrimSpace(value)), ".")
}

func validHost(value string) bool {
	host := canonicalHost(value)
	if _, err := netip.ParseAddr(host); err == nil {
		return false
	}
	if len(host) > 253 || !strings.Contains(host, ".") {
		return false
	}
	for label := range strings.SplitSeq(host, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, ch := range label {
			if (ch < 'a' || ch > 'z') && (ch < '0' || ch > '9') && ch != '-' {
				return false
			}
		}
	}
	return true
}

func validAddress(value string) bool {
	if len(value) == 0 || len(value) > 254 || strings.ContainsFunc(value, func(r rune) bool { return r < '!' || r > '~' }) {
		return false
	}
	local, domain, hasDomain := strings.Cut(value, "@")
	if !hasDomain || strings.ContainsAny(local, "<>\"") || !validHost(domain) {
		return false
	}
	parsed, err := stdmail.ParseAddress(value)
	return err == nil && parsed.Address == value && parsed.Name == ""
}

func (s *Service) validate(in settings) error {
	if !s.allowed[in.Host] {
		return inputError("Escolha um relay SMTP autorizado pela infraestrutura.")
	}
	if in.Port < 1 || in.Port > 65535 {
		return inputError("A porta do SMTP precisa estar entre 1 e 65535.")
	}
	if in.Mode != "starttls" && in.Mode != "tls" {
		return inputError("Selecione STARTTLS ou TLS direto.")
	}
	if !validAddress(in.Sender) {
		return inputError("Informe um único endereço válido para o remetente.")
	}
	if len(in.Username) > 254 || strings.ContainsFunc(in.Username, unicode.IsControl) {
		return inputError("Informe um usuário SMTP válido.")
	}
	if len(in.Password) > 1024 || strings.ContainsFunc(in.Password, unicode.IsControl) {
		return inputError("A senha do SMTP é longa demais ou contém caracteres de controle.")
	}
	return nil
}

func (s *Service) load(ctx context.Context) (settings, error) {
	return scanSettings(s.db.QueryRowContext(ctx, settingsQuery))
}

const settingsQuery = `SELECT revision, host, port, mode, sender, username, secret FROM smtp_settings WHERE id=1`

func scanSettings(row *sql.Row) (settings, error) {
	var cfg settings
	err := row.Scan(&cfg.Revision, &cfg.Host, &cfg.Port, &cfg.Mode, &cfg.Sender, &cfg.Username, &cfg.Secret)
	if errors.Is(err, sql.ErrNoRows) {
		return settings{Port: 587, Mode: "starttls"}, nil
	}
	return cfg, err
}

func secretContext(cfg settings) []byte {
	return []byte("crici-devs/smtp/v1\x00" + cfg.Host + "\x00" + cfg.Username)
}

func (s *Service) password(cfg settings) (string, error) {
	if len(cfg.Secret) == 0 {
		return "", nil
	}
	if s.cipher == nil {
		return "", errMissingKey
	}
	if cfg.Secret[0] != 1 {
		return "", errUnreadableSecret
	}
	value, err := s.cipher.Open(nil, nil, cfg.Secret[1:], secretContext(cfg))
	if err != nil {
		return "", errUnreadableSecret
	}
	defer clear(value)
	return string(value), nil
}

func (s *Service) checkedSettings(cfg settings) (settings, error) {
	if cfg.Revision == 0 {
		return settings{}, errNotConfigured
	}
	if err := s.validate(cfg); err != nil {
		return settings{}, err
	}
	if (cfg.Username == "") != (len(cfg.Secret) == 0) {
		return settings{}, errCredentialPair
	}
	password, err := s.password(cfg)
	cfg.Password = password
	return cfg, err
}

func (s *Service) save(ctx context.Context, in settings, erase bool, actorID int64) error {
	in.Host = canonicalHost(in.Host)
	in.Sender = strings.TrimSpace(in.Sender)
	if err := s.validate(in); err != nil {
		return err
	}
	if erase && in.Password != "" {
		return inputError("Escolha entre trocar ou apagar a senha.")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("abrir transação SMTP: %w", err)
	}
	defer tx.Rollback()
	current, err := scanSettings(tx.QueryRowContext(ctx, settingsQuery))
	if err != nil {
		return fmt.Errorf("ler configuração SMTP: %w", err)
	}
	if current.Revision != in.Revision {
		return errConflict
	}
	secret := current.Secret
	if erase {
		secret = nil
	} else if in.Password != "" {
		if s.cipher == nil {
			return errMissingKey
		}
		secret = s.cipher.Seal([]byte{1}, nil, []byte(in.Password), secretContext(in))
	} else if len(secret) > 0 && (current.Host != in.Host || current.Username != in.Username) {
		return inputError("Informe uma nova senha ou apague a credencial ao trocar relay ou usuário.")
	}
	if (in.Username == "") != (len(secret) == 0) {
		return errCredentialPair
	}
	in.Revision++
	_, err = tx.ExecContext(ctx, `INSERT INTO smtp_settings (id, revision, host, port, mode, sender, username, secret)
		VALUES (1, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT(id) DO UPDATE SET revision=excluded.revision,
		host=excluded.host, port=excluded.port, mode=excluded.mode, sender=excluded.sender, username=excluded.username, secret=excluded.secret`,
		in.Revision, in.Host, in.Port, in.Mode, in.Sender, in.Username, secret)
	if err != nil {
		return fmt.Errorf("salvar configuração SMTP: %w", err)
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO smtp_settings_history (revision, host, port, mode, sender, changed_by)
		VALUES (?, ?, ?, ?, ?, ?)`, in.Revision, in.Host, in.Port, in.Mode, in.Sender, actorID)
	if err != nil {
		return fmt.Errorf("registrar alteração SMTP: %w", err)
	}
	return tx.Commit()
}
