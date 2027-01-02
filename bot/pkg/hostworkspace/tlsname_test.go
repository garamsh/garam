package hostworkspace

import (
	"bytes"
	"context"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"testing"
	"testing/iotest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// asked is the TLS greeting a client sends that asks for the server name, or for none where name is empty.
func asked(t *testing.T, name string) []byte {
	t.Helper()
	near, far := net.Pipe()
	defer func() { _ = far.Close() }()
	go func() {
		client := tls.Client(near, &tls.Config{ServerName: name, InsecureSkipVerify: true, MinVersion: tls.VersionTLS12})
		_ = client.HandshakeContext(context.Background())
		_ = near.Close()
	}()
	head := make([]byte, 5)
	_, err := io.ReadFull(far, head)
	require.NoError(t, err)
	record := make([]byte, int(head[3])<<8|int(head[4]))
	_, err = io.ReadFull(far, record)
	require.NoError(t, err)

	return append(head, record...)
}

// over opens a tunnel to address, sends first over it and answers what the server at the far end is then sent,
// of the length of first, and the connection.
func (g *gated) over(t *testing.T, address string, first []byte) ([]byte, net.Conn) {
	t.Helper()
	conn, _, status := g.connect(t, address)
	require.Equal(t, http.StatusOK, status)
	<-g.reached
	far := <-g.servers
	t.Cleanup(func() { _ = far.Close() })
	require.NoError(t, far.SetDeadline(time.Now().Add(10*time.Second)))
	_, err := conn.Write(first)
	require.NoError(t, err)
	got := make([]byte, len(first))
	n, _ := io.ReadFull(far, got)

	return got[:n], conn
}

func TestTunnel_GoesOnlyWhereItsTLSAsksFor(t *testing.T) {
	g := newGated(t)
	g.begin(t, "one", false)

	for address, name := range map[string]string{"example.com:443": "example.com", "Example.COM.:443": "example.com"} {
		hello := asked(t, name)
		got, _ := g.over(t, address, hello)
		assert.Equal(t, hello, got, address)
	}
	got, conn := g.over(t, "example.com:443", asked(t, "someone.github.io"))
	assert.Empty(t, got, "a greeting for another name passed")
	_, err := conn.Read(make([]byte, 1))
	assert.ErrorIs(t, err, io.EOF)
	assert.False(t, g.has(t, "one"))
}

func TestTunnel_TakesWhatIsNoTLSOrAsksAnAddressAsItIs(t *testing.T) {
	g := newGated(t)
	g.begin(t, "one", false)

	got, _ := g.over(t, "example.com:22", []byte("SSH-2.0-client\r\n"))
	assert.Equal(t, "SSH-2.0-client\r\n", string(got))
	assert.False(t, g.has(t, "one"))
	// An address is judged by itself: no greeting can ask for it.
	hello := asked(t, "example.com")
	got, _ = g.over(t, publicAddr.String()+":443", hello)
	assert.Equal(t, hello, got)
}

func TestTunnel_HoldsATLSGreetingThatAsksForNoNameAsOneToGitHub(t *testing.T) {
	g := newGated(t)
	g.begin(t, "one", false)
	hello := asked(t, "")

	got, conn := g.over(t, "example.com:443", hello)

	assert.Equal(t, hello, got)
	assert.True(t, g.has(t, "one"), "recorded before the greeting passed")
	// It carries nothing in a later task.
	g.begin(t, "two", false)
	_, _ = conn.Write([]byte("more"))
	_, err := conn.Read(make([]byte, 1))
	assert.ErrorIs(t, err, io.EOF)

	g.begin(t, "three", true)
	got, _ = g.over(t, "example.com:443", hello)
	assert.Empty(t, got, "a task kept from GitHub sent it")
}

// Between tasks a browser's greeting with no name passes as its connections to GitHub do.
func TestTunnel_ABrowsersGreetingWithNoNamePassesBetweenTasks(t *testing.T) {
	g := newGated(t, ofABrowser)
	hello := asked(t, "")

	got, _ := g.over(t, "example.com:443", hello)

	assert.Equal(t, hello, got)
}

// Another name that is not GitHub's is taken as no name is, and a dot at a name's end is none of it.
func TestTunnel_TakesAnotherNameThatIsNotGitHubsAsNone(t *testing.T) {
	g := newGated(t)
	g.begin(t, "one", false)
	hello := asked(t, "elsewhere.test")

	got, _ := g.over(t, "example.com:443", hello)

	assert.Equal(t, hello, got)
	assert.True(t, g.has(t, "one"), "it may go to GitHub")
	g.begin(t, "two", true)
	got, _ = g.over(t, "example.com:443", hello)
	assert.Empty(t, got, "a task kept from GitHub sent it")
}

func TestTunnel_ADotAtTheEndOfTheAskedNameIsNoOtherName(t *testing.T) {
	g := newGated(t)
	g.begin(t, "one", false)
	hello := bytes.Replace(asked(t, "example.com0"), []byte("example.com0"), []byte("example.com."), 1)

	got, _ := g.over(t, "example.com:443", hello)

	assert.Equal(t, hello, got)
	assert.False(t, g.has(t, "one"))
	// A name of GitHub's with a dot is that name.
	other := bytes.Replace(asked(t, "github.com0"), []byte("github.com0"), []byte("github.com."), 1)
	got, _ = g.over(t, "example.com:443", other)
	assert.Empty(t, got, "a greeting for GitHub passed over a connection elsewhere")
}

func TestGreet_ReadsAGreetingInPieces(t *testing.T) {
	hello := asked(t, "example.com")
	body := hello[5:]
	split := []byte{}
	for len(body) > 0 {
		n := min(40, len(body))
		split = append(append(split, hello[0], hello[1], hello[2], 0, byte(n)), body[:n]...)
		body = body[n:]
	}
	for name, sent := range map[string][]byte{"one record": hello, "many records": split} {
		g := greet(iotest.OneByteReader(bytes.NewReader(append(bytes.Clone(sent), "after"...))))
		assert.Equal(t, "example.com", g.name, name)
		all, err := io.ReadAll(g.all)
		require.NoError(t, err)
		assert.Equal(t, append(bytes.Clone(sent), "after"...), all, name)
	}
}
