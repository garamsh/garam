package tokenbroker_test

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/garamsh/sluice/tokenapi/tokenv1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	connection "github.com/garamsh/garam/bot/api/cluster-connection/v1alpha1"
	"github.com/garamsh/garam/bot/operator/internal/tokenbroker"
)

const (
	// githubConnection is an app connection, declarationID and botUID the Bot the Sandbox runs.
	githubConnection = "github"
	declarationID    = "b-1"
	botUID           = "mira-uid"
	botName          = "mira"
	// authorization is the header name the tests name.
	authorization = "Authorization"
	// gatewayToken is the gateway's projected ServiceAccount token, and gatewayUser whom it authenticates.
	gatewayToken = "gateway-sa-token"
	gatewayUser  = "system:serviceaccount:egress-gateway:sluice"
	// gatewayPod is the gateway's Pod, by its uid.
	gatewayPod = "gateway-pod-uid"
	// gatewayNode is the node that Pod is on.
	gatewayNode = "node-1"
	// otherToken is another ServiceAccount's.
	otherToken = "other-token"
	// recordToken is the record's own token garam is asked under.
	recordToken = "record-token"
	// accessToken is the token garam issues, which no log may hold.
	accessToken = "gho_issued-access-token-0123456789"
	sandboxUID  = "sandbox-uid-1"
	principal   = "grn:acme/iam/bot/b-1"
	// host is where the token goes, sandboxNamespace the agent-sandbox place's namespace, and botNamespace
	// the Bot's.
	host             = "api.github.com"
	sandboxNamespace = "garam-sandboxes"
	botNamespace     = "team-a"
)

// reviewer stands for the API server's TokenReview: tokens are the callers each token authenticates for
// the broker's audience.
type reviewer struct {
	mu     sync.Mutex
	tokens map[string]tokenbroker.Caller
	err    error
}

func (r *reviewer) Review(_ context.Context, token, audience string) (tokenbroker.Caller, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.err != nil {
		return tokenbroker.Caller{}, false, r.err
	}
	caller, ok := r.tokens[token]
	return caller, ok && audience == tokenbroker.DefaultAudience, nil
}

// forget has token authenticate no one.
func (r *reviewer) forget(token string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.tokens, token)
}

// garam stands for garam's interface 4: it records each request and answers what answer says.
type garam struct {
	mu       sync.Mutex
	requests []connection.ConnectionTokenRequest
	answer   func(w http.ResponseWriter)
}

func (g *garam) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != connection.ConnectionTokenPath || r.Header.Get(authorization) != "Bearer "+recordToken {
		http.Error(w, `{"error":"unauthorized","message":"no"}`, http.StatusUnauthorized)
		return
	}
	var q connection.ConnectionTokenRequest
	if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
		http.Error(w, `{"error":"invalid_request","message":"no"}`, http.StatusBadRequest)
		return
	}
	g.mu.Lock()
	g.requests = append(g.requests, q)
	answer := g.answer
	g.mu.Unlock()
	answer(w)
}

func (g *garam) asked() []connection.ConnectionTokenRequest {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]connection.ConnectionTokenRequest(nil), g.requests...)
}

func (g *garam) set(answer func(w http.ResponseWriter)) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.answer = answer
}

func issued(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(connection.ConnectionToken{
		AccessToken: accessToken, ExpiresAt: time.Now().Add(time.Hour), Hosts: []string{host},
		Header: connection.ConnectionTokenHeader{Name: authorization, Scheme: bearerScheme},
	})
}

func refused(statusCode int, code string) func(w http.ResponseWriter) {
	return func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(statusCode)
		// A message holding the token stands for an answer whose text no log may carry.
		_, _ = io.WriteString(w, `{"error":"`+code+`","message":"`+accessToken+`"}`)
	}
}

// bearer carries the record's token, as the connector's client to garam does.
type bearer struct{ base http.RoundTripper }

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set(authorization, "Bearer "+recordToken)
	return b.base.RoundTrip(r)
}

type harness struct {
	garam   *garam
	broker  *tokenbroker.Broker
	server  *httptest.Server
	client  tokenv1.TokenBrokerClient
	log     *bytes.Buffer
	logMu   *sync.Mutex
	reviews *reviewer
}

// lockedWriter is a log a server writes while a test reads it.
type lockedWriter struct {
	mu  *sync.Mutex
	buf *bytes.Buffer
}

func (w lockedWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.Write(p)
}

func (h *harness) logged() string {
	h.logMu.Lock()
	defer h.logMu.Unlock()
	return h.log.String()
}

