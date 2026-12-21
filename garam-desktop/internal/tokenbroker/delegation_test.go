package tokenbroker_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/garamsh/sluice/tokenapi/tokenv1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	connection "github.com/garamsh/garam/bot/api/cluster-connection/v1alpha1"
	"github.com/garamsh/garam/bot/api/egresssocket"
	"github.com/garamsh/garam/garam-desktop/internal/tokenbroker"
)

const owner = "grn:root/iam/user/ada"

// gatewayKey is the proof key a gateway makes for one token: its public
// half as the JWK it sends, and the thumbprint garam binds the token to.
func gatewayKey(t *testing.T) (jwk, jkt string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	enc := base64.RawURLEncoding.EncodeToString
	raw, err := json.Marshal(map[string]string{"kty": "EC", "crv": "P-256",
		"x": enc(key.X.FillBytes(make([]byte, 32))), "y": enc(key.Y.FillBytes(make([]byte, 32)))})
	require.NoError(t, err)
	parsed, err := connection.ParseProofKey(raw)
	require.NoError(t, err)
	return string(raw), parsed.Thumbprint()
}

// delegated is garam's token as a JWT of claims, which the broker reads
// without checking its signature.
func delegated(claims map[string]any) string {
	enc := base64.RawURLEncoding.EncodeToString
	payload, _ := json.Marshal(claims)
	return enc([]byte(`{"alg":"RS256","typ":"JWT"}`)) + "." + enc(payload) + "." + enc([]byte("signature"))
}

// exchange is one exchange the delegator was asked for.
type exchange struct {
	Bot, JWK, Audience string
	Scope              []string
}

// delegator answers each exchange with a token of owner's that acts for
// the bot and is bound to the key asked, which tamper alters, and fails
// with err where set.
type delegator struct {
	mu     sync.Mutex
	asked  []exchange
	err    error
	tamper func(claims map[string]any, d *tokenbroker.Delegated)
}

func (d *delegator) Exchange(_ context.Context, bot string, jwk json.RawMessage, audience string, scope []string) (tokenbroker.Delegated, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.asked = append(d.asked, exchange{Bot: bot, JWK: string(jwk), Audience: audience, Scope: scope})
	if d.err != nil {
		return tokenbroker.Delegated{}, d.err
	}
	parsed, err := connection.ParseProofKey(jwk)
	if err != nil {
		return tokenbroker.Delegated{}, err
	}
	claims := map[string]any{"sub": owner, "act": map[string]any{"sub": bot}, "cnf": map[string]any{"jkt": parsed.Thumbprint()},
		"exp": now.Add(10 * time.Minute).Unix(), "scope": strings.Join(scope, " ")}
	out := tokenbroker.Delegated{TokenType: "DPoP", ExpiresIn: 10 * time.Minute}
	if d.tamper != nil {
		d.tamper(claims, &out)
	}
	if out.AccessToken == "" {
		out.AccessToken = delegated(claims)
	}
	return out, nil
}

var service = tokenbroker.Service{Audience: "codehub", Scope: []string{"document.read", "document.write"},
	Hosts: []string{"api.garam.example"}, Header: tokenbroker.Header{Name: "Authorization", Scheme: "DPoP"}}

func withService(d *delegator) func(*tokenbroker.Config) {
	return func(c *tokenbroker.Config) {
		c.Services = map[string]tokenbroker.Service{"garam": service}
		c.Delegation = d
	}
}

func askWithKey(connection, name, uid, jwk string) *tokenv1.IssueTokenRequest {
	r := ask(connection, tokenbroker.Namespace, name, uid)
	r.ProofJwk = jwk
	return r
}

