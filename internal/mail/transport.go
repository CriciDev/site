package mail

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"net/netip"
	"net/smtp"
	"net/textproto"
	"strconv"
	"time"
)

const deliveryTimeout = 12 * time.Second

var errAmbiguousDelivery = errors.New("SMTP não confirmou o resultado da entrega")

type transport struct {
	private map[string]bool
	resolve func(context.Context, string) ([]netip.Addr, error)
	dial    func(context.Context, string) (net.Conn, error)
	roots   *x509.CertPool
}

func resolveRelay(ctx context.Context, host string) ([]netip.Addr, error) {
	return net.DefaultResolver.LookupNetIP(ctx, "ip", host+".")
}

func dialRelay(ctx context.Context, address string) (net.Conn, error) {
	dialer := net.Dialer{Timeout: 3 * time.Second}
	return dialer.DialContext(ctx, "tcp", address)
}

var specialNetworks = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("168.63.129.16/32"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("2001::/23"),
	netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("3fff::/20"),
	netip.MustParsePrefix("fd00:ec2::254/128"),
}

var globalIPv6 = netip.MustParsePrefix("2000::/3")

func allowedRelayAddress(ip netip.Addr, private bool) bool {
	ip = ip.Unmap()
	if ip.Zone() != "" || !ip.IsGlobalUnicast() {
		return false
	}
	for _, block := range specialNetworks {
		if block.Contains(ip) {
			return false
		}
	}
	if ip.IsPrivate() {
		return private
	}
	return ip.Is4() || globalIPv6.Contains(ip)
}

func (t transport) connect(ctx context.Context, cfg settings) (net.Conn, error) {
	addresses, err := t.resolve(ctx, cfg.Host)
	if err != nil {
		return nil, err
	}
	for _, address := range addresses {
		if !allowedRelayAddress(address, t.private[cfg.Host]) {
			return nil, errors.New("relay SMTP resolveu para um endereço não autorizado")
		}
	}
	for _, address := range addresses[:min(len(addresses), 4)] {
		conn, err := t.dial(ctx, net.JoinHostPort(address.Unmap().String(), strconv.Itoa(cfg.Port)))
		if err == nil {
			return conn, nil
		}
	}
	return nil, errors.New("relay SMTP indisponível")
}

func (t transport) send(ctx context.Context, cfg settings, recipient string, message []byte, beforeContent func() error) error {
	return t.withClient(ctx, cfg, func(client *smtp.Client) error {
		return sendMessage(client, cfg.Sender, recipient, message, beforeContent)
	})
}

func (t transport) withClient(ctx context.Context, cfg settings, task func(*smtp.Client) error) error {
	ctx, cancel := context.WithTimeout(ctx, deliveryTimeout)
	defer cancel()
	raw, err := t.connect(ctx, cfg)
	if err != nil {
		return err
	}
	defer raw.Close()
	stop := context.AfterFunc(ctx, func() { _ = raw.Close() })
	defer stop()
	deadline, _ := ctx.Deadline()
	if err := raw.SetDeadline(deadline); err != nil {
		return err
	}

	tlsConfig := &tls.Config{ServerName: cfg.Host, MinVersion: tls.VersionTLS12, RootCAs: t.roots}
	conn := raw
	if cfg.Mode == "tls" {
		secure := tls.Client(raw, tlsConfig)
		if err := secure.HandshakeContext(ctx); err != nil {
			return err
		}
		conn = secure
	}
	client, err := smtp.NewClient(conn, cfg.Host)
	if err != nil {
		return err
	}
	if cfg.Mode == "starttls" {
		if ok, _ := client.Extension("STARTTLS"); !ok {
			return errors.New("relay não oferece STARTTLS")
		}
		if err := client.StartTLS(tlsConfig); err != nil {
			return err
		}
	}
	if cfg.Username != "" {
		if err := client.Auth(smtp.PlainAuth("", cfg.Username, cfg.Password, cfg.Host)); err != nil {
			return err
		}
	}
	return task(client)
}

func sendMessage(client *smtp.Client, sender, recipient string, message []byte, beforeContent func() error) error {
	if err := client.Mail(sender); err != nil {
		return err
	}
	if err := client.Rcpt(recipient); err != nil {
		return err
	}
	data, err := client.Data()
	if err != nil {
		return err
	}
	if beforeContent != nil {
		if err := beforeContent(); err != nil {
			return err
		}
	}
	if _, err := data.Write(message); err != nil {
		return err
	}
	if err := data.Close(); err != nil {
		var status *textproto.Error
		if errors.As(err, &status) && (status.Code/100 == 4 || status.Code/100 == 5) {
			return err
		}
		return errAmbiguousDelivery
	}
	return nil
}