// newHarness is a broker whose release made the Sandbox garam-sandboxes/ws of uid sandboxUID for the
// Bot team-a/mira, which this record applied from the declaration b-1, served over TLS and HTTP/2 as
// the connector serves it, with garam behind it.
func newHarness(t *testing.T, options ...func(*tokenbroker.Config)) *harness {
	t.Helper()
	g := &garam{answer: issued}
	garamServer := httptest.NewTLSServer(g)
	t.Cleanup(garamServer.Close)
	garamClient := garamServer.Client()
	garamClient.Transport = bearer{base: garamClient.Transport}

	h := &harness{garam: g, log: &bytes.Buffer{}, logMu: &sync.Mutex{},
		reviews: &reviewer{tokens: map[string]tokenbroker.Caller{gatewayToken: {User: gatewayUser, Pod: gatewayPod, Node: gatewayNode},
			otherToken: {User: "system:serviceaccount:team-a:default", Pod: "other-pod-uid"}}}}
	config := tokenbroker.Config{
		Senders: []string{"egress-gateway/sluice"},
		Reviews: h.reviews,
		Workspace: func(_ context.Context, namespace, name string) (tokenbroker.Workspace, bool, error) {
			if namespace != sandboxNamespace || name != "ws" {
				return tokenbroker.Workspace{}, false, nil
			}
			return tokenbroker.Workspace{UID: sandboxUID, BotNamespace: botNamespace, BotName: botName, BotUID: botUID}, true, nil
		},
		Bot: func(namespace, name string) (tokenbroker.Bot, bool) {
			if namespace == botNamespace && name == botName {
				return tokenbroker.Bot{DeclarationID: declarationID, GRN: principal, UID: botUID}, true
			}
			return tokenbroker.Bot{}, false
		},
		Garam: tokenbroker.HTTPGaram{BaseURL: garamServer.URL, Client: garamClient},
		Log:   slog.New(slog.NewJSONHandler(lockedWriter{mu: h.logMu, buf: h.log}, &slog.HandlerOptions{Level: slog.LevelDebug})),
	}
	for _, option := range options {
		option(&config)
	}
	h.broker = tokenbroker.New(config)
	h.server = httptest.NewUnstartedServer(h.broker)
	h.server.EnableHTTP2 = true
	h.server.StartTLS()
	t.Cleanup(h.server.Close)
	t.Cleanup(h.broker.Close)
	h.client = h.dial(t)
	return h
}

// tls trusts the broker's certificate.
func (h *harness) tls() *tls.Config {
	roots := x509.NewCertPool()
	roots.AddCert(h.server.Certificate())
	return &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS13}
}

// dial is a client of the broker on a connection of its own.
func (h *harness) dial(t *testing.T) tokenv1.TokenBrokerClient {
	t.Helper()
	conn, err := grpc.NewClient("passthrough:///"+h.server.Listener.Addr().String(),
		grpc.WithTransportCredentials(credentials.NewTLS(h.tls())))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	return tokenv1.NewTokenBrokerClient(conn)
}

// request is the gateway's request for github, for the Sandbox garam-sandboxes/ws.
func request() *tokenv1.IssueTokenRequest {
	return &tokenv1.IssueTokenRequest{
		Connection: githubConnection, Principal: principal,
		Workspace: &tokenv1.Workspace{Sandbox: &tokenv1.Sandbox{Namespace: sandboxNamespace, Name: "ws", Uid: sandboxUID}},
	}
}

// issue calls the broker as the gateway does, with token in the authorization metadata where it is set.
func (h *harness) issue(t *testing.T, token string, req *tokenv1.IssueTokenRequest) (*tokenv1.IssueTokenResponse, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if token != "" {
		ctx = metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+token)
	}
	return h.client.IssueToken(ctx, req)
}

func TestIssueToken_TheGatewaysRequestReachesGaramAndItsTokenComesBack(t *testing.T) {
	h := newHarness(t)

	got, err := h.issue(t, gatewayToken, request())

	require.NoError(t, err)
	assert.Equal(t, accessToken, got.GetAccessToken())
	assert.True(t, got.GetExpiresAt().AsTime().After(time.Now()))
	assert.Equal(t, []string{host}, got.GetHosts())
	assert.Equal(t, authorization, got.GetHeader().GetName())
	assert.Equal(t, bearerScheme, got.GetHeader().GetScheme())
	asked := h.garam.asked()
	require.Len(t, asked, 1)
	assert.Equal(t, connection.ConnectionTokenRequest{
		Connection: githubConnection, Bot: declarationID, Principal: principal,
		Sandbox: connection.Sandbox{Namespace: sandboxNamespace, Name: "ws", UID: sandboxUID},
	}, asked[0], "the Bot is the connector's own naming; the principal goes as the gateway sent it")
	assert.NotContains(t, h.logged(), accessToken, "CTOK-5: no token in the log")
	assert.Contains(t, h.logged(), "a token is issued", "control: the log is read")
}

