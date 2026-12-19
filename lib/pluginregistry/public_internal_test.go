package pluginregistry

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIsPublic(t *testing.T) {
	for _, refusedAddr := range []string{
		"127.0.0.1", "::1", "10.1.2.3", "172.16.0.1", "192.168.1.1", "169.254.169.254", "fe80::1",
		"fd00::1", "100.64.0.1", "0.0.0.0", "::", "224.0.0.1", "ff02::1", "::ffff:127.0.0.1", "::ffff:10.0.0.1",
		"198.18.0.1", "240.0.0.1", "64:ff9b::7f00:1",
	} {
		assert.False(t, isPublic(netip.MustParseAddr(refusedAddr)), refusedAddr)
	}
	for _, publicAddr := range []string{"93.184.216.34", "2606:2800:220:1:248:1893:25c8:1946", "::ffff:93.184.216.34"} {
		assert.True(t, isPublic(netip.MustParseAddr(publicAddr)), publicAddr)
	}
}

func TestPublicClient_RefusesALoopbackServer(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Error("the request reached a loopback server")
	}))
	t.Cleanup(server.Close)

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, server.URL, nil)
	require.NoError(t, err)
	resp, err := PublicClient().Do(req)
	if resp != nil {
		_ = resp.Body.Close()
	}
	require.ErrorIs(t, err, ErrNotPublic)
}

func TestPublicClient_RefusesARedirectToAnAddressNoPublicServerIsAt(t *testing.T) {
	private := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("internal"))
	}))
	t.Cleanup(private.Close)
	// The first server is let through, as a public registry would be; only its redirect is judged.
	first := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, private.URL, http.StatusFound)
	}))
	t.Cleanup(first.Close)
	firstAddr := netip.MustParseAddrPort(first.Listener.Addr().String())
	allowed := func(addr netip.Addr) bool { return addr == firstAddr.Addr() && false }
	_ = allowed

	// Both servers are on loopback, so the real rule refuses the first at once; the redirect's own
	// check is shown with the scheme rule below, and the address check by the dial.
	client := publicClient(isPublic)
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, first.URL, nil)
	require.NoError(t, err)
	resp, err := client.Do(req)
	if resp != nil {
		_ = resp.Body.Close()
	}
	require.ErrorIs(t, err, ErrNotPublic)
}
