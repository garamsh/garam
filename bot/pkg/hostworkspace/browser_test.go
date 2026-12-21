package hostworkspace

import (
	"context"
	"log/slog"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/internal/hostnet"
)

// goodBrowserSpec is a spec check accepts: an executable in a folder of its own, and three other
// folders that exist.
func goodBrowserSpec(t *testing.T) BrowserSpec {
	t.Helper()
	root := t.TempDir()
	build := filepath.Join(root, "build")
	require.NoError(t, os.Mkdir(build, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(build, "shell"), []byte("#!/bin/sh\n"), 0o700))
	spec := BrowserSpec{
		Executable: filepath.Join(build, "shell"),
		Profile:    filepath.Join(root, "profile"),
		Downloads:  filepath.Join(root, "downloads"),
		RuntimeDir: filepath.Join(root, "run"),
		Hosts:      []string{"example.com", "a-b.example.org"},
	}
	for _, d := range []string{spec.Profile, spec.Downloads, spec.RuntimeDir} {
		require.NoError(t, os.Mkdir(d, 0o700))
	}

	return spec
}

func TestBrowserSpec_Check(t *testing.T) {
	require.NoError(t, goodBrowserSpec(t).check())

	for name, tc := range map[string]struct {
		change func(*BrowserSpec)
		want   string
	}{
		"a relative profile":          {func(s *BrowserSpec) { s.Profile = "profile" }, "not a clean absolute path"},
		"an unclean downloads path":   {func(s *BrowserSpec) { s.Downloads += "/../downloads" }, "not a clean absolute path"},
		"the root as runtime folder":  {func(s *BrowserSpec) { s.RuntimeDir = "/" }, "not a clean absolute path"},
		"a relative build":            {func(s *BrowserSpec) { s.Executable = "shell" }, "not a clean absolute path"},
		"a profile that is not there": {func(s *BrowserSpec) { s.Profile += "-gone" }, "is not a folder"},
		"a downloads path that is a file": {func(s *BrowserSpec) {
			require.NoError(t, os.WriteFile(s.Downloads+"-file", nil, 0o600))
			s.Downloads += "-file"
		}, "is not a folder"},
		"a runtime folder that is not there": {func(s *BrowserSpec) { s.RuntimeDir += "-gone" }, "is not a folder"},
		"the same folder twice":              {func(s *BrowserSpec) { s.Downloads = s.Profile }, "hold each other"},
		"downloads inside the profile": {func(s *BrowserSpec) {
			s.Downloads = filepath.Join(s.Profile, "downloads")
			require.NoError(t, os.Mkdir(s.Downloads, 0o700))
		}, "hold each other"},
		"a profile inside the downloads": {func(s *BrowserSpec) {
			s.Profile = filepath.Join(s.Downloads, "profile")
			require.NoError(t, os.Mkdir(s.Profile, 0o700))
		}, "hold each other"},
		"a profile inside the build's folder": {func(s *BrowserSpec) {
			s.Profile = filepath.Join(filepath.Dir(s.Executable), "profile")
			require.NoError(t, os.Mkdir(s.Profile, 0o700))
		}, "build's folder"},
		"a runtime folder holding the build": {func(s *BrowserSpec) { s.RuntimeDir = filepath.Dir(filepath.Dir(s.Executable)) }, "build's folder"},
		"a build with no execute bit":        {func(s *BrowserSpec) { require.NoError(t, os.Chmod(s.Executable, 0o600)) }, "not an executable file"},
		"an upper-case host":                 {func(s *BrowserSpec) { s.Hosts = []string{"Example.com"} }, "not a name"},
		"a host with a port":                 {func(s *BrowserSpec) { s.Hosts = []string{"example.com:443"} }, "not a name"},
		"a wildcard host":                    {func(s *BrowserSpec) { s.Hosts = []string{"*.example.com"} }, "not a name"},
		"an address as a host":               {func(s *BrowserSpec) { s.Hosts = []string{"10.0.0.1"} }, "not a name"},
		"an empty host":                      {func(s *BrowserSpec) { s.Hosts = []string{""} }, "not a name"},
		"a host with a slash":                {func(s *BrowserSpec) { s.Hosts = []string{"example.com/x"} }, "not a name"},
		"a host listed twice":                {func(s *BrowserSpec) { s.Hosts = []string{"example.com", "example.org", "example.com"} }, "listed twice"},
	} {
		t.Run(name, func(t *testing.T) {
			spec := goodBrowserSpec(t)
			tc.change(&spec)
			err := spec.check()
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.want)
		})
	}
}

