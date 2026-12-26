package toolproxy_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"fmt"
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

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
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
	begins   int
	url      *url.URL
	roots    *x509.CertPool
}

func newRelayedIssuer(t *testing.T) *relayedIssuer {
	t.Helper()
	certificate, roots := localhost(t)
	issuer := &relayedIssuer{roots: roots}
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		issuer.mu.Lock()
		issuer.begins++
		issuer.mu.Unlock()
		body, err := io.ReadAll(r.Body)
		if err != nil {
			return
		}
		issuer.mu.Lock()
		issuer.requests, issuer.bodies = append(issuer.requests, r), append(issuer.bodies, string(body))
		issuer.mu.Unlock()
		if strings.Contains(string(body), "slow") {
			time.Sleep(time.Second)
		}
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

// began is how many calls arrived, whole or not.
func (i *relayedIssuer) began() int {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.begins
}

// reached is how many calls arrived whole.
func (i *relayedIssuer) reached() int {
	i.mu.Lock()
	defer i.mu.Unlock()
	return len(i.requests)
}

// issuersToken is a token of the form a relayed entry's issuer signs, which the proxy holds no key to check.
func issuersToken(t *testing.T) string {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.ES256, Key: key}, nil)
	require.NoError(t, err)
	token, err := jwt.Signed(signer).Claims(map[string]any{
		"aud": "garam-tool-proxy-token", "sub": "a-bot", "tool": "hub",
	}).Serialize()
	require.NoError(t, err)
	return token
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
	token := issuersToken(t)

	answer := g.relay(http.MethodPost, toolproxyapi.ControllerPath+"hub?bot=another", token, `{"id":1}`)

	assert.Equal(t, http.StatusAccepted, answer.Code)
	assert.Equal(t, "answered", answer.Body.String())
	assert.Empty(t, answer.Header().Get("Set-Cookie"))
	assert.Empty(t, answer.Header().Get("WWW-Authenticate"))
	require.Equal(t, 1, issuer.reached())
	got := issuer.requests[0]
	assert.Equal(t, toolproxyapi.ControllerPath+"hub", got.URL.RequestURI())
	assert.Equal(t, "Bearer "+token, got.Header.Get("Authorization"))
	assert.Equal(t, `{"id":1}`, issuer.bodies[0])
	assert.Empty(t, got.Header.Get("Cookie"))
	assert.Empty(t, got.Header.Get("X-Bot"))
}

func TestProxy_RelaysNothingButTheEntriesItsPlaceNamed(t *testing.T) {
	issuer := newRelayedIssuer(t)
	g := relaying(t, issuer)
	token := issuersToken(t)

	for _, path := range []string{
		toolproxyapi.ControllerPath, toolproxyapi.ControllerPath + "mail", toolproxyapi.ControllerPath + "hub/",
		toolproxyapi.ControllerPath + "hub/../x", toolproxyapi.ControllerPath + "%68ub",
		toolproxyapi.ControllerPath + "hub%2F..", toolproxyapi.ControllerPath + "./hub",
	} {
		assert.Equal(t, http.StatusNotFound, g.relay(http.MethodPost, path, token, "{}").Code, path)
	}
	assert.Equal(t, http.StatusMethodNotAllowed, g.relay(http.MethodPut, toolproxyapi.ControllerPath+"hub", token, "{}").Code)
	assert.Equal(t, http.StatusRequestEntityTooLarge, g.relay(http.MethodPost, toolproxyapi.ControllerPath+"hub", token,
		strings.Repeat("a", toolproxyapi.MaxRequestBody+1)).Code)
	own := g.token("github")
	assert.Equal(t, http.StatusForbidden, g.relay(http.MethodPost, toolproxyapi.ControllerPath+"hub", own, "{}").Code)
	assert.Zero(t, issuer.reached())

	assert.Equal(t, http.StatusBadGateway, g.relay(http.MethodPost, toolproxyapi.ControllerPath+"hub", token, "redirect").Code)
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
	token := issuersToken(t)
	distrusting := relaying(t, issuer, func(cfg *toolproxy.Config) {
		cfg.Relay.Roots = func(context.Context) (*x509.CertPool, error) { return others, nil }
	})

	assert.Equal(t, http.StatusBadGateway, slow.relay(http.MethodPost, toolproxyapi.ControllerPath+"hub", token, "hang").Code)
	reached := issuer.reached()
	assert.Equal(t, http.StatusBadGateway, distrusting.relay(http.MethodPost, toolproxyapi.ControllerPath+"hub", token, "{}").Code)
	assert.Equal(t, reached, issuer.reached())
}

