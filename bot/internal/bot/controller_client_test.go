package bot_test

import (
	"crypto"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/api/agent/v1alpha1/agentfake"
	"github.com/garamsh/garam/bot/internal/bot"
)

// The requests are checked against a fake of garam's machine listener, whose origin is not the address
// dialled, as behind a proxy.

const (
	botGRN      = "grn:acme/iam/bot/decl-1"
	garamOrigin = "https://machine.garam.test"
	botToken    = "bot-token-0123456789abcdef0123456789"
)

// garam is the fake machine listener.
type garam struct {
	t        *testing.T
	server   *httptest.Server
	rootFile string
	identity *identity

	mu sync.Mutex
	// redirected are the Authorization headers of the requests a redirect brought to /elsewhere.
	redirected []string
	// chat is the bot's chat, as pollBotChat and replyBotChat serve it.
	chat chatFake
}

// hangUp is a scripted answer that closes the connection with none.
const hangUp = -1

func startGaram(t *testing.T) *garam {
	t.Helper()
	g := &garam{t: t}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /bots/{bot}/chat", g.chatPoll)
	mux.HandleFunc("POST /bots/{bot}/chat/turns/{turn}/reply", g.chatReply)
	mux.HandleFunc("POST /bots/{bot}/chat/turns/{turn}/begin", g.chatBegin)
	mux.HandleFunc("GET /bots/{bot}/chat/turns/{turn}/watch", g.chatWatch)
	mux.HandleFunc("GET /bots/{bot}/chat/forgets", g.chatForgets)
	mux.HandleFunc("DELETE /bots/{bot}/chat/forgets/{conversation}", g.chatForgotten)
	mux.HandleFunc("/elsewhere", func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		g.redirected = append(g.redirected, r.Header.Get("Authorization"))
		g.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	})
	g.server = httptest.NewTLSServer(mux)
	t.Cleanup(g.server.Close)
	g.rootFile = filepath.Join(t.TempDir(), "garam.crt")
	require.NoError(t, os.WriteFile(g.rootFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: g.server.Certificate().Raw}), 0o600))
	return g
}

// authorized checks the request as pollBotChat does: the token under DPoP, and its proof signed by
// the key it is bound to, for this method at this route's URL at garam's origin, with the token's hash.
func (g *garam) authorized(r *http.Request) bool {
	if r.Header.Get("Authorization") != "DPoP "+botToken {
		return false
	}
	proof, err := jose.ParseSignedCompact(r.Header.Get("DPoP"), []jose.SignatureAlgorithm{jose.ES256})
	if err != nil || len(proof.Signatures) != 1 {
		return false
	}
	header := proof.Signatures[0].Protected
	if header.ExtraHeaders[jose.HeaderType] != "dpop+jwt" || header.JSONWebKey == nil {
		return false
	}
	thumbprint, err := header.JSONWebKey.Thumbprint(crypto.SHA256)
	if err != nil || base64.RawURLEncoding.EncodeToString(thumbprint) != g.identity.thumbprint {
		return false
	}
	payload, err := proof.Verify(header.JSONWebKey)
	if err != nil {
		return false
	}
	var claims struct {
		HTM, HTU, ATH, JTI string
		IAT                int64
	}
	if json.Unmarshal(payload, &claims) != nil {
		return false
	}
	digest := sha256.Sum256([]byte(botToken))
	return claims.HTM == r.Method && claims.HTU == garamOrigin+r.URL.EscapedPath() && claims.JTI != "" &&
		claims.ATH == base64.RawURLEncoding.EncodeToString(digest[:]) && claims.IAT > 0
}

// identity is the bot's garam identity: the token garam takes, and proofs signed by the process's key
// through TokenSource.Proof.
type identity struct {
	source     *bot.TokenSource
	thumbprint string

	mu       sync.Mutex
	value    string
	refused  []string
	obtained chan struct{}
}

func newIdentity(t *testing.T) *identity {
	t.Helper()
	key, err := bot.NewKey()
	require.NoError(t, err)
	source, err := bot.NewTokenSource("https://connector.test", "/ca.crt", "/credential", key, time.Now, nil)
	require.NoError(t, err)
	thumbprint, err := (&jose.JSONWebKey{Key: key.Public()}).Thumbprint(crypto.SHA256)
	require.NoError(t, err)
	return &identity{source: source, thumbprint: base64.RawURLEncoding.EncodeToString(thumbprint), value: botToken, obtained: make(chan struct{})}
}

func (i *identity) token() string {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.value
}

func (i *identity) Token() string { return i.token() }

func (i *identity) Obtained() <-chan struct{} {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.obtained
}

// hold has the identity hold token from now on, none where it is empty.
func (i *identity) hold(token string) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.value = token
	if token != "" {
		close(i.obtained)
		i.obtained = make(chan struct{})
	}
}

func (i *identity) Refused(token string) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.refused = append(i.refused, token)
}

