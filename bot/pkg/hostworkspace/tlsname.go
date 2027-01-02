package hostworkspace

import (
	"bytes"
	"context"
	"crypto/tls"
	"io"
	"net"
	"strings"
	"sync/atomic"

	"golang.org/x/crypto/cryptobyte"
)

// A connection goes only to the place it named. Where a CONNECT names a host and TLS is then begun over it,
// the name TLS asks for is to be that one.

// helloLimit is the most bytes of a tunnel read for TLS's first greeting.
const helloLimit = 128 << 10

// handshakeRecord is the first byte of a connection that begins TLS.
const handshakeRecord = 0x16

// The handshake message that greets, and its extension that names the server.
const (
	clientHello         = 1
	serverNameExtension = 0
)

// greeting is what a tunnel's client says first.
type greeting struct {
	// tls says that the client began TLS, and name the server it asked for there, empty where it asked for none
	// or the greeting cannot be read.
	tls  bool
	name string
	// all is everything the client says, the bytes read for the above first.
	all io.Reader
}

// greet reads from client as far as TLS's greeting goes, where it begins one.
func greet(client io.Reader) greeting {
	var read bytes.Buffer
	source := io.TeeReader(io.LimitReader(client, helloLimit), &read)
	g := greeting{all: io.MultiReader(&read, client)}
	first := make([]byte, 1)
	if _, err := io.ReadFull(source, first); err != nil || first[0] != handshakeRecord {
		return g
	}
	g.tls = true
	// The handshake is ended at the greeting, by the error its reading answers.
	server := tls.Server(readOnly{from: io.MultiReader(bytes.NewReader(first), source)}, &tls.Config{
		MinVersion: tls.VersionTLS12,
		GetConfigForClient: func(hello *tls.ClientHelloInfo) (*tls.Config, error) {
			g.name = hello.ServerName
			return nil, io.EOF
		},
	})
	_ = server.HandshakeContext(context.Background())
	if g.name == "" {
		g.name = dottedName(read.Bytes())
	}

	return g
}

// dottedName is the server name that the TLS records ask for where it ends with a dot, which crypto/tls reads as
// no greeting at all. It is empty for any other greeting, and for one that names a server more than once.
func dottedName(records []byte) string {
	var message []byte
	for rest := cryptobyte.String(records); ; {
		var kind uint8
		var body cryptobyte.String
		if !rest.ReadUint8(&kind) || kind != handshakeRecord || !rest.Skip(2) || !rest.ReadUint16LengthPrefixed(&body) {
			break
		}
		message = append(message, body...)
	}
	var kind uint8
	var hello, skipped, extensions cryptobyte.String
	if all := cryptobyte.String(message); !all.ReadUint8(&kind) || kind != clientHello || !all.ReadUint24LengthPrefixed(&hello) {
		return ""
	}
	// The version and the random, the session, the cipher suites and the compressions come before them.
	if !hello.Skip(2+32) || !hello.ReadUint8LengthPrefixed(&skipped) || !hello.ReadUint16LengthPrefixed(&skipped) ||
		!hello.ReadUint8LengthPrefixed(&skipped) || !hello.ReadUint16LengthPrefixed(&extensions) {
		return ""
	}
	found := ""
	for !extensions.Empty() {
		var id uint16
		var data, names, name cryptobyte.String
		if !extensions.ReadUint16(&id) || !extensions.ReadUint16LengthPrefixed(&data) {
			return ""
		}
		if id != serverNameExtension {
			continue
		}
		var form uint8
		if found != "" || !data.ReadUint16LengthPrefixed(&names) || !names.ReadUint8(&form) || form != 0 ||
			!names.ReadUint16LengthPrefixed(&name) || !names.Empty() || !strings.HasSuffix(string(name), ".") {
			return ""
		}
		found = string(name)
	}

	return found
}

// readOnly is a connection a handshake reads from and can say nothing over.
type readOnly struct {
	net.Conn
	from io.Reader
}

func (c readOnly) Read(b []byte) (int, error) { return c.from.Read(b) }

func (readOnly) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

// tunnelHold holds both directions of one connection to the passage it came to have, which for one that names no
// server is known only once its client has spoken.
type tunnelHold struct {
	passage atomic.Pointer[passage]
}

// writer passes to w what is written while the tunnel's passage goes on, and calls end at the first byte after.
func (t *tunnelHold) writer(w io.Writer, end func()) io.Writer {
	return writerFunc(func(b []byte) (int, error) { return t.passage.Load().writer(w, end).Write(b) })
}

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(b []byte) (int, error) { return f(b) }
