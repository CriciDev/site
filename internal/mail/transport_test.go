package mail

import (
	"bufio"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/netip"
	"strings"
	"testing"
	"time"
)

const testRelay = "relay.example.test"

func TestSMTPTransportRequiresVerifiedTLS(t *testing.T) {
	public, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), DNSNames: []string{testRelay}, NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, public, key)
	if err != nil {
		t.Fatal(err)
	}
	certificate, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(certificate)
	serverTLS := &tls.Config{
		Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}},
		MinVersion:   tls.VersionTLS12,
	}
	for _, mode := range []string{"tls", "starttls", "no-starttls"} {
		t.Run(mode, func(t *testing.T) {
			fromClient, fromServer := net.Pipe()
			defer fromClient.Close()
			defer fromServer.Close()
			if err := fromServer.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() { done <- simulateRelay(fromServer, serverTLS, mode) }()
			transport := transport{
				roots: pool,
				resolve: func(_ context.Context, host string) ([]netip.Addr, error) {
					if host != testRelay {
						return nil, fmt.Errorf("unexpected DNS target %q", host)
					}
					return []netip.Addr{netip.MustParseAddr("8.8.4.4")}, nil
				},
				dial: func(_ context.Context, remote string) (net.Conn, error) {
					if remote != "8.8.4.4:587" {
						return nil, fmt.Errorf("unverified socket target %q", remote)
					}
					return fromClient, nil
				},
			}
			wireMode := mode
			if wireMode == "no-starttls" {
				wireMode = "starttls"
			}
			confirmed := false
			err := transport.send(t.Context(), settings{
				Host: testRelay, Port: 587, Mode: wireMode, Sender: "notify@example.test", Username: "relay", Password: "test-password",
			}, "test@example.test", []byte("Test body\r\n"), func() error {
				confirmed = true
				return nil
			})
			if mode == "no-starttls" {
				if err == nil || confirmed {
					t.Fatal("client sent a message via plain text")
				}
			} else if err != nil || !confirmed {
				t.Fatalf("verified TLS delivery failed: %v", err)
			}
			if err := <-done; err != nil {
				t.Fatal(err)
			}
		})
	}
}

func simulateRelay(conn net.Conn, serverTLS *tls.Config, mode string) error {
	if mode == "tls" {
		conn = tls.Server(conn, serverTLS)
	}
	rd := bufio.NewReader(conn)
	if _, err := io.WriteString(conn, "220 "+testRelay+"\r\n"); err != nil {
		return err
	}
	respond := func(prefix, response string) error {
		line, err := rd.ReadString('\n')
		if err != nil {
			return err
		}
		if !strings.HasPrefix(line, prefix) {
			return fmt.Errorf("SMTP stage %q not received", prefix)
		}
		_, err = io.WriteString(conn, response)
		return err
	}
	if mode == "no-starttls" {
		if err := respond("EHLO ", "250 relay\r\n"); err != nil {
			return err
		}
		if line, err := rd.ReadString('\n'); line != "" || !errors.Is(err, io.EOF) {
			return errors.New("client leaked an SMTP command after refusing insecure relay")
		}
		return nil
	}
	if mode == "starttls" {
		if err := respond("EHLO ", "250-relay\r\n250 STARTTLS\r\n"); err != nil {
			return err
		}
		if err := respond("STARTTLS", "220 upgrade now\r\n"); err != nil {
			return err
		}
		conn = tls.Server(conn, serverTLS)
		rd = bufio.NewReader(conn)
	}
	for _, step := range [][2]string{
		{"EHLO ", "250-relay\r\n250 AUTH PLAIN\r\n"},
		{"AUTH PLAIN ", "235 authenticated\r\n"},
		{"MAIL FROM:<notify@example.test>", "250 ok\r\n"},
		{"RCPT TO:<test@example.test>", "250 ok\r\n"},
		{"DATA\r\n", "354 write it\r\n"},
	} {
		if err := respond(step[0], step[1]); err != nil {
			return err
		}
	}
	if line, err := rd.ReadString('\n'); err != nil || line != "Test body\r\n" {
		return errors.New("missing SMTP body after verified TLS")
	}
	return respond(".\r\n", "250 accepted\r\n")
}

func TestSMTPRelayValidationRejectsUntrustedResolution(t *testing.T) {
	for _, addr := range []string{"127.0.0.1", "169.254.169.254", "::ffff:169.254.169.254", "100.100.100.200", "168.63.129.16", "fd00:ec2::254"} {
		if allowedRelayAddress(netip.MustParseAddr(addr), true) {
			t.Errorf("explicit private relay could reach %s", addr)
		}
	}
	privateIP := netip.MustParseAddr("10.90.0.50")
	if allowedRelayAddress(privateIP, false) || !allowedRelayAddress(privateIP, true) {
		t.Fatal("private relay did not require explicit authorization")
	}
	tr := transport{
		resolve: func(context.Context, string) ([]netip.Addr, error) {
			return []netip.Addr{netip.MustParseAddr("8.8.4.4"), privateIP}, nil
		},
		dial: func(context.Context, string) (net.Conn, error) {
			t.Fatal("dialed a relay with an unsafe DNS result")
			return nil, nil
		},
	}
	if _, err := tr.connect(t.Context(), settings{Host: testRelay, Port: 587}); err == nil {
		t.Fatal("accepted a partially unsafe DNS result")
	}
}
