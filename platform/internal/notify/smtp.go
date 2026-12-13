// Package notify mails a member what notifies them, when they asked
// for it (ADR-0286): the sender over a configured SMTP server, and the
// service that holds, batches and bounds what is sent.
package notify

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"strings"
	"time"

	"github.com/garamsh/garam/lib/errorx"
)

// TLSMode says how the connection to the SMTP server is secured.
type TLSMode string

const (
	// StartTLS connects in the clear and upgrades before anything
	// secret is sent; a server that does not offer it is refused.
	StartTLS TLSMode = "starttls"
	// ImplicitTLS connects over TLS from the first byte.
	ImplicitTLS TLSMode = "tls"
	// NoTLS never encrypts. It is for a relay on the same host or a
	// closed network, and it sends no credentials to a server that is
	// not on the loopback.
	NoTLS TLSMode = "none"
)

// ParseTLSMode reads a configured mode; empty is StartTLS.
func ParseTLSMode(s string) (TLSMode, error) {
	switch TLSMode(s) {
	case "", StartTLS:
		return StartTLS, nil
	case ImplicitTLS:
		return ImplicitTLS, nil
	case NoTLS:
		return NoTLS, nil
	}
	return "", errorx.New(errorx.KindInvalidArgument, "the SMTP security is starttls, tls or none")
}

// SMTPConfig is everything the sender needs, all of it configuration:
// the server, the address mail is sent from and the credentials.
type SMTPConfig struct {
	// Addr is host:port of the SMTP server.
	Addr string
	// From is the address mail is sent from.
	From string
	// Username and Password authenticate to the server; both empty
	// sends without authenticating.
	Username string
	Password string
	TLS      TLSMode
	// RootCAs verifies the server's certificate; nil uses the
	// system's.
	RootCAs *x509.CertPool
	// Timeout bounds one send, connection included.
	Timeout time.Duration
}

// Mail is one message to one address.
type Mail struct {
	To      string
	Subject string
	Body    string
}

// Sender sends a mail.
type Sender interface {
	Send(ctx context.Context, m Mail) error
}

// SMTP sends over a configured SMTP server with the standard library
// and no provider's client.
type SMTP struct{ cfg SMTPConfig }

// NewSMTP checks the configuration and returns the sender it describes.
func NewSMTP(cfg SMTPConfig) (*SMTP, error) {
	host, _, err := net.SplitHostPort(cfg.Addr)
	if err != nil || host == "" {
		return nil, errorx.New(errorx.KindInvalidArgument, "the SMTP address is host:port")
	}
	from, err := mail.ParseAddress(cfg.From)
	if err != nil || from.Address != cfg.From {
		return nil, errorx.New(errorx.KindInvalidArgument, "the SMTP from address is one bare address")
	}
	if (cfg.Username == "") != (cfg.Password == "") {
		return nil, errorx.New(errorx.KindInvalidArgument, "the SMTP username and password are given together")
	}
	if cfg.TLS == "" {
		cfg.TLS = StartTLS
	}
	if cfg.Username != "" && cfg.TLS == NoTLS && !isLoopback(host) {
		return nil, errorx.New(errorx.KindInvalidArgument, "credentials are not sent to an SMTP server over a connection that is not encrypted")
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 30 * time.Second
	}
	return &SMTP{cfg: cfg}, nil
}

// Send delivers m to the server, which is answerable for the rest.
func (s *SMTP) Send(ctx context.Context, m Mail) error {
	if err := checkHeader(m.To); err != nil {
		return err
	}
	if err := checkHeader(m.Subject); err != nil {
		return err
	}
	to, err := mail.ParseAddress(m.To)
	if err != nil || to.Address != m.To {
		return errorx.New(errorx.KindInvalidArgument, "the recipient is one bare address")
	}
	ctx, cancel := context.WithTimeout(ctx, s.cfg.Timeout)
	defer cancel()

	host, _, _ := net.SplitHostPort(s.cfg.Addr)
	tlsConfig := &tls.Config{ServerName: host, RootCAs: s.cfg.RootCAs, MinVersion: tls.VersionTLS12}
	dialer := &net.Dialer{}
	conn, err := dialer.DialContext(ctx, "tcp", s.cfg.Addr)
	if err != nil {
		return errorx.Wrap(err, "smtp connect", errorx.KindUnavailable)
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	if s.cfg.TLS == ImplicitTLS {
		conn = tls.Client(conn, tlsConfig)
	}
	client, err := smtp.NewClient(conn, host)
	if err != nil {
		_ = conn.Close()
		return errorx.Wrap(err, "smtp greeting", errorx.KindUnavailable)
	}
	defer client.Close()

	if s.cfg.TLS == StartTLS {
		if ok, _ := client.Extension("STARTTLS"); !ok {
			return errorx.New(errorx.KindUnavailable, "the SMTP server does not offer STARTTLS")
		}
		if err := client.StartTLS(tlsConfig); err != nil {
			return errorx.Wrap(err, "smtp starttls", errorx.KindUnavailable)
		}
	}
	if s.cfg.Username != "" {
		auth := smtp.PlainAuth("", s.cfg.Username, s.cfg.Password, host)
		if err := client.Auth(auth); err != nil {
			return errorx.Wrap(err, "smtp auth", errorx.KindUnavailable)
		}
	}
	if err := client.Mail(s.cfg.From); err != nil {
		return errorx.Wrap(err, "smtp sender", errorx.KindUnavailable)
	}
	if err := client.Rcpt(m.To); err != nil {
		return errorx.Wrap(err, "smtp recipient", errorx.KindUnavailable)
	}
	w, err := client.Data()
	if err != nil {
		return errorx.Wrap(err, "smtp data", errorx.KindUnavailable)
	}
	if _, err := w.Write(render(s.cfg.From, m)); err != nil {
		return errorx.Wrap(err, "smtp write", errorx.KindUnavailable)
	}
	if err := w.Close(); err != nil {
		return errorx.Wrap(err, "smtp send", errorx.KindUnavailable)
	}
	return client.Quit()
}

func checkHeader(s string) error {
	if strings.ContainsAny(s, "\r\n") {
		return errorx.New(errorx.KindInvalidArgument, "a mail header is one line")
	}
	return nil
}

func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// render is the message as the server takes it: headers, then the body
// quoted-printable so any text crosses unchanged.
func render(from string, m Mail) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "From: %s\r\n", from)
	fmt.Fprintf(&b, "To: %s\r\n", m.To)
	fmt.Fprintf(&b, "Subject: %s\r\n", mime.QEncoding.Encode("utf-8", m.Subject))
	b.WriteString("MIME-Version: 1.0\r\n")
	b.WriteString("Content-Type: text/plain; charset=utf-8\r\n")
	b.WriteString("Content-Transfer-Encoding: quoted-printable\r\n\r\n")
	w := quotedprintable.NewWriter(&b)
	_, _ = w.Write([]byte(strings.ReplaceAll(m.Body, "\r\n", "\n")))
	_ = w.Close()
	return []byte(b.String())
}
