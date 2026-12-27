package egress_test

import (
	"bufio"
	"context"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/egresssocket"
	"github.com/garamsh/garam/garam-desktop/internal/egress"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

// envNetwork has the test's own program go on in a network that it
// alone sees, and names the gateway's program there.
const envNetwork = "GARAM_TEST_OWN_NETWORK"

// ownNetwork is a network where 10.9.0.0/24 and 198.18.0.0/24 answer and
// are none of the host's own addresses, and names is its hosts file.
const ownNetwork = `ip link set lo up && ip route add local 10.9.0.0/24 dev lo && ip route add local 198.18.0.0/24 dev lo && mount --bind "$1" /etc/hosts &&
	exec "$2" -test.run='^TestSluice_ReachesTheOwnersNetworkOnlyWhereTheOwnerNamedIt$' -test.v`

const names = `10.9.0.5 written.example standard.example under.wild.example service.example connection.example other.example moved.example moved.service.example
127.0.0.1 loop.example
198.18.0.5 vpn.wild.example vpn.connection.example vpn.unnamed.example
`

// The gateway reaches a private address for a site the owner named
// exactly and confirmed the address of, and for nothing else that
// resolves to one. An address a VPN
// answers instead of a public one is reached for any name the bot has.
func TestSluice_ReachesTheOwnersNetworkOnlyWhereTheOwnerNamedIt(t *testing.T) {
	program := os.Getenv(envNetwork)
	if program == "" {
		hosts := filepath.Join(t.TempDir(), "hosts")
		require.NoError(t, os.WriteFile(hosts, []byte(names), 0o600))
		out, err := exec.Command("go", "tool", "-n", "sluice").Output()
		require.NoError(t, err)
		//nolint:gosec // the test's own program
		cmd := exec.Command("unshare", "-Urnm", "sh", "-c", ownNetwork, "sh", hosts, os.Args[0])
		cmd.Env = append(os.Environ(), envNetwork+"="+strings.TrimSpace(string(out)), "GODEBUG=netdns=go")
		said, err := cmd.CombinedOutput()
		if err != nil && !strings.Contains(string(said), "=== RUN") {
			t.Skipf("no network of its own here: %s", said)
		}
		assert.NoError(t, err, "%s", said)
		return
	}
	var reached atomic.Int32
	for _, at := range []string{"10.9.0.5:443", "10.9.0.5:8443", "127.0.0.1:8443", "198.18.0.5:8443"} {
		l, err := net.Listen("tcp", at)
		require.NoError(t, err)
		t.Cleanup(func() { _ = l.Close() })
		go func() {
			for {
				conn, err := l.Accept()
				if err != nil {
					return
				}
				reached.Add(1)
				_ = conn.Close()
			}
		}()
	}
	dir := gatewayDir(t)
	runIn(t, program, dir)
	var mu sync.Mutex
	waiting := map[string]bool{"moved.example": true, "moved.service.example": true}
	g := egress.New(dir, func(_ context.Context, host string) (bool, error) {
		mu.Lock()
		defer mu.Unlock()
		return !waiting[host], nil
	})
	require.NoError(t, g.SetApps(t.Context(), []egress.App{
		{Bot: "ann", Registration: "R", Organization: "acme", Connection: "codehub", Hosts: []string{"service.example:8443", "moved.service.example:8443"}, OwnersHosts: true},
		{Bot: "ann", Registration: "R", Organization: "acme", Connection: "mail", Hosts: []string{"connection.example:8443", "vpn.connection.example:8443"}},
	}))
	setAll(t, g, []secret.Copy{
		httpSecret("written", "ann", "written.example:8443", "standard.example", "moved.example:8443"),
		httpSecret("wild", "ann", "*.wild.example:8443"),
		httpSecret("loop", "ann", "loop.example:8443"),
		httpSecret("other", "bob", "other.example:8443"),
	})

	// A site the gateway may not go to is refused, and is not reached.
	goes := func(bot, site string) bool {
		before := reached.Load()
		if connect(t, dir, bot, site) == http.StatusForbidden {
			assert.Equal(t, before, reached.Load(), "%s of %s", site, bot)
			return false
		}
		return assert.Eventually(t, func() bool { return reached.Load() > before }, 5*time.Second, time.Millisecond, "%s of %s", site, bot)
	}
	for site, want := range map[string]bool{
		"written.example:8443":    true,
		"standard.example:443":    true,
		"service.example:8443":    true,
		"written.example:443":     false,
		"other.example:8443":      false,
		"under.wild.example:8443": false,
		"connection.example:8443": false,
		"loop.example:8443":       false,

		"moved.example:8443":         false,
		"moved.service.example:8443": false,

		"vpn.wild.example:8443":       true,
		"vpn.connection.example:8443": true,
		"vpn.unnamed.example:8443":    false,
	} {
		assert.Equal(t, want, goes("ann", site), site)
	}
	assert.True(t, goes("bob", "other.example:8443"))
	assert.False(t, goes("bob", "written.example:8443"), "another bot's")

	mu.Lock()
	waiting = map[string]bool{"written.example": true, "service.example": true}
	mu.Unlock()
	require.NoError(t, g.Again(t.Context()))
	for site, want := range map[string]bool{
		"moved.example:8443":         true,
		"moved.service.example:8443": true,
		"written.example:8443":       false,
		"service.example:8443":       false,
	} {
		assert.Equal(t, want, goes("ann", site), "%s, once the owner answered", site)
	}
}

// connect asks bot's proxy socket for a way to site, and answers the
// status it is given.
func connect(t *testing.T, dir, bot, site string) int {
	t.Helper()
	conn, err := net.Dial("unix", egresssocket.Proxy(dir, bot))
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()
	_, err = io.WriteString(conn, "CONNECT "+site+" HTTP/1.1\r\nHost: "+site+"\r\n\r\n")
	require.NoError(t, err)
	answer, err := http.ReadResponse(bufio.NewReader(conn), nil)
	require.NoError(t, err)
	return answer.StatusCode
}
