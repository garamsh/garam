package hostworkspace

import (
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
	"golang.org/x/sys/unix"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/internal/hostnet"
	"github.com/garamsh/garam/bot/internal/pcaddress"
)

// tellPC writes the PC's addresses as the holder of garam's Linux tells them, to hold for so much longer.
func tellPC(t *testing.T, file, networks string, left time.Duration) {
	t.Helper()
	var now unix.Timespec
	require.NoError(t, unix.ClockGettime(unix.CLOCK_BOOTTIME, &now))
	content := fmt.Sprintf(`{"until":%f,"networks":%s}`, (time.Duration(now.Nano()) + left).Seconds(), networks)
	require.NoError(t, os.WriteFile(file+".new", []byte(content), 0o600))
	require.NoError(t, os.Rename(file+".new", file))
}

// TestEgressProxy_ReachesNoAddressOfThePCAroundItsLinux holds that no rule lets a workspace in garam's Linux
// on a PC reach that PC, or anything while the PC's addresses are not told.
func TestEgressProxy_ReachesNoAddressOfThePCAroundItsLinux(t *testing.T) {
	const own, others = `["93.184.216.34/24"]`, `["93.184.216.35/24"]`
	login := newEgressRules(nil, false)
	login.login = []string{"site.test"}
	for name, rules := range map[string]egressRules{
		"the public network":   newEgressRules(nil, true),
		"a rule that names it": newEgressRules([]v1alpha1.EgressRule{{Prefix: netip.PrefixFrom(publicAddr, 32), Protocol: v1alpha1.ProtocolTCP}}, false),
		"an engine's login":    login,
		"the browser's list":   newBrowserRules([]string{"site.test"}),
	} {
		t.Run(name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "pc-addresses")
			t.Setenv(pcaddress.Variable, file)
			var far net.Conn
			e, err := startEgress(filepath.Join(gatewayDir(t), "s"), rules, slog.New(slog.DiscardHandler), hostnet.Net{
				LookupIP: func(context.Context, string) ([]netip.Addr, error) { return []netip.Addr{publicAddr}, nil },
				DialAddr: func(context.Context, netip.AddrPort) (net.Conn, error) {
					var near net.Conn
					near, far = net.Pipe()
					return near, nil
				},
			})
			require.NoError(t, err)
			t.Cleanup(e.close)
			refused := func(why string) {
				t.Helper()
				_, err := e.dial(t.Context(), "tcp", "site.test:443")
				require.ErrorIs(t, err, errRefused, why)
			}

			refused("nothing is told yet")
			tellPC(t, file, own, 20*time.Second)
			refused("it is the PC's own")
			tellPC(t, file, others, 20*time.Second)
			conn, err := e.dial(t.Context(), "tcp", "site.test:443")
			require.NoError(t, err)
			defer conn.Close()

			tellPC(t, file, others, -time.Second)
			refused("what was told holds no more")
			require.NoError(t, far.SetReadDeadline(time.Now().Add(1500*time.Millisecond)))
			_, err = far.Read(make([]byte, 1))
			require.ErrorIs(t, err, os.ErrDeadlineExceeded, "the open connection stays")

			tellPC(t, file, own, 20*time.Second)
			require.NoError(t, far.SetReadDeadline(time.Now().Add(10*time.Second)))
			_, err = far.Read(make([]byte, 1))
			assert.ErrorIs(t, err, io.EOF, "the address became the PC's")
		})
	}
}