func TestIssueToken_ExchangesForTheBotsTokenBoundToTheGatewaysKeyAndNeverReadsItsCredential(t *testing.T) {
	for name, tc := range map[string]struct{ sandbox, uid, bot string }{
		"a registered bot": {egresssocket.ID("ann"), "REG1", annGRN},
		"a personal bot":   {egresssocket.ID("pat"), patGRN, patGRN},
	} {
		d := &delegator{}
		g := newGaram()
		client, _, logs := serving(t, workspaces{}, g, withService(d))
		jwk, jkt := gatewayKey(t)

		resp, err := client.IssueToken(t.Context(), askWithKey("garam", tc.sandbox, tc.uid, jwk))

		require.NoError(t, err, name)
		assert.Equal(t, []exchange{{Bot: tc.bot, JWK: jwk, Audience: "codehub", Scope: service.Scope}}, d.asked, name)
		assert.Equal(t, "DPoP", resp.GetTokenType(), name)
		assert.Equal(t, now.Add(10*time.Minute), resp.GetExpiresAt().AsTime(), name)
		assert.Equal(t, []string{"api.garam.example"}, resp.GetHosts(), name)
		assert.Equal(t, "Authorization", resp.GetHeader().GetName(), name)
		assert.Equal(t, "DPoP", resp.GetHeader().GetScheme(), name)
		assert.Equal(t, "bot "+tc.bot+"; owner "+owner, resp.GetUserAgentComment(), name)
		assert.Contains(t, resp.GetAccessToken(), ".", name)
		assert.Empty(t, g.asked, "garam is not asked with the bot's own credential: "+name)
		assert.NotContains(t, logs.String(), resp.GetAccessToken(), name)
		assert.NotContains(t, logs.String(), "bot-credential", name)
		assert.Equal(t, jkt, boundTo(t, resp.GetAccessToken()), name)
	}
}

// boundTo is the cnf.jkt of a token made by delegated.
func boundTo(t *testing.T, token string) string {
	t.Helper()
	parts := strings.Split(token, ".")
	require.Len(t, parts, 3)
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	require.NoError(t, err)
	var claims struct {
		CNF struct {
			JKT string `json:"jkt"`
		} `json:"cnf"`
	}
	require.NoError(t, json.Unmarshal(payload, &claims))
	return claims.CNF.JKT
}

func TestIssueToken_TakesEachNewKeyOfTheSameBotAtAnyTime(t *testing.T) {
	d := &delegator{}
	client, _, _ := serving(t, workspaces{}, newGaram(), withService(d))
	var keys []string

	for range 3 {
		// Each request is a gateway that started again and made its key anew.
		jwk, jkt := gatewayKey(t)
		resp, err := client.IssueToken(t.Context(), askWithKey("garam", egresssocket.ID("ann"), "REG1", jwk))
		require.NoError(t, err)
		assert.Equal(t, jkt, boundTo(t, resp.GetAccessToken()), "the token follows the key of its request")
		assert.NotContains(t, keys, jwk)
		keys = append(keys, jwk)
	}
	require.Len(t, d.asked, 3)
	for i, e := range d.asked {
		assert.Equal(t, keys[i], e.JWK)
		assert.Equal(t, annGRN, e.Bot, "the bot stays the same under every key")
	}
}