// TestBrowserSpec_CheckTakesNoHostsAtAll holds that a browser with no hosts is a spec, which reaches
// nothing, and not an error.
func TestBrowserSpec_CheckTakesNoHostsAtAll(t *testing.T) {
	spec := goodBrowserSpec(t)
	spec.Hosts = nil
	assert.NoError(t, spec.check())
}

// TestBrowserArgs holds that the browser starts with its own sandbox on, its pipe, the proxy and
// the loopback through it, and without its background requests.
func TestBrowserArgs(t *testing.T) {
	args := browserArgs("/anywhere/chrome-headless-shell")
	assert.Equal(t, "/browser/chrome-headless-shell", args[0])
	for _, want := range []string{
		"--remote-debugging-pipe", "--disable-dev-shm-usage", "--proxy-server=http://127.0.0.1:3128",
		"--proxy-bypass-list=<-loopback>", "--user-data-dir=/workspace/profile",
		"--disable-background-networking", "--disable-component-update",
	} {
		assert.Contains(t, args, want)
	}
	for _, arg := range args {
		assert.NotContains(t, arg, "no-sandbox")
		assert.NotContains(t, arg, "disable-setuid-sandbox")
	}
}

// browserProxy is an egress proxy of the browser's rules over a network that answers every name
// with the public address and connects to a pipe, counting the connections it made.
func browserProxy(t *testing.T, hosts []string) (*egressProxy, *[]netip.AddrPort) {
	t.Helper()
	var dialed []netip.AddrPort
	dir, err := os.MkdirTemp("/tmp", "bp")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	e, err := startEgressVia(filepath.Join(dir, "e.sock"), newBrowserRules(hosts), slog.New(slog.DiscardHandler), hostnet.Net{
		LookupIP: func(context.Context, string) ([]netip.Addr, error) { return []netip.Addr{publicAddr}, nil },
		DialAddr: func(_ context.Context, addr netip.AddrPort) (net.Conn, error) {
			dialed = append(dialed, addr)
			conn, _ := net.Pipe()
			return conn, nil
		},
	})
	require.NoError(t, err)
	t.Cleanup(e.close)

	return e, &dialed
}

// TestBrowserRules_ReachOnlyListedNamesOnTheWebPorts holds that the proxy dials a listed name on port
// 80 and 443 and nothing else: not another port, not a name off the list, not an address.
func TestBrowserRules_ReachOnlyListedNamesOnTheWebPorts(t *testing.T) {
	e, dialed := browserProxy(t, []string{"allowed.test"})
	for address, ok := range map[string]bool{
		"allowed.test:80":     true,
		"allowed.test:443":    true,
		"ALLOWED.test.:443":   true,
		"allowed.test:22":     false,
		"allowed.test:8080":   false,
		"allowed.test:8443":   false,
		"other.test:443":      false,
		"sub.allowed.test:80": false,
		"93.184.216.34:443":   false,
	} {
		conn, err := e.dial(t.Context(), "tcp", address)
		if ok {
			assert.NoError(t, err, address)
			if conn != nil {
				conn.Close()
			}
			continue
		}
		assert.ErrorIs(t, err, errRefused, address)
	}
	assert.Equal(t, []netip.AddrPort{
		netip.AddrPortFrom(publicAddr, 80), netip.AddrPortFrom(publicAddr, 443), netip.AddrPortFrom(publicAddr, 443),
	}, sortedPorts(*dialed))
}

func sortedPorts(in []netip.AddrPort) []netip.AddrPort {
	out := slices.Clone(in)
	slices.SortFunc(out, func(a, b netip.AddrPort) int { return int(a.Port()) - int(b.Port()) })

	return out
}

// TestBrowserRules_NoHostsRefuseEverything holds that a browser with an empty list reaches nothing,
// as a list that is not there would not.
func TestBrowserRules_NoHostsRefuseEverything(t *testing.T) {
	for _, hosts := range [][]string{nil, {}} {
		e, dialed := browserProxy(t, hosts)
		for _, address := range []string{"allowed.test:443", "allowed.test:80", "93.184.216.34:80", "127.0.0.1:80", "localhost:80"} {
			_, err := e.dial(t.Context(), "tcp", address)
			assert.ErrorIs(t, err, errRefused, address)
		}
		assert.Empty(t, *dialed)
	}
}
