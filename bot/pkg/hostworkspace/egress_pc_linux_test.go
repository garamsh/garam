package hostworkspace

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/internal/hostnet"
	"github.com/garamsh/garam/bot/internal/pcaddress"
	"github.com/garamsh/garam/bot/internal/pctold/pctoldtest"
)

// TestEgressProxy_ReachesNoAddressOfThePCAroundItsLinux holds that no rule lets a workspace in garam's Linux
// on a PC reach that PC or its networks, or anything while the PC's addresses are not told.
func TestEgressProxy_ReachesNoAddressOfThePCAroundItsLinux(t *testing.T) {
	const own, neighbours, others = `["93.184.216.34/24"]`, `["93.184.216.35/24"]`, `["93.184.217.34/24"]`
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
			pctoldtest.Tell(t, file, `"networks":`+own, 20*time.Second)
			refused("it is the PC's own")
			pctoldtest.Tell(t, file, `"networks":`+neighbours, 20*time.Second)
			refused("it is in the PC's network")
			pctoldtest.Tell(t, file, `"networks":`+others, 20*time.Second)
			conn, err := e.dial(t.Context(), "tcp", "site.test:443")
			require.NoError(t, err)
			defer conn.Close()

			pctoldtest.Tell(t, file, `"networks":`+others, -time.Second)
			refused("what was told holds no more")
			require.NoError(t, far.SetReadDeadline(time.Now().Add(1500*time.Millisecond)))
			_, err = far.Read(make([]byte, 1))
			require.ErrorIs(t, err, os.ErrDeadlineExceeded, "the open connection stays")

			pctoldtest.Tell(t, file, `"networks":`+neighbours, 20*time.Second)
			require.NoError(t, far.SetReadDeadline(time.Now().Add(10*time.Second)))
			_, err = far.Read(make([]byte, 1))
			assert.ErrorIs(t, err, io.EOF, "the address became one of the PC's network")
		})
	}
}

// What the PC tells may change while a destination is slow to answer.
func TestEgressProxy_KeepsNoConnectionWhoseAddressBecameThePCsWhileItWasDialled(t *testing.T) {
	const own, others = `"networks":["93.184.216.34/24"]`, `"networks":["93.184.217.34/24"]`
	for name, c := range map[string]struct {
		meanwhile string
		left      time.Duration
		kept      bool
	}{
		"nothing changes":          {others, 20 * time.Second, true},
		"the PC joins its network": {own, 20 * time.Second, false},
		"what was told runs out":   {others, -time.Second, false},
	} {
		t.Run(name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "pc-addresses")
			t.Setenv(pcaddress.Variable, file)
			pctoldtest.Tell(t, file, others, 20*time.Second)
			var far net.Conn
			e, err := startEgress(filepath.Join(gatewayDir(t), "s"), newEgressRules(nil, true), slog.New(slog.DiscardHandler), hostnet.Net{
				LookupIP: func(context.Context, string) ([]netip.Addr, error) { return []netip.Addr{publicAddr}, nil },
				DialAddr: func(context.Context, netip.AddrPort) (net.Conn, error) {
					pctoldtest.Tell(t, file, c.meanwhile, c.left)
					var near net.Conn
					near, far = net.Pipe()
					return near, nil
				},
			})
			require.NoError(t, err)
			t.Cleanup(e.close)
			conn, err := e.dial(t.Context(), "tcp", "site.test:443")
			if c.kept {
				require.NoError(t, err)
				require.NoError(t, conn.Close())
				return
			}
			require.ErrorIs(t, err, errRefused)
			_ = far.SetReadDeadline(time.Now().Add(300 * time.Millisecond)) // an error where it is closed
			_, err = far.Read(make([]byte, 1))
			assert.ErrorIs(t, err, io.EOF)
		})
	}
}

// The log says once that the PC's addresses became unknown or known, and once of each network that is ignored.
func TestEgressProxy_LogsWhenThePCsAddressesAreUnknownAndWhichNetworkIsIgnored(t *testing.T) {
	file := filepath.Join(t.TempDir(), "pc-addresses")
	t.Setenv(pcaddress.Variable, file)
	log := &lockedBuffer{}
	e := &egressProxy{log: slog.New(slog.NewTextHandler(log, nil)), closed: make(chan struct{}), pc: pcaddress.FromEnvironment()}
	done := make(chan struct{})
	go func() { defer close(done); e.followPC(10 * time.Millisecond) }()
	says := func(line string) {
		t.Helper()
		require.Eventually(t, func() bool { return strings.Contains(log.String(), line) }, 5*time.Second, 5*time.Millisecond, line)
	}
	says("the PC's addresses are not known")
	time.Sleep(50 * time.Millisecond) // more looks, which say nothing
	pctoldtest.Tell(t, file, `"networks":["93.184.216.34/1","93.184.216.35/24"]`, 20*time.Second)
	says("the PC's addresses are known")
	says("network=93.184.216.34/1")
	time.Sleep(100 * time.Millisecond)
	close(e.closed)
	<-done
	assert.Equal(t, 3, strings.Count(log.String(), "\n"), log.String())
}

