package hostworkspace

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/internal/hostnet"
)

// TestRenewals_KeepsNothingOfAConnectionThatEnded opens tunnels to where an engine renews its login, one of
// them to a host that is not there, and holds that one counts until the login file was written, and that
// each is forgotten once it ended.
func TestRenewals_KeepsNothingOfAConnectionThatEnded(t *testing.T) {
	t.Parallel()
	const host = "renews.example.com"
	upstream, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = upstream.Close() })
	go func() {
		for {
			conn, err := upstream.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				_, _ = io.Copy(io.Discard, conn)
			}()
		}
	}()
	reached := true
	network := hostnet.Net{
		LookupIP: func(context.Context, string) ([]netip.Addr, error) {
			return []netip.Addr{netip.MustParseAddr("1.1.1.1")}, nil
		},
		DialAddr: func(ctx context.Context, _ netip.AddrPort) (net.Conn, error) {
			if !reached {
				return nil, os.ErrDeadlineExceeded
			}
			var d net.Dialer
			return d.DialContext(ctx, "tcp", upstream.Addr().String())
		},
	}
	dir := gatewayDir(t)
	file := filepath.Join(dir, "login")
	require.NoError(t, os.WriteFile(file, []byte("before"), 0o600))
	var all renewals
	rules := newEgressRules(nil, false)
	rules.login = []string{host, "model.example.com"}
	rules.renewing = renewing{in: &all, host: host, workspace: "one", file: file}
	sock := filepath.Join(dir, "e.sock")
	proxy, err := startEgress(sock, rules, slog.New(slog.DiscardHandler), network)
	require.NoError(t, err)
	t.Cleanup(proxy.close)
	connect := func(host string) net.Conn {
		conn, err := net.Dial("unix", sock)
		require.NoError(t, err)
		_, err = fmt.Fprintf(conn, "CONNECT %s:443 HTTP/1.1\r\nHost: %s:443\r\n\r\n", host, host)
		require.NoError(t, err)
		_, err = bufio.NewReader(conn).ReadString('\n')
		require.NoError(t, err)
		return conn
	}
	kept := func() int {
		all.mu.Lock()
		defer all.mu.Unlock()
		return len(all.until)
	}
	under := func() bool { return all.under(func(r *renewal) bool { return r.workspace == "one" }) }

	model := connect("model.example.com")
	defer model.Close()
	assert.Zero(t, kept(), "no login is renewed there")
	conn := connect(host)
	_, err = conn.Write([]byte("renew"))
	require.NoError(t, err)
	assert.True(t, under())
	time.Sleep(50 * time.Millisecond) // a file's times are kept to some milliseconds
	require.NoError(t, os.WriteFile(file, []byte("after"), 0o600))
	assert.True(t, under(), "it may not be written whole yet")
	require.Eventually(t, func() bool { return !under() }, 2*time.Second, 10*time.Millisecond, "the engine wrote what it was answered")
	assert.Equal(t, 1, kept(), "the tunnel is still open")
	require.NoError(t, conn.Close())
	require.Eventually(t, func() bool { return kept() == 0 }, 5*time.Second, 10*time.Millisecond)

	reached = false
	refused := connect(host)
	defer refused.Close()
	require.Eventually(t, func() bool { return kept() == 0 }, time.Second, 10*time.Millisecond, "nothing was sent there")
}
