package hostworkspace

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/internal/hostnet"
	"github.com/garamsh/garam/bot/internal/loginrenewal"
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
	rules.renewing = renewing{in: &all, host: host, workspace: "one", file: file, within: 35 * time.Second}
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
	asked := func() int {
		client := http.Client{Transport: &http.Transport{
			Proxy:             http.ProxyURL(&url.URL{Scheme: "http", Host: "proxy"}),
			DialContext:       func(context.Context, string, string) (net.Conn, error) { return net.Dial("unix", sock) },
			DisableKeepAlives: true,
		}}
		res, err := client.Get(loginrenewal.URL)
		require.NoError(t, err)
		require.NoError(t, res.Body.Close())
		return res.StatusCode
	}
	under := func() bool { return all.under(func(r *renewal) bool { return r.workspace == "one" }) }

	model := connect("model.example.com")
	defer model.Close()
	assert.Zero(t, kept(), "no login is renewed there")
	assert.Equal(t, loginrenewal.Settled, asked())
	conn := connect(host)
	_, err = conn.Write([]byte("renew"))
	require.NoError(t, err)
	assert.True(t, under())
	assert.Equal(t, loginrenewal.Renewing, asked(), "the workspace's own adapter is told")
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

// unanswering is a network on which every host is one that takes what is sent and says nothing, at once: a
// connection that is not open yet when the Bot closes it counts as no renewal, so a test that reached the
// real host would end a run by how far away that host is.
func unanswering(t *testing.T) hostnet.Net {
	t.Helper()
	host, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = host.Close() })
	go func() {
		for {
			conn, err := host.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				_, _ = io.Copy(io.Discard, conn)
			}()
		}
	}()

	return hostnet.Net{
		LookupIP: func(context.Context, string) ([]netip.Addr, error) {
			return []netip.Addr{netip.MustParseAddr("1.1.1.1")}, nil
		},
		DialAddr: func(context.Context, netip.AddrPort) (net.Conn, error) {
			return net.Dial("tcp", host.Addr().String())
		},
	}
}

// connectsOn is a workspace of a Claude Code Bot that opens one connection after another to where Claude Code
// renews its login, as a Bot could to put its own end off, and answers the provider and the spec. Each
// connection is open before the next replaces it, and counts for renewalWrites after, so one counts at
// every time.
func connectsOn(t *testing.T) (*Provider, v1alpha1.Spec) {
	t.Helper()
	requireSandbox(t)
	p := newTestProvider(t, loginsConfig(t, anOwner(t)))
	// Long enough that a slow machine's calls are all made before it has passed.
	p.renewalWait = 10 * time.Second
	reaching(p, unanswering(t))
	writeFiles(t, filepath.Join(p.cfg.Logins, ClaudeHarness, DefaultAccount), map[string]string{"login/.credentials.json": "{}"})
	spec := engineSpec(ClaudeHarness, DefaultAccount)
	spec.Env, spec.Resources = map[string]string{"RIGHTS": "old"}, resources
	running(t, p, "one", spec)
	const connect = `while :; do
		exec 3<>/dev/tcp/127.0.0.1/3128
		printf 'CONNECT platform.claude.com:443 HTTP/1.1\r\nHost: platform.claude.com:443\r\n\r\n' >&3
		read -r -t 30 _ <&3
		sleep 0.02
	done`
	go func() {
		_, _ = p.Exec(context.Background(), "one", v1alpha1.ExecRequest{Command: []string{"bash", "-c", connect}, Timeout: time.Minute})
	}()
	p.mu.Lock()
	one := p.live["one"]
	p.mu.Unlock()
	require.Eventually(t, func() bool { return one.renewing(t.Context()) }, time.Minute, time.Millisecond)

	return p, spec
}

// TestRenewals_ABotThatKeepsConnectingKeepsNoRunItsPlaceEnds holds that a run whose rights are taken away
// ends in the time a renewal has, though the caller that took them away left before, and that nothing
// starts with them again.
func TestRenewals_ABotThatKeepsConnectingKeepsNoRunItsPlaceEnds(t *testing.T) {
	left := func(t *testing.T) context.Context {
		ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
		t.Cleanup(cancel)
		return ctx
	}
	runOf := func(p *Provider) *process {
		p.mu.Lock()
		defer p.mu.Unlock()
		return p.live["one"]
	}
	ends := func(t *testing.T, run *process) {
		t.Helper()
		assert.True(t, run.alive(), "it waits for what may be a renewal")
		select {
		case <-run.done:
		case <-time.After(time.Minute):
			t.Fatal("the run goes on")
		}
	}
	t.Run("another spec", func(t *testing.T) {
		t.Parallel()
		p, spec := connectsOn(t)
		was := runOf(p)
		spec.Env = map[string]string{"RIGHTS": "new"}
		_, _, err := p.Create(left(t), "one", spec)
		require.ErrorIs(t, err, context.DeadlineExceeded)
		_, _, err = p.running("one")
		require.ErrorIs(t, err, v1alpha1.ErrNotRunning, "nothing more is run in it")
		_, _, err = p.Create(left(t), "one", spec)
		require.ErrorIs(t, err, context.DeadlineExceeded, "the next caller waits for the same end")
		ends(t, was)
		_, err = p.Start(t.Context(), "one")
		require.NoError(t, err)
		waitPhase(t, p, "one", v1alpha1.PhaseRunning)
		_, said := run(t, p, "one", "sh", "-c", "echo $RIGHTS")
		assert.Equal(t, "new\n", said)
	})
	t.Run("a delete", func(t *testing.T) {
		t.Parallel()
		p, _ := connectsOn(t)
		was := runOf(p)
		require.ErrorIs(t, p.Delete(left(t), "one"), context.DeadlineExceeded)
		_, err := p.Start(left(t), "one")
		require.ErrorIs(t, err, context.DeadlineExceeded, "it is being removed")
		ends(t, was)
		require.Eventually(t, func() bool {
			_, err := p.Get(t.Context(), "one")
			return errors.Is(err, v1alpha1.ErrNotFound)
		}, time.Minute, 10*time.Millisecond)
	})
	t.Run("a stop", func(t *testing.T) {
		t.Parallel()
		p, _ := connectsOn(t)
		was := runOf(p)
		_, err := p.Stop(left(t), "one", 0)
		require.NoError(t, err)
		ends(t, was)
	})
}

// An engine that renews at the host it works with has a connection there all along.
func TestRenewals_AConnectionToAHostOfItsWorkIsOneOnlyUnderTheEnginesLock(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	file, lock := filepath.Join(dir, "login"), filepath.Join(dir, "lock")
	require.NoError(t, os.WriteFile(file, []byte("before"), 0o600))
	var all renewals
	one := &renewal{renewing: renewing{in: &all, workspace: "one", file: file, lock: lock, within: time.Minute}}
	all.until = map[*renewal]time.Time{one: time.Now().Add(time.Minute)}
	every := func(*renewal) bool { return true }
	assert.False(t, all.under(every), "it works")
	require.NoError(t, os.Mkdir(lock, 0o700))
	assert.True(t, all.under(every), "it renews")
	require.NoError(t, os.Remove(lock))
	assert.False(t, all.under(every), "it has")
}
