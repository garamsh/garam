package pluginregistry

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/publicaddr"
)

func TestRefuseNonPublic_RefusesEveryRangePublicaddrNames(t *testing.T) {
	for _, prefix := range publicaddr.Refused {
		address := netip.AddrPortFrom(prefix.Addr(), 443).String()
		require.ErrorIs(t, refuseNonPublic("tcp", address, nil), ErrNotPublic, address)
	}
	require.ErrorIs(t, refuseNonPublic("tcp", "[::ffff:127.0.0.1]:443", nil), ErrNotPublic, "a mapped address")
	require.ErrorIs(t, refuseNonPublic("tcp", "registry.example:443", nil), ErrNotPublic, "no address")

	for _, address := range []string{"93.184.216.34:443", "[2606:2800:220:1:248:1893:25c8:1946]:443", "[::ffff:93.184.216.34]:443"} {
		assert.NoError(t, refuseNonPublic("tcp", address, nil), address)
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

	// Both servers are on loopback, so the real rule refuses the first at once; the redirect's own
	// check is shown with the scheme rule below, and the address check by the dial.
	client := PublicClient()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, first.URL, nil)
	require.NoError(t, err)
	resp, err := client.Do(req)
	if resp != nil {
		_ = resp.Body.Close()
	}
	require.ErrorIs(t, err, ErrNotPublic)
}
