package hostworkspace

import (
	"bytes"
	"context"
	"crypto/tls"
	"io"
	"net"
	"sync/atomic"
)

// A connection goes only to the place it named. Where a CONNECT names a host and TLS is then begun over it,
// the name TLS asks for is to be that one.

// helloLimit is the most bytes of a tunnel read for TLS's first greeting.
const helloLimit = 128 << 10

// handshakeRecord is the first byte of a connection that begins TLS.
const handshakeRecord = 0x16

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

	return g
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