func TestIssueToken_RefusesAnExchangeAnswerThatIsNotWhatWasAskedForAndSendsNoToken(t *testing.T) {
	for name, tamper := range map[string]func(map[string]any, *tokenbroker.Delegated){
		"a token that lives over 600 seconds": func(_ map[string]any, d *tokenbroker.Delegated) { d.ExpiresIn = 601 * time.Second },
		"a token that lives no time":          func(_ map[string]any, d *tokenbroker.Delegated) { d.ExpiresIn = 0 },
		"a Bearer token":                      func(_ map[string]any, d *tokenbroker.Delegated) { d.TokenType = "Bearer" },
		"a token type that is empty":          func(_ map[string]any, d *tokenbroker.Delegated) { d.TokenType = "" },
		"a token bound to another key": func(c map[string]any, _ *tokenbroker.Delegated) {
			c["cnf"] = map[string]any{"jkt": "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"}
		},
		"a token that is bound to no key": func(c map[string]any, _ *tokenbroker.Delegated) { delete(c, "cnf") },
		"a token that acts for another bot": func(c map[string]any, _ *tokenbroker.Delegated) {
			c["act"] = map[string]any{"sub": "grn:acme/iam/bot/bea"}
		},
		"a token that acts for no bot": func(c map[string]any, _ *tokenbroker.Delegated) { delete(c, "act") },
		"a token that names no owner":  func(c map[string]any, _ *tokenbroker.Delegated) { delete(c, "sub") },
		"a token that is not a JWT":    func(_ map[string]any, d *tokenbroker.Delegated) { d.AccessToken = "opaque" },
		"a token that expired already": func(c map[string]any, _ *tokenbroker.Delegated) {
			c["exp"] = now.Add(-time.Second).Unix()
		},
		"a token with no expiry": func(c map[string]any, _ *tokenbroker.Delegated) { delete(c, "exp") },
		"a token scoped to less": func(c map[string]any, _ *tokenbroker.Delegated) { c["scope"] = "document.read" },
		"a token scoped to more": func(c map[string]any, _ *tokenbroker.Delegated) {
			c["scope"] = "document.read document.write document.delete"
		},
		"a token with no scope":     func(c map[string]any, _ *tokenbroker.Delegated) { delete(c, "scope") },
		"a token with a line break": func(_ map[string]any, d *tokenbroker.Delegated) { d.AccessToken = delegated(map[string]any{}) + "\n" },
	} {
		d := &delegator{tamper: tamper}
		client, _, _ := serving(t, workspaces{}, newGaram(), withService(d))
		jwk, _ := gatewayKey(t)

		resp, err := client.IssueToken(t.Context(), askWithKey("garam", egresssocket.ID("ann"), "REG1", jwk))

		assert.Nil(t, resp, name)
		assert.Equal(t, codes.Unavailable, status.Code(err), name)
		assert.Len(t, d.asked, 1, name)
	}
}

func TestIssueToken_AcceptsATokenThatLivesTheWholeTenMinutes(t *testing.T) {
	d := &delegator{tamper: func(_ map[string]any, d *tokenbroker.Delegated) { d.ExpiresIn = 600 * time.Second }}
	client, _, _ := serving(t, workspaces{}, newGaram(), withService(d))
	jwk, _ := gatewayKey(t)

	_, err := client.IssueToken(t.Context(), askWithKey("garam", egresssocket.ID("ann"), "REG1", jwk))

	require.NoError(t, err)
}

func TestIssueToken_TakesTheScopeInAnyOrderAndNeverOutlivesTheTokensOwnExpiry(t *testing.T) {
	d := &delegator{tamper: func(c map[string]any, _ *tokenbroker.Delegated) {
		c["scope"] = "document.write document.read"
		c["exp"] = now.Add(3 * time.Minute).Unix()
	}}
	client, _, _ := serving(t, workspaces{}, newGaram(), withService(d))
	jwk, _ := gatewayKey(t)

	resp, err := client.IssueToken(t.Context(), askWithKey("garam", egresssocket.ID("ann"), "REG1", jwk))

	require.NoError(t, err)
	assert.Equal(t, now.Add(3*time.Minute), resp.GetExpiresAt().AsTime())
}

func TestIssueToken_CountsTheLifetimeFromTheStartOfTheRequest(t *testing.T) {
	d := &delegator{}
	clock := now
	client, _, _ := serving(t, workspaces{}, newGaram(), withService(d), func(c *tokenbroker.Config) {
		c.Now = func() time.Time { t0 := clock; clock = clock.Add(5 * time.Second); return t0 }
	})
	jwk, _ := gatewayKey(t)

	resp, err := client.IssueToken(t.Context(), askWithKey("garam", egresssocket.ID("ann"), "REG1", jwk))

	require.NoError(t, err)
	assert.Equal(t, now.Add(10*time.Minute), resp.GetExpiresAt().AsTime(), "the first reading of the clock is the start")
}

