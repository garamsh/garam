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
	"sync"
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

// TestEgressProxy_ReachesNoNetworkOfItsOwnPC holds a workspace on a PC that runs its bots itself from that PC's
// addresses and their networks, as they are at each connection, also over an open one.
func TestEgressProxy_ReachesNoNetworkOfItsOwnPC(t *testing.T) {
	t.Setenv(pcaddress.Variable, "")
	require.NoError(t, os.Unsetenv(pcaddress.Variable))
	named := func(addr netip.Addr) egressRules {
		return newEgressRules([]v1alpha1.EgressRule{{Prefix: netip.PrefixFrom(addr, addr.BitLen()), Protocol: v1alpha1.ProtocolTCP}}, false)
	}
	login := newEgressRules(nil, false)
	login.login = []string{"site.test"}
	private := netip.MustParseAddr("10.1.2.3")
	for name, c := range map[string]struct {
		rules egressRules
		to    netip.Addr
		held  bool
	}{
		"the public network":           {newEgressRules(nil, true), publicAddr, true},
		"a rule that names it":         {named(publicAddr), publicAddr, true},
		"an engine's login":            {login, publicAddr, true},
		"the browser's list":           {newBrowserRules([]string{"site.test"}), publicAddr, true},
		"a rule for a private address": {named(private), private, false},
		"developer mode":               {egressRules{any: true}, publicAddr, false},
	} {
		t.Run(name, func(t *testing.T) {
			var mu sync.Mutex
			var here []netip.Prefix
			var unread error
			has := func(err error, networks ...string) {
				mu.Lock()
				defer mu.Unlock()
				here, unread = nil, err
				for _, n := range networks {
					here = append(here, netip.MustParsePrefix(n))
				}
			}
			var far net.Conn
			e, err := startEgress(filepath.Join(gatewayDir(t), "s"), c.rules, slog.New(slog.DiscardHandler), hostnet.Net{
				LookupIP: func(context.Context, string) ([]netip.Addr, error) { return []netip.Addr{c.to}, nil },
				DialAddr: func(context.Context, netip.AddrPort) (net.Conn, error) {
					var near net.Conn
					near, far = net.Pipe()
					return near, nil
				},
				Here: func() ([]netip.Prefix, error) {
					mu.Lock()
					defer mu.Unlock()
					return here, unread
				},
			})
			require.NoError(t, err)
			t.Cleanup(e.close)
			reached := func() bool {
				t.Helper()
				conn, err := e.dial(t.Context(), "tcp", "site.test:443")
				if err != nil {
					require.ErrorIs(t, err, errRefused)
					return false
				}
				t.Cleanup(func() { _ = conn.Close() })
				return true
			}

			own, neighbour := netip.PrefixFrom(c.to, 24).String(), netip.PrefixFrom(c.to.Next(), 24).String()
			for _, networks := range []string{own, neighbour} {
				has(nil, networks)
				assert.Equal(t, !c.held, reached(), networks)
			}
			has(errors.New("the kernel does not say"))
			assert.Equal(t, !c.held, reached(), "they cannot be read")
			for _, wide := range []string{"0.0.0.0/0", "8.0.0.1/1", "200.0.0.1/1", "::/0", "2606::1/3"} {
				has(nil, wide)
				assert.True(t, reached(), "a VPN's %s takes in no other address", wide)
			}

			has(nil, "192.0.2.7/24")
			require.True(t, reached())
			require.NoError(t, far.SetReadDeadline(time.Now().Add(1300*time.Millisecond)))
			_, err = far.Read(make([]byte, 1))
			require.ErrorIs(t, err, os.ErrDeadlineExceeded, "the PC is on another network")
			has(nil, neighbour)
			require.NoError(t, far.SetReadDeadline(time.Now().Add(1300*time.Millisecond)))
			_, err = far.Read(make([]byte, 1))
			if c.held {
				require.ErrorIs(t, err, io.EOF, "the PC joined its network")
			} else {
				require.ErrorIs(t, err, os.ErrDeadlineExceeded)
			}
		})
	}
}
