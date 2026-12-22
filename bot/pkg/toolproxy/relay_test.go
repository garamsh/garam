package toolproxy_test

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	toolproxyapi "github.com/garamsh/garam/bot/api/tool-proxy/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/toolproxy"
)

// relayedIssuer is a place's issuer a proxy relays to, which keeps what reached it.
type relayedIssuer struct {
	mu       sync.Mutex
	requests []*http.Request
	bodies   []string
	url      *url.URL
	roots    *x509.CertPool
}

func newRelayedIssuer(t *testing.T) *relayedIssuer {
	t.Helper()
	certificate, roots := localhost(t)
	issuer := &relayedIssuer{roots: roots}
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		issuer.mu.Lock()
		issuer.requests, issuer.bodies = append(issuer.requests, r), append(issuer.bodies, string(body))
		issuer.mu.Unlock()
		if strings.Contains(string(body), "hang") {
			<-r.Context().Done()
			return
		}
		if strings.Contains(string(body), "redirect") {
			http.Redirect(w, r, "/elsewhere", http.StatusTemporaryRedirect)
			return
		}
		w.Header().Set("Set-Cookie", "session=1")
		w.Header().Set("WWW-Authenticate", "Bearer")
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte("answered"))
	}))
	server.TLS = &tls.Config{Certificates: []tls.Certificate{certificate}, MinVersion: tls.VersionTLS12}
	server.StartTLS()
	t.Cleanup(server.Close)
	issuer.url = &url.URL{Scheme: "https", Host: "localhost:" + strconv.Itoa(server.Listener.Addr().(*net.TCPAddr).Port)}
	return issuer
}

func (i *relayedIssuer) reached() int {
	i.mu.Lock()
	defer i.mu.Unlock()
	return len(i.requests)
}

// relaying is a rig whose proxy relays the entry hub to issuer.
func relaying(t *testing.T, issuer *relayedIssuer, change ...func(*toolproxy.Config)) *rig {
	t.Helper()
	return newRig(t, nil, func(cfg *toolproxy.Config) {
		// The relay is at the place's own address, which SEC-4 keeps a tool's server from.
		cfg.Allowed = nil
		cfg.Relay = &toolproxy.Relay{
			Entries: []string{"hub"}, URL: issuer.url,
			Roots: func(context.Context) (*x509.CertPool, error) { return issuer.roots, nil },
		}
		for _, c := range change {
			c(cfg)
		}
	})
}

// relay sends one call of method to path below the tool surface, with token.
func (g *rig) relay(method, path, token, body string) *httptest.ResponseRecorder {
	g.t.Helper()
	req := httptest.NewRequestWithContext(g.t.Context(), method, path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Cookie", "c=1")
	req.Header.Set("X-Bot", "another")
	answer := httptest.NewRecorder()
	g.proxy.ToolSurface().ServeHTTP(answer, req)
	return answer
}

func TestProxy_RelaysAnEntryToItsPlacesIssuerWithTheCallsOwnTokenAlone(t *testing.T) {
	issuer := newRelayedIssuer(t)
	g := relaying(t, issuer)

	answer := g.relay(http.MethodPost, toolproxyapi.ControllerPath+"hub?bot=another", "the-issuers-token", `{"id":1}`)

	assert.Equal(t, http.StatusAccepted, answer.Code)
	assert.Equal(t, "answered", answer.Body.String())
	assert.Empty(t, answer.Header().Get("Set-Cookie"))
	assert.Empty(t, answer.Header().Get("WWW-Authenticate"))
	require.Equal(t, 1, issuer.reached())
	got := issuer.requests[0]
	assert.Equal(t, toolproxyapi.ControllerPath+"hub", got.URL.RequestURI())
	assert.Equal(t, "Bearer the-issuers-token", got.Header.Get("Authorization"))
	assert.Equal(t, `{"id":1}`, issuer.bodies[0])
	assert.Empty(t, got.Header.Get("Cookie"))
	assert.Empty(t, got.Header.Get("X-Bot"))
}

func TestProxy_RelaysNothingButTheEntriesItsPlaceNamed(t *testing.T) {
	issuer := newRelayedIssuer(t)
	g := relaying(t, issuer)

	for _, path := range []string{
		toolproxyapi.ControllerPath, toolproxyapi.ControllerPath + "mail", toolproxyapi.ControllerPath + "hub/",
		toolproxyapi.ControllerPath + "hub/../x", toolproxyapi.ControllerPath + "%68ub",
		toolproxyapi.ControllerPath + "hub%2F..", toolproxyapi.ControllerPath + "./hub",
	} {
		assert.Equal(t, http.StatusNotFound, g.relay(http.MethodPost, path, "t", "{}").Code, path)
	}
	assert.Equal(t, http.StatusMethodNotAllowed, g.relay(http.MethodPut, toolproxyapi.ControllerPath+"hub", "t", "{}").Code)
	assert.Equal(t, http.StatusRequestEntityTooLarge, g.relay(http.MethodPost, toolproxyapi.ControllerPath+"hub", "t",
		strings.Repeat("a", toolproxyapi.MaxRequestBody+1)).Code)
	own := g.token("github")
	assert.Equal(t, http.StatusForbidden, g.relay(http.MethodPost, toolproxyapi.ControllerPath+"hub", own, "{}").Code)
	assert.Zero(t, issuer.reached())

	assert.Equal(t, http.StatusBadGateway, g.relay(http.MethodPost, toolproxyapi.ControllerPath+"hub", "t", "redirect").Code)
	assert.Equal(t, 1, issuer.reached(), "a redirect is not followed")
}

// A proxy with no relay, as one of an earlier release, answers an entry's path as a tool it does not have.
func TestProxy_WithNoRelayAnswersAnEntryNotFound(t *testing.T) {
	g := newRig(t, nil, func(*toolproxy.Config) {})

	assert.Equal(t, http.StatusNotFound, g.relay(http.MethodPost, toolproxyapi.ControllerPath+"hub", "t", "{}").Code)
}

func TestProxy_GivesUpOnAnIssuerThatDoesNotAnswerOrIsNotTrusted(t *testing.T) {
	issuer := newRelayedIssuer(t)
	slow := relaying(t, issuer, func(cfg *toolproxy.Config) { cfg.HeaderTimeout = 200 * time.Millisecond })
	_, others := localhost(t)
	distrusting := relaying(t, issuer, func(cfg *toolproxy.Config) {
		cfg.Relay.Roots = func(context.Context) (*x509.CertPool, error) { return others, nil }
	})

	assert.Equal(t, http.StatusBadGateway, slow.relay(http.MethodPost, toolproxyapi.ControllerPath+"hub", "t", "hang").Code)
	reached := issuer.reached()
	assert.Equal(t, http.StatusBadGateway, distrusting.relay(http.MethodPost, toolproxyapi.ControllerPath+"hub", "t", "{}").Code)
	assert.Equal(t, reached, issuer.reached())
}
