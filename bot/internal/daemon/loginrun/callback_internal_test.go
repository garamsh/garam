package loginrun

import (
	"bytes"
	"context"
	"io"
	"log"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// anEngineBehind is a way back whose engine answers as handler does, and keeps what it was asked.
func anEngineBehind(t *testing.T, handler http.HandlerFunc) (address string, c *callback, asked func() []string) {
	t.Helper()
	var mu sync.Mutex
	var all []string
	engine := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		all = append(all, r.Method+" "+r.Host+r.URL.String())
		mu.Unlock()
		handler(w, r)
	}))
	t.Cleanup(engine.Close)
	address = freeAddress(t)
	c, err := listenCallback(address, os.Getuid())
	require.NoError(t, err)
	t.Cleanup(c.close)
	c.reach(func(ctx context.Context) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, "tcp", engine.Listener.Addr().String())
	})

	return address, c, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), all...)
	}
}

func freeAddress(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	require.NoError(t, err)
	require.NoError(t, l.Close())

	return l.Addr().String()
}

// call asks the way back as a browser does, and follows no redirect.
func call(t *testing.T, method, address, host, target string) (*http.Response, string) {
	t.Helper()
	r, err := http.NewRequestWithContext(t.Context(), method, "http://"+address+target, nil)
	require.NoError(t, err)
	r.Host = host
	transport := &http.Transport{DisableKeepAlives: true}
	res, err := transport.RoundTrip(r)
	require.NoError(t, err)
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	require.NoError(t, err)

	return res, string(body)
}

func TestCallback_PassesOnTheOneCallOfTheProvidersReturnAndNothingElse(t *testing.T) {
	address, _, asked := anEngineBehind(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "PAGE") })
	for name, refused := range map[string]struct{ method, host, target string }{
		"another method":      {http.MethodPost, codexCallbackHost, "/auth/callback?code=c"},
		"another path":        {http.MethodGet, codexCallbackHost, "/success?id_token=t"},
		"the engine's cancel": {http.MethodGet, codexCallbackHost, "/cancel"},
		"a path below":        {http.MethodGet, codexCallbackHost, "/auth/callback/x"},
		"another host":        {http.MethodGet, "attacker.example:1455", "/auth/callback?code=c"},
		"the name localhost":  {http.MethodGet, "localhost:1455", "/auth/callback?code=c"},
		"the port it came to": {http.MethodGet, address, "/auth/callback?code=c"},
	} {
		res, body := call(t, refused.method, address, refused.host, refused.target)
		assert.Equal(t, http.StatusNotFound, res.StatusCode, name)
		assert.NotContains(t, body, "PAGE", name)
	}
	require.Empty(t, asked())

	res, body := call(t, http.MethodGet, address, codexCallbackHost, "/auth/callback?code=c&state=s")
	assert.Equal(t, http.StatusOK, res.StatusCode)
	assert.Equal(t, "PAGE", body)
	assert.Equal(t, []string{"GET 127.0.0.1:1455/auth/callback?code=c&state=s"}, asked())
}

func TestCallback_FollowsTheEnginesRedirectItselfAndHandsNoTokenToTheBrowser(t *testing.T) {
	address, _, asked := anEngineBehind(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == codexCallbackPath {
			http.Redirect(w, r, "http://localhost:1455/success?id_token=SECRET", http.StatusFound)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, "<p>signed in</p>")
	})
	res, body := call(t, http.MethodGet, address, codexCallbackHost, "/auth/callback?code=c")
	assert.Equal(t, http.StatusOK, res.StatusCode)
	assert.Equal(t, "<p>signed in</p>", body)
	assert.Equal(t, "text/html", res.Header.Get("Content-Type"))
	assert.Empty(t, res.Header.Get("Location"))
	assert.Equal(t, "no-store", res.Header.Get("Cache-Control"))
	assert.Len(t, asked(), 2)
}