func (i *identity) Proof(method, url, token string) (string, error) {
	return i.source.Proof(method, url, token)
}

func (i *identity) refusals() []string {
	i.mu.Lock()
	defer i.mu.Unlock()
	return append([]string(nil), i.refused...)
}

func TestChatSource_ContinuesTheTraceGaramStoredTheTurnUnderInItsTask(t *testing.T) {
	g := startGaram(t)
	recorder := tracetest.NewSpanRecorder()
	driver, err := bot.NewDriver(bot.DriverConfig{
		Bot: driverBot(agentfake.Harness), Place: startAdapter(t), Messages: chatBot(t, g, &logs{}), Sleep: (&sleeps{}).sleep,
		TracerProvider: sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder)),
	})
	require.NoError(t, err)
	runUntilCleanup(t, driver)

	const traceID, parentID = "4bf92f3577b34da6a3ce929d0e0e4736", "00f067aa0ba902b7"
	g.chatPost(turn{id: "turn-1", sender: person, body: "write the release notes", traceparent: "00-" + traceID + "-" + parentID + "-01"},
		turn{id: "turn-2", sender: person, body: "and the patch notes"})
	require.Eventually(t, func() bool { return len(recorder.Ended()) == 2 }, 10*time.Second, time.Millisecond)

	spans := recorder.Ended()
	carried, own := spans[0], spans[1]
	assert.Equal(t, traceID, carried.SpanContext().TraceID().String(), "the task is not in the trace garam carried")
	assert.Equal(t, parentID, carried.Parent().SpanID().String(), "the task is no child of the request garam stored its turn under")
	assert.True(t, carried.Parent().IsRemote())
	assert.False(t, own.Parent().IsValid(), "a turn garam carried no trace for continues one")
	assert.NotEqual(t, traceID, own.SpanContext().TraceID().String())
	for _, span := range spans {
		assert.Equal(t, "bot task", span.Name())
		attributes := map[string]string{}
		for _, attr := range span.Attributes() {
			attributes[string(attr.Key)] = attr.Value.String()
		}
		assert.Equal(t, string(agent.OutcomeCompleted), attributes["garam.task.outcome"])
		for _, value := range attributes {
			assert.NotContains(t, value, "notes", "a span carries what the turn says")
		}
	}
}

func TestChatSource_WaitsAsGaramAsksAndPollsWithoutACursorHandedOutAgain(t *testing.T) {
	g := startGaram(t)
	chat := chatBot(t, g, &logs{})
	g.chatPost(turn{id: "one", sender: person, body: "a message"})
	m, err := chat.Next(t.Context())
	require.NoError(t, err)
	require.NoError(t, chat.Done(t.Context(), m, agent.OutcomeCompleted))

	g.script(http.StatusTooManyRequests, http.StatusServiceUnavailable, http.StatusConflict)
	_, err = chat.Next(t.Context())
	var later *bot.RetryLater
	require.ErrorAs(t, err, &later)
	assert.Equal(t, 7*time.Second, later.After, "429's Retry-After")
	_, err = chat.Next(t.Context())
	require.Error(t, err, "503 is a failure the driver waits on")
	assert.NotErrorAs(t, err, &later)
	assert.NotContains(t, err.Error(), "a scripted refusal", "garam's message reaches the error")
	acked, _ := g.chatRecord()
	assert.Empty(t, acked, "control: the scripted answers acknowledged nothing")
	// The poll with no cursor is handed what was handed and not acknowledged, again.
	m, err = chat.Next(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "one", m.ID)
	assert.Equal(t, []string{"", "chat-cursor-one", "chat-cursor-one", "chat-cursor-one", ""}, g.polledWith(),
		"429 and 503 poll again with the same cursor, and 409 with none")
}

func TestControllerClient_FollowsNoRedirectWithItsToken(t *testing.T) {
	g := startGaram(t)
	chat := chatBot(t, g, &logs{})
	g.script(http.StatusTemporaryRedirect)

	_, err := chat.Next(t.Context())
	require.Error(t, err, "a redirect is a refusal")
	assert.Contains(t, err.Error(), "307")
	g.mu.Lock()
	defer g.mu.Unlock()
	assert.Empty(t, g.redirected, "the poll and its token were sent where the redirect pointed")
}

func TestControllerClient_TellsItsIdentityOfARefusedTokenAndSendsNothingWithNone(t *testing.T) {
	g := startGaram(t)
	chat := chatBot(t, g, &logs{})
	setToken := func(value string) {
		g.identity.mu.Lock()
		defer g.identity.mu.Unlock()
		g.identity.value = value
	}

	setToken("a-token-garam-refuses")
	_, err := chat.Next(t.Context())
	require.Error(t, err)
	assert.Equal(t, []string{"a-token-garam-refuses"}, g.identity.refusals(), "the refused token is not reported")

	// Control: a token garam takes is not reported.
	setToken(botToken)
	g.chatPost(turn{id: "one", sender: person, body: "a message"})
	_, err = chat.Next(t.Context())
	require.NoError(t, err)
	assert.Len(t, g.identity.refusals(), 1)

	setToken("")
	polls := len(g.polledWith())
	_, err = chat.Next(t.Context())
	require.Error(t, err, "a poll with no token held")
	assert.Len(t, g.polledWith(), polls, "a poll was sent with no token")
}