// unreadBody fails the test that reads it.
type unreadBody struct{ t *testing.T }

func (b unreadBody) Read([]byte) (int, error) {
	b.t.Error("the body of a call with no tool token was read")
	return 0, io.EOF
}

func TestProxy_RefusesACallWithNoToolTokensFormBeforeItReadsTheBody(t *testing.T) {
	issuer := newRelayedIssuer(t)
	g := relaying(t, issuer)

	for _, token := range []string{"", "t", "a.b.c", strings.Repeat("a", 5000)} {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, toolproxyapi.ControllerPath+"hub", unreadBody{t})
		req.Header.Set("Authorization", "Bearer "+token)
		answer := httptest.NewRecorder()
		g.proxy.ToolSurface().ServeHTTP(answer, req)

		assert.Equal(t, http.StatusUnauthorized, answer.Code, token)
	}
	assert.Zero(t, issuer.reached())
}

// overConnection is g's tool surface on a connection of its own, and send a POST of the entry hub to it.
func overConnection(t *testing.T, g *rig) (send func(token string, body io.Reader) (int, string, error)) {
	t.Helper()
	server := httptest.NewServer(g.proxy.ToolSurface())
	t.Cleanup(server.Close)
	return func(token string, body io.Reader) (int, string, error) {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost,
			server.URL+toolproxyapi.ControllerPath+"hub", body)
		require.NoError(t, err)
		req.Header.Set("Authorization", "Bearer "+token)
		answer, err := server.Client().Do(req)
		if err != nil {
			return 0, "", err
		}
		defer func() { _ = answer.Body.Close() }()
		read, err := io.ReadAll(answer.Body)
		return answer.StatusCode, string(read), err
	}
}

func TestProxy_BoundsTheCallsRelayedAtOnceAndNoOtherCall(t *testing.T) {
	for name, bounds := range map[string][2]int{"of one address": {1, 8}, "of all": {8, 1}} {
		t.Run(name, func(t *testing.T) {
			issuer := newRelayedIssuer(t)
			g := relaying(t, issuer, func(cfg *toolproxy.Config) {
				cfg.Relay.PerSource, cfg.Relay.AtOnce, cfg.HeaderTimeout = bounds[0], bounds[1], 2*time.Second
			})
			send, token := overConnection(t, g), issuersToken(t)
			held := make(chan int)
			go func() {
				status, _, _ := send(token, strings.NewReader("hang"))
				held <- status
			}()
			require.Eventually(t, func() bool { return issuer.reached() == 1 }, time.Second, time.Millisecond)

			status, _, err := send(token, strings.NewReader("{}"))
			require.NoError(t, err)
			assert.Equal(t, http.StatusTooManyRequests, status)
			assert.Equal(t, 1, issuer.reached())
			assert.NotEqual(t, http.StatusTooManyRequests,
				g.relay(http.MethodPost, toolproxyapi.ToolsPath+"github", g.token("github"), "{}").Code)

			assert.Equal(t, http.StatusBadGateway, <-held)
			status, _, err = send(token, strings.NewReader("{}"))
			require.NoError(t, err)
			assert.Equal(t, http.StatusAccepted, status, "the slot is given back")
		})
	}
}

