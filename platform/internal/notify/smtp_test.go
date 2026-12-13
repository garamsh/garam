package notify

import (
	"bufio"
	"encoding/base64"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeServer is an SMTP server that accepts one connection at a time
// and keeps what it was sent. It offers no STARTTLS, so it stands for a
// server the sender must not trust with a secret.
type fakeServer struct {
	addr string
	mu   sync.Mutex
	from string
	rcpt []string
	data string
	auth string
}

func serveSMTP(t *testing.T, offerAuth bool) *fakeServer {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = l.Close() })
	s := &fakeServer{addr: l.Addr().String()}
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go s.handle(c, offerAuth)
		}
	}()
	return s
}

func (s *fakeServer) handle(c net.Conn, offerAuth bool) {
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	r := bufio.NewReader(c)
	say := func(line string) { _, _ = c.Write([]byte(line + "\r\n")) }
	say("220 fake")
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimRight(line, "\r\n")
		switch {
		case strings.HasPrefix(line, "EHLO"):
			if offerAuth {
				say("250-fake\r\n250 AUTH PLAIN")
			} else {
				say("250 fake")
			}
		case strings.HasPrefix(line, "AUTH PLAIN "):
			raw, _ := base64.StdEncoding.DecodeString(strings.TrimPrefix(line, "AUTH PLAIN "))
			s.mu.Lock()
			s.auth = strings.ReplaceAll(string(raw), "\x00", "|")
			s.mu.Unlock()
			say("235 ok")
		case strings.HasPrefix(line, "MAIL FROM:"):
			s.mu.Lock()
			s.from = line
			s.mu.Unlock()
			say("250 ok")
		case strings.HasPrefix(line, "RCPT TO:"):
			s.mu.Lock()
			s.rcpt = append(s.rcpt, line)
			s.mu.Unlock()
			say("250 ok")
		case line == "DATA":
			say("354 go")
			var b strings.Builder
			for {
				l, err := r.ReadString('\n')
				if err != nil || l == ".\r\n" {
					break
				}
				b.WriteString(l)
			}
			s.mu.Lock()
			s.data = b.String()
			s.mu.Unlock()
			say("250 queued")
		case line == "QUIT":
			say("221 bye")
			return
		default:
			say("250 ok")
		}
	}
}

func TestSMTP_SendsOneMailAndAuthenticatesWithTheConfiguredCredentials(t *testing.T) {
	srv := serveSMTP(t, true)
	sender, err := NewSMTP(SMTPConfig{Addr: srv.addr, From: "garam@example.com", Username: "u", Password: "p", TLS: NoTLS})
	require.NoError(t, err)

	require.NoError(t, sender.Send(t.Context(), Mail{To: "ada@example.com", Subject: "Hej – 안녕", Body: "A bot wrote to you.\nOpen garam."}))

	srv.mu.Lock()
	defer srv.mu.Unlock()
	assert.Equal(t, "|u|p", srv.auth)
	assert.Contains(t, srv.from, "<garam@example.com>")
	assert.Equal(t, []string{"RCPT TO:<ada@example.com>"}, srv.rcpt)
	assert.Contains(t, srv.data, "To: ada@example.com\r\n")
	assert.Contains(t, srv.data, "Content-Type: text/plain; charset=utf-8")
	assert.Contains(t, srv.data, "Subject: =?utf-8?q?")
	assert.Contains(t, srv.data, "A bot wrote to you.")
}

func TestSMTP_RefusesWhatItCouldNotSendSafely(t *testing.T) {
	srv := serveSMTP(t, false)

	required, err := NewSMTP(SMTPConfig{Addr: srv.addr, From: "garam@example.com", TLS: StartTLS})
	require.NoError(t, err)
	err = required.Send(t.Context(), Mail{To: "ada@example.com", Subject: "x", Body: "y"})
	require.Error(t, err, "a server that does not offer STARTTLS is not sent to")
	srv.mu.Lock()
	assert.Empty(t, srv.data)
	srv.mu.Unlock()

	plain, err := NewSMTP(SMTPConfig{Addr: srv.addr, From: "garam@example.com", TLS: NoTLS})
	require.NoError(t, err)
	for name, m := range map[string]Mail{
		"a subject that breaks the header":   {To: "ada@example.com", Subject: "x\r\nBcc: v@example.com", Body: "y"},
		"a recipient that breaks the header": {To: "ada@example.com\r\nBcc: v@example.com", Subject: "x", Body: "y"},
		"a recipient with a display name":    {To: "Ada <ada@example.com>", Subject: "x", Body: "y"},
	} {
		t.Run(name, func(t *testing.T) {
			assert.Error(t, plain.Send(t.Context(), m))
		})
	}
	srv.mu.Lock()
	assert.Empty(t, srv.data, "nothing reached the server")
	srv.mu.Unlock()
}

func TestSMTP_ChecksItsConfiguration(t *testing.T) {
	for name, cfg := range map[string]SMTPConfig{
		"no port":                   {Addr: "mail.example.com", From: "a@example.com"},
		"no sender":                 {Addr: "mail.example.com:587"},
		"a sender with a name":      {Addr: "mail.example.com:587", From: "Garam <a@example.com>"},
		"a username with no secret": {Addr: "mail.example.com:587", From: "a@example.com", Username: "u"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := NewSMTP(cfg)
			assert.Error(t, err)
		})
	}
	_, err := ParseTLSMode("ssl")
	assert.Error(t, err)
	mode, err := ParseTLSMode("")
	require.NoError(t, err)
	assert.Equal(t, StartTLS, mode)

	_, err = NewSMTP(SMTPConfig{Addr: "mail.example.com:25", From: "a@example.com", Username: "u", Password: "p", TLS: NoTLS})
	assert.Error(t, err, "credentials do not cross an unencrypted connection off the loopback")
	_, err = NewSMTP(SMTPConfig{Addr: "127.0.0.1:25", From: "a@example.com", Username: "u", Password: "p", TLS: NoTLS})
	assert.NoError(t, err, "a relay on the same host is the case none is for")
}