func TestControllerClient_NamesNoCursorInAFailedPoll(t *testing.T) {
	g := startGaram(t)
	chat := chatBot(t, g, &logs{})
	g.chatPost(turn{id: "one", sender: person, body: "a message"})
	m, err := chat.Next(t.Context())
	require.NoError(t, err)
	require.NoError(t, chat.Done(t.Context(), m, agent.OutcomeCompleted))
	g.script(hangUp)

	_, err = chat.Next(t.Context())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "reach the chat", "control: the poll failed")
	assert.NotContains(t, err.Error(), "chat-cursor-one", "the cursor reaches the error")
	cursors := g.polledWith()
	assert.Equal(t, "chat-cursor-one", cursors[len(cursors)-1], "control: the failed poll carried the cursor")
}

func TestControllerClient_ReachesGaramThroughTheProxyTheEnvironmentNames(t *testing.T) {
	g := startGaram(t)
	var mu sync.Mutex
	var tunnelled []string
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodConnect {
			http.Error(w, "CONNECT alone", http.StatusMethodNotAllowed)
			return
		}
		mu.Lock()
		tunnelled = append(tunnelled, r.Host)
		mu.Unlock()
		upstream, err := net.Dial("tcp", g.server.Listener.Addr().String())
		require.NoError(t, err)
		client, _, err := w.(http.Hijacker).Hijack()
		require.NoError(t, err)
		// Answered after the hijack: before it, the server's own read of the connection can take the
		// first byte of the TLS handshake the answer invites.
		_, err = io.WriteString(client, "HTTP/1.1 200 Connection established\r\n\r\n")
		require.NoError(t, err)
		go func() { _, _ = io.Copy(upstream, client); _ = upstream.Close() }()
		go func() { _, _ = io.Copy(client, upstream); _ = client.Close() }()
	}))
	t.Cleanup(proxy.Close)
	t.Setenv("HTTPS_PROXY", proxy.URL)
	t.Setenv("NO_PROXY", "")
	// example.com is a name garam's test certificate holds, and one this host does not reach garam at.
	_, port, err := net.SplitHostPort(g.server.Listener.Addr().String())
	require.NoError(t, err)
	g.identity = newIdentity(t)
	controller, err := bot.NewControllerClient(bot.ControllerConfig{
		URL: "https://example.com:" + port, Origin: garamOrigin, RootFile: g.rootFile, Address: botGRN,
		Identity: g.identity,
	})
	require.NoError(t, err)

	g.chatPost(turn{id: "one", sender: person, body: "a message"})
	m, err := bot.NewChatSource(controller).Next(t.Context())
	require.NoError(t, err)
	assert.NotNil(t, m.Content)
	mu.Lock()
	defer mu.Unlock()
	assert.Contains(t, tunnelled, "example.com:"+port, "the poll did not go through the proxy")
}

func TestNewControllerClient_RefusesAnOriginOfAnotherSpelling(t *testing.T) {
	config := func(origin string) bot.ControllerConfig {
		return bot.ControllerConfig{
			URL: "https://garam.test", Origin: origin, RootFile: "root.crt", Address: botGRN, Identity: newIdentity(t),
		}
	}
	for _, origin := range []string{garamOrigin, "https://machine.garam.test:8443"} {
		_, err := bot.NewControllerClient(config(origin))
		assert.NoError(t, err, "control: %s is refused", origin)
	}
	for _, origin := range []string{
		"https://machine.garam.test/", "https://Machine.garam.test", "http://machine.garam.test",
		"https://machine.garam.test:", "https://machine.garam.test/path", "HTTPS://machine.garam.test",
		"https://user@machine.garam.test", "https://machine.garam.test?q",
	} {
		_, err := bot.NewControllerClient(config(origin))
		assert.Error(t, err, "%s is taken", origin)
	}
}

func TestControllerClient_ReadsNoAnswerLargerThanAMessageTakes(t *testing.T) {
	g := startGaram(t)
	chat := chatBot(t, g, &logs{})
	g.chatPost(turn{id: "large", sender: person, body: strings.Repeat("x", 5*bot.MaxMessage)})
	_, err := chat.Next(t.Context())
	require.Error(t, err, "an answer past the bound is read whole")

	// The large turn is withdrawn, so the next poll hands out the next.
	g.chatPost(turn{id: "one", sender: person, body: strings.Repeat("x", bot.MaxMessage)})
	g.mu.Lock()
	g.chat.out = nil
	g.mu.Unlock()
	m, err := chat.Next(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "one", m.ID, "control: a message of MaxMessage is read")
}