func TestProxy_PassesARelayedBodyOnAsItArrivesAndGivesUpOnOneThatStalls(t *testing.T) {
	issuer := newRelayedIssuer(t)
	g := relaying(t, issuer, func(cfg *toolproxy.Config) {
		cfg.Relay.BodyTimeout, cfg.Relay.AtOnce = 500*time.Millisecond, 1
	})
	token := issuersToken(t)
	server := httptest.NewServer(g.proxy.ToolSurface())
	t.Cleanup(server.Close)
	// A connection of its own, as a client of net/http waits for its body before it reads an answer.
	conn, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", server.Listener.Addr().String())
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	_, err = fmt.Fprintf(conn, "POST %shub HTTP/1.1\r\nHost: proxy\r\nAuthorization: Bearer %s\r\n"+
		"Content-Length: 100\r\n\r\n{\"id\":", toolproxyapi.ControllerPath, token)
	require.NoError(t, err)

	require.Eventually(t, func() bool { return issuer.began() == 1 }, 400*time.Millisecond, time.Millisecond,
		"the issuer had nothing of a body not yet whole")
	require.NoError(t, conn.SetReadDeadline(time.Now().Add(5*time.Second)))
	answer, err := io.ReadAll(conn)
	require.NoError(t, err, "a stalled body held its call past its time")
	assert.NotContains(t, string(answer), "202 Accepted")
	require.Eventually(t, func() bool {
		status, _, err := overConnection(t, g)(token, strings.NewReader("{}"))
		return err == nil && status == http.StatusAccepted
	}, time.Second, 10*time.Millisecond, "a stalled body kept its slot")
}

// The time a body has is the body's: an answer that takes longer still arrives.
func TestProxy_WaitsForAnAnswerPastTheTimeItGaveTheBody(t *testing.T) {
	issuer := newRelayedIssuer(t)
	g := relaying(t, issuer, func(cfg *toolproxy.Config) { cfg.Relay.BodyTimeout = 200 * time.Millisecond })

	status, _, err := overConnection(t, g)(issuersToken(t), strings.NewReader("slow"))

	require.NoError(t, err)
	assert.Equal(t, http.StatusAccepted, status)
}

func TestProxy_RefusesABodyAboveTheLimitThatStatesNoLength(t *testing.T) {
	issuer := newRelayedIssuer(t)
	g := relaying(t, issuer)

	status, _, err := overConnection(t, g)(issuersToken(t),
		io.MultiReader(strings.NewReader(strings.Repeat("a", toolproxyapi.MaxRequestBody+1))))

	require.NoError(t, err)
	assert.Equal(t, http.StatusRequestEntityTooLarge, status)
	assert.Zero(t, issuer.reached(), "the issuer was given the call whole")
}

// A call that may have been done is not said to have reached nobody, so a bot does not make it again.
func TestProxy_SaysACallItBeganToSendMayHaveBeenDone(t *testing.T) {
	issuer := newRelayedIssuer(t)
	token := issuersToken(t)
	g := relaying(t, issuer, func(cfg *toolproxy.Config) { cfg.HeaderTimeout = 200 * time.Millisecond })
	_, others := localhost(t)
	unsent := relaying(t, issuer, func(cfg *toolproxy.Config) {
		cfg.Relay.Roots = func(context.Context) (*x509.CertPool, error) { return others, nil }
	})
	path := toolproxyapi.ControllerPath + "hub"

	for _, body := range []string{"hang", "redirect"} {
		assert.Contains(t, g.relay(http.MethodPost, path, token, body).Body.String(), "do not make it again", body)
	}
	answer := unsent.relay(http.MethodPost, path, token, "{}")
	assert.Contains(t, answer.Body.String(), "could not be reached")
	assert.NotContains(t, answer.Body.String(), "do not make it again")
	assert.NotContains(t, g.relay(http.MethodGet, path, token, "hang").Body.String(), "do not make it again",
		"a GET does nothing")
}

// A call refused unread does not hold its connection for a body that never comes.
func TestProxy_EndsARefusedCallWhoseBodyNeverComes(t *testing.T) {
	g := relaying(t, newRelayedIssuer(t), func(cfg *toolproxy.Config) { cfg.Relay.BodyTimeout = 200 * time.Millisecond })
	server := httptest.NewServer(g.proxy.ToolSurface())
	t.Cleanup(server.Close)
	conn, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", server.Listener.Addr().String())
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	_, err = fmt.Fprintf(conn, "POST %shub HTTP/1.1\r\nHost: proxy\r\nContent-Length: 100\r\n\r\n",
		toolproxyapi.ControllerPath)
	require.NoError(t, err)

	require.NoError(t, conn.SetReadDeadline(time.Now().Add(5*time.Second)))
	answer, err := io.ReadAll(conn)
	require.NoError(t, err, "the refused call's connection was held")
	assert.Contains(t, string(answer), "401 Unauthorized")
}
