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
	"sync"
	"sync/atomic"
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
		joined    string
		kept      bool
	}{
		"nothing changes":                {others, 20 * time.Second, "93.184.217.34/24", true},
		"the PC joins its network":       {own, 20 * time.Second, "", false},
		"what was told runs out":         {others, -time.Second, "", false},
		"this machine joins its network": {others, 20 * time.Second, "93.184.216.35/24", false},
	} {
		t.Run(name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "pc-addresses")
			t.Setenv(pcaddress.Variable, file)
			pctoldtest.Tell(t, file, others, 20*time.Second)
			var far net.Conn
			var dialled atomic.Bool
			e, err := startEgress(filepath.Join(gatewayDir(t), "s"), newEgressRules(nil, true), slog.New(slog.DiscardHandler), hostnet.Net{
				LookupIP: func(context.Context, string) ([]netip.Addr, error) { return []netip.Addr{publicAddr}, nil },
				Here: func() ([]netip.Prefix, error) {
					if c.joined == "" || !dialled.Load() {
						return nil, nil
					}
					return []netip.Prefix{netip.MustParsePrefix(c.joined)}, nil
				},
				DialAddr: func(context.Context, netip.AddrPort) (net.Conn, error) {
					dialled.Store(true)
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

// The log says once that the addresses of the PC or of this machine became unknown or known, and once of each
// network that is ignored.
func TestEgressProxy_LogsWhenThePCsAddressesAreUnknownAndWhichNetworkIsIgnored(t *testing.T) {
	const networks = `"networks":["93.184.216.34/1","93.184.216.35/24"]`
	for name, c := range map[string]struct {
		told  bool
		any   bool
		of    string
		lines int
	}{
		"told by the PC":          {true, false, "the PC", 3},
		"of the machine":          {false, false, "this machine", 3},
		"of it in developer mode": {false, true, "", 0},
	} {
		t.Run(name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "pc-addresses")
			var known atomic.Bool
			here := func() ([]netip.Prefix, error) {
				switch {
				case c.told:
					return nil, nil
				case !known.Load():
					return nil, errors.New("the kernel does not say")
				}
				return []netip.Prefix{netip.MustParsePrefix("93.184.216.34/1"), netip.MustParsePrefix("93.184.216.35/24")}, nil
			}
			t.Setenv(pcaddress.Variable, file)
			if !c.told {
				require.NoError(t, os.Unsetenv(pcaddress.Variable))
			}
			log := &lockedBuffer{}
			e := &egressProxy{
				rules: egressRules{any: c.any}, net: hostnet.Net{Here: here}, pc: pcaddress.FromEnvironment(),
				log: slog.New(slog.NewTextHandler(log, nil)), closed: make(chan struct{}),
			}
			done := make(chan struct{})
			go func() { defer close(done); e.followPC(10 * time.Millisecond) }()
			says := func(line string) {
				t.Helper()
				require.Eventually(t, func() bool { return c.lines == 0 || strings.Contains(log.String(), line) }, 5*time.Second, 5*time.Millisecond, line)
			}
			says("the addresses of " + c.of + " are not known")
			time.Sleep(50 * time.Millisecond) // more looks, which say nothing
			pctoldtest.Tell(t, file, networks, 20*time.Second)
			known.Store(true)
			says("the addresses of " + c.of + " are known")
			says("a network of " + c.of + " is ignored")
			time.Sleep(100 * time.Millisecond)
			close(e.closed)
			<-done
			assert.Equal(t, c.lines, strings.Count(log.String(), "\n"), log.String())
			assert.Equal(t, c.lines != 0, strings.Contains(log.String(), "network=93.184.216.34/1"))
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

// Who has a Bot refused, or cut off, by the network their PC is on reads why, in the Bot's answer and in the log.
func TestEgressProxy_SaysThatAnAddressIsOfThePCsNetwork(t *testing.T) {
	t.Setenv(pcaddress.Variable, "")
	require.NoError(t, os.Unsetenv(pcaddress.Variable))
	var joined atomic.Bool
	joined.Store(true)
	log := &lockedBuffer{}
	socket := filepath.Join(gatewayDir(t), "s")
	e, err := startEgress(socket, newEgressRules(nil, true), slog.New(slog.NewTextHandler(log, nil)), hostnet.Net{
		LookupIP: func(context.Context, string) ([]netip.Addr, error) { return []netip.Addr{publicAddr}, nil },
		DialAddr: func(context.Context, netip.AddrPort) (net.Conn, error) {
			near, _ := net.Pipe()
			return near, nil
		},
		Here: func() ([]netip.Prefix, error) {
			if !joined.Load() {
				return nil, nil
			}
			return []netip.Prefix{netip.PrefixFrom(publicAddr.Next(), 24)}, nil
		},
	})
	require.NoError(t, err)
	t.Cleanup(e.close)
	bot, err := net.Dial("unix", socket)
	require.NoError(t, err)
	defer bot.Close()
	_, err = io.WriteString(bot, "CONNECT site.test:443 HTTP/1.1\r\nHost: site.test:443\r\nConnection: close\r\n\r\n")
	require.NoError(t, err)
	answer, err := io.ReadAll(bot)
	require.NoError(t, err)
	const why = "93.184.216.34 is blocked as an address of this PC or of a network it is on"
	assert.Contains(t, string(answer), "403 Forbidden")
	assert.Contains(t, string(answer), why)
	assert.Contains(t, log.String(), why)

	joined.Store(false)
	conn, err := e.dial(t.Context(), "tcp", "site.test:443")
	require.NoError(t, err)
	defer conn.Close()
	joined.Store(true)
	require.Eventually(t, func() bool {
		return strings.Contains(log.String(), "it became an address of this PC or of a network it is on")
	}, 5*time.Second, 20*time.Millisecond, log)
}

// A device beside the PC is refused at a public IPv6 address too, whatever form the name server or the Bot
// gives it in, and where the PC's own address names no network but a route does.
func TestEgressProxy_ReachesNoDeviceBesideItsOwnPCInAnyForm(t *testing.T) {
	t.Setenv(pcaddress.Variable, "")
	require.NoError(t, os.Unsetenv(pcaddress.Variable))
	here := []netip.Prefix{netip.MustParsePrefix("93.184.216.7/24"), netip.MustParsePrefix("2606:2800:220:1::5/128"), netip.MustParsePrefix("2606:2800:220:1::/64")}
	for to, held := range map[string]bool{
		"2606:2800:220:1::5": true, "2606:2800:220:1::6": true, "64:ff9b::5db8:d822": true, "::ffff:93.184.216.34": true,
		"2606:2800:220:2::6": false, "64:ff9b::5db8:d922": false, "93.184.217.34": false,
	} {
		e, err := startEgress(filepath.Join(gatewayDir(t), "s"), newEgressRules(nil, true), slog.New(slog.DiscardHandler), hostnet.Net{
			LookupIP: func(context.Context, string) ([]netip.Addr, error) { return []netip.Addr{netip.MustParseAddr(to)}, nil },
			DialAddr: func(context.Context, netip.AddrPort) (net.Conn, error) {
				near, _ := net.Pipe()
				return near, nil
			},
			Here: func() ([]netip.Prefix, error) { return here, nil },
		})
		require.NoError(t, err)
		t.Cleanup(e.close)
		conn, err := e.dial(t.Context(), "tcp", "site.test:443")
		if held {
			require.ErrorIs(t, err, errRefused, to)
			require.ErrorContains(t, err, "blocked as an address of this PC", to)
			continue
		}
		require.NoError(t, err, to)
		require.NoError(t, conn.Close())
	}
	e := &egressProxy{rules: newEgressRules(nil, true), net: hostnet.Net{Here: func() ([]netip.Prefix, error) { return here, nil }}}
	require.Error(t, e.refusesPC(netip.MustParseAddr("2606:2800:220:1::6%eth0")))
}
