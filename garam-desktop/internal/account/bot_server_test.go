package account_test

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/lib/session/issuertest"
)

// seen is a request a registered bot made to a route of garam: the
// route, and the actions the delegated token it presented was asked
// for.
type seen struct {
	Route string
	Scope []string
}

// botGaram is garam as a registered bot calls it: the issuer answers the
// exchange, and every other route takes a delegated token under the
// DPoP scheme with a proof beside it, records the route and the token's
// scope, and answers as handle does.
type botGaram struct {
	// noToken is the status its token endpoint answers instead of a token.
	noToken int
	issuer  *issuertest.Issuer
	handle  func(w http.ResponseWriter, r *http.Request, path string)
	// person answers what the signed-in person calls, nil for nothing.
	person func(w http.ResponseWriter, r *http.Request, path string)

	mu    sync.Mutex
	calls []seen
}

func (g *botGaram) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if g.noToken != 0 && strings.HasSuffix(r.URL.Path, "/token") {
		w.WriteHeader(g.noToken)
		return
	}
	if issuertest.Handles(r.URL.Path) || r.URL.Path == "/api/v1/auth/logout" {
		g.issuer.ServeHTTP(w, r)
		return
	}
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "DPoP ")
	if !ok && g.person != nil {
		g.person(w, r, strings.TrimPrefix(r.URL.Path, "/api"))
		return
	}
	if !ok || r.Header.Get("DPoP") == "" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	parts := strings.Split(token, ".")
	var claims struct{ Scope string }
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil || json.Unmarshal(payload, &claims) != nil {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/api")
	g.mu.Lock()
	g.calls = append(g.calls, seen{Route: r.Method + " " + path, Scope: strings.Fields(claims.Scope)})
	g.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	g.handle(w, r, path)
}

func (g *botGaram) seen() []seen {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]seen(nil), g.calls...)
}

// botClient is a signed-in client of a botGaram answering through handle.
func botClient(t *testing.T, handle func(w http.ResponseWriter, r *http.Request, path string)) (*account.Client, *botGaram) {
	t.Helper()
	g := &botGaram{issuer: issuertest.New(), handle: handle}
	srv := httptest.NewServer(g)
	t.Cleanup(srv.Close)
	c := account.New(newSession(t, srv.URL, srv.Client()))
	signIn(t, c, srv)
	return c, g
}

// assertScopes holds that each route was called with a token for the
// actions it names, and no others.
func assertScopes(t *testing.T, g *botGaram, want map[string]string) {
	t.Helper()
	got := map[string]string{}
	for _, c := range g.seen() {
		got[c.Route] = strings.Join(c.Scope, " ")
	}
	assert.Equal(t, want, got)
	assert.Len(t, g.issuer.Exchanges, len(unique(want)), "one exchange for each bot and set of actions")
	for _, e := range g.issuer.Exchanges {
		assert.Equal(t, "grn:acme/iam/bot/keeper", e.Bot)
	}
}

func unique(m map[string]string) map[string]bool {
	out := map[string]bool{}
	for _, v := range m {
		out[v] = true
	}
	return out
}
