package guest

import (
	"bufio"
	"encoding/base64"
	"errors"
	"io"
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testWord = "Basic d29yZA=="

// deadlined keeps the read deadline a connection was given.
type deadlined struct {
	net.Conn
	set []time.Time
}

func (d *deadlined) SetReadDeadline(at time.Time) error {
	d.set = append(d.set, at)
	return d.Conn.SetReadDeadline(at)
}

// sends has authorized read what a client writes to it.
func sends(t *testing.T, head string) (*deadlined, error) {
	t.Helper()
	client, server := net.Pipe()
	t.Cleanup(func() { _ = client.Close(); _ = server.Close() })
	go func() {
		_, _ = io.WriteString(client, head)
	}()
	go func() { _, _ = io.Copy(io.Discard, client) }()
	conn := &deadlined{Conn: server}
	_, err := authorized(conn, testWord)

	return conn, err
}

func TestAskingProxy_ListensOnLoopbackAlone(t *testing.T) {
	for _, name := range append(proxyVariables, proxyAsksVariable) {
		t.Setenv(name, "")
	}

	listener, want, err := askingProxy()
	require.NoError(t, err)
	defer listener.Close()

	addr, ok := listener.Addr().(*net.TCPAddr)
	require.True(t, ok)
	assert.True(t, addr.IP.IsLoopback(), addr.String())
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(want, "Basic "))
	require.NoError(t, err)
	assert.GreaterOrEqual(t, len(decoded), len(proxyUser)+1+26)
}

func TestAuthorized_GivesAConnectionThirtySecondsToShowTheWord(t *testing.T) {
	before := time.Now()

	conn, err := sends(t, "GET http://h/ HTTP/1.1\r\nHost: h\r\nProxy-Authorization: "+testWord+"\r\n\r\n")

	require.NoError(t, err)
	require.Len(t, conn.set, 2)
	assert.WithinDuration(t, before.Add(30*time.Second), conn.set[0], time.Second)
	assert.Zero(t, conn.set[1], "a connection that showed it has no deadline")
}

func TestAuthorized_ReadsNoHeadLongerThan64KiB(t *testing.T) {
	word := "Proxy-Authorization: " + testWord + "\r\n\r\n"
	long := func(n int) string {
		return "GET http://h/ HTTP/1.1\r\nHost: h\r\nX: " + strings.Repeat("x", n) + "\r\n" + word
	}

	_, within := sends(t, long(60<<10))
	_, beyond := sends(t, long(64<<10))

	require.NoError(t, within)
	require.ErrorContains(t, beyond, "too long")
}

// failsOnce is a listener whose first Accept fails, as one with no descriptor left does.
type failsOnce struct {
	net.Listener
	failed bool
}

func (f *failsOnce) Accept() (net.Conn, error) {
	if !f.failed {
		f.failed = true
		return nil, errors.New("too many open files")
	}

	return f.Listener.Accept()
}

// forwarding serves a proxy port in front of an egress socket that answers "ok" to what reaches it, and
// answers the port's address.
func forwarding(t *testing.T) string {
	t.Helper()
	socket := filepath.Join(t.TempDir(), "e")
	egress, err := net.Listen("unix", socket)
	require.NoError(t, err)
	t.Cleanup(func() { _ = egress.Close() })
	go func() {
		for {
			conn, err := egress.Accept()
			if err != nil {
				return
			}
			_, _ = io.WriteString(conn, "ok\n")
			_ = conn.Close()
		}
	}()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	go (&helper{cfg: serveConfig{egress: socket}}).forward(&failsOnce{Listener: listener}, testWord)

	return listener.Addr().String()
}

func shows(t *testing.T, addr string) string {
	t.Helper()
	conn, err := net.Dial("tcp", addr)
	require.NoError(t, err)
	defer conn.Close()
	require.NoError(t, conn.SetDeadline(time.Now().Add(5*time.Second)))
	_, err = io.WriteString(conn, "CONNECT h:443 HTTP/1.1\r\nHost: h:443\r\nProxy-Authorization: "+testWord+"\r\n\r\n")
	require.NoError(t, err)
	line, err := bufio.NewReader(conn).ReadString('\n')
	require.NoError(t, err)

	return line
}

func TestForward_GoesOnAfterAnAcceptThatFailed(t *testing.T) {
	assert.Equal(t, "ok\n", shows(t, forwarding(t)))
}

func TestForward_EndsTheOldestConnectionThatHasShownNothingForANewerOne(t *testing.T) {
	addr := forwarding(t)
	var idle []net.Conn
	for range unshownLimit + 1 {
		conn, err := net.Dial("tcp", addr)
		require.NoError(t, err)
		t.Cleanup(func() { _ = conn.Close() })
		idle = append(idle, conn)
	}
	ended := func(conn net.Conn, within time.Duration) bool {
		require.NoError(t, conn.SetReadDeadline(time.Now().Add(within)))
		_, err := conn.Read(make([]byte, 1))
		var timeout net.Error

		return !errors.As(err, &timeout) || !timeout.Timeout()
	}

	assert.True(t, ended(idle[0], 5*time.Second), "the oldest")
	assert.False(t, ended(idle[1], 200*time.Millisecond), "the next one stays")
	assert.Equal(t, "ok\n", shows(t, addr), "one that shows the word is carried")
}