// The place tells a runner that the PC's addresses are followed, whose own unit may lack the variable: its
// proxy then reaches nothing.
func TestEgressProxy_ReachesNothingWhereTheRunnersUnitLacksThePCsAddresses(t *testing.T) {
	t.Setenv(pcaddress.Variable, "")
	require.NoError(t, os.Unsetenv(pcaddress.Variable))
	for _, followed := range []bool{false, true} {
		rules := newEgressRules(nil, true)
		rules.pcTold = followed
		e, err := startEgress(filepath.Join(gatewayDir(t), "s"), rules, slog.New(slog.DiscardHandler), hostnet.Net{
			LookupIP: func(context.Context, string) ([]netip.Addr, error) { return []netip.Addr{publicAddr}, nil },
			DialAddr: func(context.Context, netip.AddrPort) (net.Conn, error) {
				near, _ := net.Pipe()
				return near, nil
			},
		})
		require.NoError(t, err)
		t.Cleanup(e.close)
		conn, err := e.dial(t.Context(), "tcp", "site.test:443")
		if followed {
			require.ErrorIs(t, err, errRefused)
			continue
		}
		require.NoError(t, err, "control")
		require.NoError(t, conn.Close())
	}
}

// Narrower rules over addresses close no connection to a login host, which they do not hold.
func TestEgressProxy_NarrowerRulesLeaveALoginsConnectionOpen(t *testing.T) {
	rules := newEgressRules(nil, true)
	rules.login = []string{"site.test"}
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
	for host, want := range map[string]error{"site.test:443": os.ErrDeadlineExceeded, "other.test:443": io.EOF} {
		conn, err := e.dial(t.Context(), "tcp", host)
		require.NoError(t, err)
		defer conn.Close()
		require.NoError(t, far.SetReadDeadline(time.Now().Add(300*time.Millisecond)))
		e.narrow(newEgressRules([]v1alpha1.EgressRule{}, false))
		_, err = far.Read(make([]byte, 1))
		require.ErrorIs(t, err, want, host)
		e.mu.Lock()
		e.narrowed = nil
		e.mu.Unlock()
	}
}

// What the place hands a runner says whether the PC's addresses are followed.
func TestLaunch_TellsTheRunnerToFollowThePCsAddresses(t *testing.T) {
	p := newTestProvider(t, testConfig(t))
	for _, followed := range []bool{false, true} {
		if followed {
			t.Setenv(pcaddress.Variable, "/run/garam/pc-addresses")
		}
		e := p.egress("one", v1alpha1.Spec{}, sandboxSpec{}, t.TempDir())
		assert.Equal(t, followed, e.PCTold)
	}
}

func TestBrowser_FollowsThePCsAddressesAsThePlaceDoes(t *testing.T) {
	for _, followed := range []bool{false, true} {
		t.Run(strconv.FormatBool(followed), func(t *testing.T) {
			if followed {
				t.Setenv(pcaddress.Variable, "/run/garam/pc-addresses")
			}
			r, _ := browserRunners(t)
			held, err := r.start(t.Context(), "ada", browserSpec(t, "allowed.test"), json.RawMessage(`{}`), echoing)
			require.NoError(t, err)
			defer func() { _ = held.Close() }()
			assert.Equal(t, followed, held.launch.PCTold)
		})
	}

	// The runner's own unit lacks the variable.
	spec := browserSpec(t, "allowed.test")
	told := runnerBrowser{PCTold: true}.reaches(hostnet.Net{
		LookupIP: func(context.Context, string) ([]netip.Addr, error) { return []netip.Addr{publicAddr}, nil },
		DialAddr: func(context.Context, netip.AddrPort) (net.Conn, error) { return nil, errors.New("it was dialled") },
	})
	spec.pcTold, spec.Network = told.pcTold, told.Network
	b, err := newBrowserSandbox(t).startBrowserCommand(spec, echoing)
	require.NoError(t, err)
	defer func() { _ = b.Close() }()
	_, err = b.egress.dial(t.Context(), "tcp", "allowed.test:443")
	require.ErrorIs(t, err, errRefused)
}

// An address of the host's own is its own also as another network carries it.
func TestHostAddress_ReadsTheAddressAnotherCarries(t *testing.T) {
	for addr, own := range map[string]bool{
		"127.0.0.1": true, "::1": true, "::1%eth0": true, "64:ff9b::7f00:1": true, "2002:7f00:1::1": true,
		"93.184.216.34": false, "64:ff9b::5db8:d822": false,
	} {
		assert.Equal(t, own, hostAddress(netip.MustParseAddr(addr)), addr)
	}
}