func TestIssueToken_AnswersGaramsRefusalOfTheExchangeByItsKind(t *testing.T) {
	for name, tc := range map[string]struct {
		err  error
		code codes.Code
	}{
		"a bot the person does not own":   {&tokenbroker.Refusal{Status: 400, Code: "invalid_grant"}, codes.PermissionDenied},
		"a forbidden answer":              {&tokenbroker.Refusal{Status: 403}, codes.PermissionDenied},
		"a malformed exchange":            {&tokenbroker.Refusal{Status: 400, Code: "invalid_request"}, codes.Internal},
		"a session garam does not accept": {&tokenbroker.Refusal{Status: 401}, codes.Unavailable},
		"a throttle":                      {&tokenbroker.Refusal{Status: 429}, codes.Unavailable},
		"garam failing":                   {&tokenbroker.Refusal{Status: 503}, codes.Unavailable},
		"garam not reached":               {errors.New("connection refused"), codes.Unavailable},
	} {
		d := &delegator{err: tc.err}
		client, _, _ := serving(t, workspaces{}, newGaram(), withService(d))
		jwk, _ := gatewayKey(t)

		_, err := client.IssueToken(t.Context(), askWithKey("garam", egresssocket.ID("ann"), "REG1", jwk))

		assert.Equal(t, tc.code, status.Code(err), name)
	}
}

func TestIssueToken_RefusesAServiceRequestWithNoProofKeyWithoutExchanging(t *testing.T) {
	for name, jwk := range map[string]string{
		"none":             "",
		"not JSON":         "key",
		"a private member": `{"kty":"EC","crv":"P-256","x":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA","y":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA","d":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"}`,
		"another curve":    `{"kty":"EC","crv":"P-384","x":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA","y":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"}`,
	} {
		d := &delegator{}
		client, _, _ := serving(t, workspaces{}, newGaram(), withService(d))

		_, err := client.IssueToken(t.Context(), askWithKey("garam", egresssocket.ID("ann"), "REG1", jwk))

		assert.Equal(t, codes.InvalidArgument, status.Code(err), name)
		assert.Empty(t, d.asked, name)
	}
}

func TestIssueToken_AsksNoExchangeForAWorkspaceTheDesktopDidNotName(t *testing.T) {
	d := &delegator{}
	client, _, _ := serving(t, workspaces{}, newGaram(), withService(d))
	jwk, _ := gatewayKey(t)

	_, err := client.IssueToken(t.Context(), askWithKey("garam", egresssocket.ID("bea"), "REG1", jwk))

	assert.Equal(t, codes.PermissionDenied, status.Code(err))
	assert.Empty(t, d.asked)
}

func TestIssueToken_APersonalBotHoldsNoConnectionGaramIsAskedFor(t *testing.T) {
	g := newGaram()
	client, _, _ := serving(t, workspaces{}, g, withService(&delegator{}))

	_, err := client.IssueToken(t.Context(), ask("mail", tokenbroker.Namespace, egresssocket.ID("pat"), patGRN))

	assert.Equal(t, codes.PermissionDenied, status.Code(err))
	assert.Empty(t, g.asked)
}

func TestIssueToken_AServiceWithNoExchangeConfiguredAnswersUnavailable(t *testing.T) {
	client, _, _ := serving(t, workspaces{}, newGaram(), func(c *tokenbroker.Config) {
		c.Services = map[string]tokenbroker.Service{"garam": service}
	})
	jwk, _ := gatewayKey(t)

	_, err := client.IssueToken(t.Context(), askWithKey("garam", egresssocket.ID("ann"), "REG1", jwk))

	assert.Equal(t, codes.Unavailable, status.Code(err))
}