func TestCallback_FollowsNoRedirectThatLeadsElsewhere(t *testing.T) {
	for _, to := range []string{"https://example.invalid/success?id_token=SECRET", "http://localhost:1455/cancel?SECRET", "http://localhost:9/success?SECRET"} {
		address, _, asked := anEngineBehind(t, func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, to, http.StatusFound) })
		res, body := call(t, http.MethodGet, address, codexCallbackHost, "/auth/callback?code=c")
		assert.Equal(t, http.StatusOK, res.StatusCode, to)
		assert.Empty(t, res.Header.Get("Location"), to)
		assert.NotContains(t, body, "SECRET", to)
		assert.Len(t, asked(), 1, to)
	}
}

func TestCallback_LogsNoneOfACallsQuery(t *testing.T) {
	var written bytes.Buffer
	before, logger := log.Writer(), slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&written, &slog.HandlerOptions{Level: slog.LevelDebug})))
	log.SetOutput(&written)
	t.Cleanup(func() { slog.SetDefault(logger); log.SetOutput(before) })
	address, c, _ := anEngineBehind(t, func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) })
	res, body := call(t, http.MethodGet, address, codexCallbackHost, "/auth/callback?code=SECRET")
	assert.Equal(t, http.StatusBadGateway, res.StatusCode)
	assert.NotContains(t, body, "SECRET")
	call(t, http.MethodGet, address, "other", "/auth/callback?code=SECRET")
	c.close()
	assert.NotContains(t, written.String(), "SECRET")
}

func TestCallback_ListensNoMoreOnceClosed(t *testing.T) {
	address, c, _ := anEngineBehind(t, func(http.ResponseWriter, *http.Request) {})
	c.close()
	_, err := net.Dial("tcp", address)
	assert.Error(t, err)
}

func TestCallback_ListensOnTheLoopbackAlone(t *testing.T) {
	for _, address := range []string{"0.0.0.0:0", ":0", "[::]:0", "192.0.2.1:0", "localhost:0"} {
		c, err := listenCallback(address, os.Getuid())
		assert.Error(t, err, address)
		assert.Nil(t, c, address)
	}
	_, err := netip.ParseAddrPort(codexCallbackHost)
	require.NoError(t, err)
	c, err := listenCallback("127.0.0.1:0", os.Getuid())
	require.NoError(t, err)
	c.close()
}

func TestCallback_TakesTheCallOfTheUserWhoStartedTheSignInAlone(t *testing.T) {
	const target = codexCallbackPath + "?code=c&state=s"
	for name, spoil := range map[string]func(t *testing.T, c *callback){
		"another user's": func(_ *testing.T, c *callback) { c.owner++ },
		"one the table does not list": func(t *testing.T, c *callback) {
			c.table = filepath.Join(t.TempDir(), "tcp")
			require.NoError(t, os.WriteFile(c.table, []byte("  sl  local_address rem_address   st\n"), 0o600))
		},
		"where there is no table": func(t *testing.T, c *callback) { c.table = filepath.Join(t.TempDir(), "none") },
	} {
		t.Run(name, func(t *testing.T) {
			address, c, asked := anEngineBehind(t, func(http.ResponseWriter, *http.Request) {})
			spoil(t, c)

			res, _ := call(t, http.MethodGet, address, codexCallbackHost, target)

			assert.Equal(t, http.StatusForbidden, res.StatusCode)
			assert.Empty(t, asked())
		})
	}
	t.Run("the user's own", func(t *testing.T) {
		address, _, asked := anEngineBehind(t, func(http.ResponseWriter, *http.Request) {})

		res, _ := call(t, http.MethodGet, address, codexCallbackHost, target)

		assert.Equal(t, http.StatusOK, res.StatusCode)
		assert.Len(t, asked(), 1)
	})
}

func TestCallback_ClosesAtOnceOnConnectionsThatAskedNothing(t *testing.T) {
	address, c, _ := anEngineBehind(t, func(http.ResponseWriter, *http.Request) {})
	silent, err := net.Dial("tcp", address)
	require.NoError(t, err)
	defer silent.Close()
	half, err := net.Dial("tcp", address)
	require.NoError(t, err)
	defer half.Close()
	_, err = io.WriteString(half, "GET /auth/")
	require.NoError(t, err)
	// Both are the server's before it is closed.
	call(t, http.MethodGet, address, codexCallbackHost, "/")

	started := time.Now()
	c.close()

	assert.Less(t, time.Since(started), 2*time.Second)
}