func TestIssueToken_RefusesACallerThatIsNotTheGatewaysServiceAccount(t *testing.T) {
	for name, token := range map[string]string{
		"no token":                       "",
		"a token the API server refuses": "forged-token",
		"another ServiceAccount's token": otherToken,
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)

			_, err := h.issue(t, token, request())

			assert.Equal(t, codes.Unauthenticated, status.Code(err), err)
			assert.Empty(t, h.garam.asked(), "garam is asked nothing")
			if token != "" {
				assert.NotContains(t, h.logged(), token, "the caller's token is not logged")
			}
		})
	}
	t.Run("a review that fails", func(t *testing.T) {
		h := newHarness(t)
		h.reviews.err = errors.New("the API server is down")
		_, err := h.issue(t, gatewayToken, request())
		assert.Equal(t, codes.Unauthenticated, status.Code(err), err)
		assert.Empty(t, h.garam.asked())
	})
}

func TestIssueToken_AWorkspaceThisReleaseDidNotMakeForABotItAppliedIsRefusedWithoutAsking(t *testing.T) {
	for name, change := range map[string]func(*tokenv1.IssueTokenRequest){
		"a Sandbox it does not hold":     func(r *tokenv1.IssueTokenRequest) { r.Workspace.Sandbox.Name = "other" },
		"a Sandbox of another uid":       func(r *tokenv1.IssueTokenRequest) { r.Workspace.Sandbox.Uid = "replaced" },
		"a Sandbox in another namespace": func(r *tokenv1.IssueTokenRequest) { r.Workspace.Sandbox.Namespace = botNamespace },
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			req := request()
			change(req)

			_, err := h.issue(t, gatewayToken, req)

			assert.Equal(t, codes.PermissionDenied, status.Code(err), err)
			assert.Empty(t, h.garam.asked())
		})
	}
	t.Run("no Sandbox, as a PC's gateway asks", func(t *testing.T) {
		h := newHarness(t)
		req := request()
		req.Workspace = nil
		_, err := h.issue(t, gatewayToken, req)
		assert.Equal(t, codes.InvalidArgument, status.Code(err), err)
		assert.Empty(t, h.garam.asked())
	})
	t.Run("no principal", func(t *testing.T) {
		h := newHarness(t)
		req := request()
		req.Principal = ""
		_, err := h.issue(t, gatewayToken, req)
		assert.Equal(t, codes.InvalidArgument, status.Code(err), err)
		assert.Empty(t, h.garam.asked())
	})
}

func TestIssueToken_GaramsRefusalIsAnsweredByItsGRPCCode(t *testing.T) {
	for name, test := range map[string]struct {
		answer func(w http.ResponseWriter)
		code   codes.Code
	}{
		"403": {refused(http.StatusForbidden, connection.CodeConnectionNotAllowed), codes.PermissionDenied},
		"404": {refused(http.StatusNotFound, connection.CodeConnectionNotFound), codes.NotFound},
		"409": {refused(http.StatusConflict, connection.CodeConnectionUnusable), codes.FailedPrecondition},
		"503": {refused(http.StatusServiceUnavailable, "internal"), codes.Unavailable},
		"429": {refused(http.StatusTooManyRequests, "throttled"), codes.Unavailable},
		"a token CTOK-4 refuses": {func(w http.ResponseWriter) {
			_ = json.NewEncoder(w).Encode(connection.ConnectionToken{AccessToken: accessToken, ExpiresAt: time.Now().Add(-time.Minute),
				Hosts: []string{host}, Header: connection.ConnectionTokenHeader{Name: authorization}})
		}, codes.Unavailable},
		"an answer that does not read": {func(w http.ResponseWriter) { _, _ = io.WriteString(w, "{") }, codes.Unavailable},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			h.garam.set(test.answer)

			got, err := h.issue(t, gatewayToken, request())

			assert.Equal(t, test.code, status.Code(err), err)
			assert.Nil(t, got)
			assert.NotContains(t, err.Error(), accessToken, "garam's message does not reach the gateway")
			assert.NotContains(t, h.logged(), accessToken, "CTOK-5: no token in the log")
			assert.Len(t, h.garam.asked(), 1, "asked once, and not again (CTOK-6)")
		})
	}
}

func TestIssueToken_NoAnswerFromGaramIsUnavailable(t *testing.T) {
	h := newHarness(t)
	h.garam.set(func(w http.ResponseWriter) {
		hijacker, ok := w.(http.Hijacker)
		require.True(t, ok)
		conn, _, err := hijacker.Hijack()
		require.NoError(t, err)
		_ = conn.Close()
	})

	_, err := h.issue(t, gatewayToken, request())

	assert.Equal(t, codes.Unavailable, status.Code(err), err)
	assert.True(t, strings.Contains(h.logged(), "garam issued no token"))
}
