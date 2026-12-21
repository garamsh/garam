package tokenbroker_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	connection "github.com/garamsh/garam/bot/api/cluster-connection/v1alpha1"
	"github.com/garamsh/garam/bot/operator/internal/machinetoken"
	"github.com/garamsh/garam/bot/operator/internal/tokenbroker"
)

const (
	// dpop is the token type of a bound token.
	dpop = "DPoP"
	// serviceName is the connection the broker exchanges for itself.
	serviceName = "garam"
	proofJWK    = `{"kty":"EC","crv":"P-256","x":"f83OJ3D2xF1Bg8vub9tLe1gHMzV76e8Tus9uPHvRVEU","y":"x_FEzRu9m36HLN_tue659LNpXW6pCyStikYjKIWI5a0"}`
	owner       = "grn:acme/iam/user/mira"
)

// delegator stands for the delegation exchange: it records what it was asked and answers what it holds.
type delegator struct {
	bot      string
	jwk      any
	jkt      string
	audience string
	scope    []string
	calls    int
	answer   machinetoken.Delegated
	err      error
}

func (d *delegator) Exchange(_ context.Context, bot string, jwk any, jkt, audience string, scope []string) (machinetoken.Delegated, error) {
	d.calls++
	d.bot, d.jwk, d.jkt, d.audience, d.scope = bot, jwk, jkt, audience, scope
	return d.answer, d.err
}

func withService(d *delegator) func(*tokenbroker.Config) {
	return func(c *tokenbroker.Config) {
		c.Delegation = d
		c.Services = map[string]tokenbroker.Service{serviceName: {
			Audience: "https://api.garam.example", Scope: []string{"pages:read", "pages:write"}, Hosts: []string{"api.garam.example"},
			Header: connection.ConnectionTokenHeader{Name: authorization, Scheme: dpop},
		}}
	}
}

func TestIssueToken_AServiceIsExchangedUnderTheBotsGRNAndBoundToTheGatewaysKey(t *testing.T) {
	d := &delegator{answer: machinetoken.Delegated{AccessToken: accessToken, TokenType: dpop, ExpiresIn: 10 * time.Minute, Owner: owner}}
	h := newHarness(t, withService(d))
	req := request()
	req.Connection = serviceName
	req.ProofJwk = proofJWK

	got, err := h.issue(t, gatewayToken, req)

	require.NoError(t, err)
	assert.Equal(t, accessToken, got.GetAccessToken())
	assert.Equal(t, dpop, got.GetTokenType())
	assert.Equal(t, "bot "+principal+"; owner "+owner, got.GetUserAgentComment())
	assert.Equal(t, []string{"api.garam.example"}, got.GetHosts())
	assert.Equal(t, dpop, got.GetHeader().GetScheme())
	assert.WithinDuration(t, time.Now().Add(10*time.Minute), got.GetExpiresAt().AsTime(), time.Minute)
	assert.Equal(t, principal, d.bot, "the principal is the bot's GRN")
	assert.Equal(t, connection.ProofKey{Kty: "EC", Crv: "P-256", X: "f83OJ3D2xF1Bg8vub9tLe1gHMzV76e8Tus9uPHvRVEU",
		Y: "x_FEzRu9m36HLN_tue659LNpXW6pCyStikYjKIWI5a0"}.Thumbprint(), d.jkt, "the token is to be bound to the key's thumbprint")
	assert.Equal(t, "https://api.garam.example", d.audience)
	assert.Equal(t, []string{"pages:read", "pages:write"}, d.scope)
	encoded, err := json.Marshal(d.jwk)
	require.NoError(t, err)
	assert.JSONEq(t, proofJWK, string(encoded))
	assert.Empty(t, h.garam.asked(), "a service's token is not asked of garam by the connection token call")
	assert.NotContains(t, h.logged(), accessToken)
}

func TestIssueToken_AServiceNeedsTheKeyItsTokenIsBoundTo(t *testing.T) {
	d := &delegator{}
	h := newHarness(t, withService(d))
	req := request()
	req.Connection = serviceName

	_, err := h.issue(t, gatewayToken, req)

	assert.Equal(t, codes.InvalidArgument, status.Code(err), err)
	assert.Zero(t, d.calls)
}

func TestIssueToken_AGaramRefusalOfTheExchangeIsPermissionDeniedAndEveryOtherFailureUnavailable(t *testing.T) {
	for name, test := range map[string]struct {
		err  error
		code codes.Code
	}{
		"invalid_request": {&machinetoken.DelegationError{Status: http.StatusBadRequest, Code: "invalid_request"}, codes.Internal},
		"invalid_grant":   {&machinetoken.DelegationError{Status: http.StatusBadRequest, Code: "invalid_grant"}, codes.PermissionDenied},
		"403":             {&machinetoken.DelegationError{Status: http.StatusForbidden, Code: "access_denied"}, codes.PermissionDenied},
		"401":             {&machinetoken.DelegationError{Status: http.StatusUnauthorized, Code: "invalid_client"}, codes.Unavailable},
		"429":             {&machinetoken.DelegationError{Status: http.StatusTooManyRequests}, codes.Unavailable},
		"503":             {&machinetoken.DelegationError{Status: http.StatusServiceUnavailable}, codes.Unavailable},
		"no answer":       {&machinetoken.DelegationError{Err: context.DeadlineExceeded}, codes.Unavailable},
		"not a delegated": {context.Canceled, codes.Unavailable},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t, withService(&delegator{err: test.err}))
			req := request()
			req.Connection = serviceName
			req.ProofJwk = proofJWK

			_, err := h.issue(t, gatewayToken, req)

			assert.Equal(t, test.code, status.Code(err), err)
		})
	}
}

func TestIssueToken_AnAppConnectionCarriesTheProofKeyAndAnswersTheBindingGaramGave(t *testing.T) {
	h := newHarness(t)
	h.garam.set(func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(connection.ConnectionToken{
			AccessToken: accessToken, ExpiresAt: time.Now().Add(time.Hour), Hosts: []string{host},
			Header:    connection.ConnectionTokenHeader{Name: authorization, Scheme: dpop},
			TokenType: dpop, UserAgentComment: "bot " + principal + "; owner " + owner,
		})
	})
	req := request()
	req.ProofJwk = proofJWK

	got, err := h.issue(t, gatewayToken, req)

	require.NoError(t, err)
	assert.Equal(t, dpop, got.GetTokenType())
	assert.Equal(t, "bot "+principal+"; owner "+owner, got.GetUserAgentComment())
	asked := h.garam.asked()
	require.Len(t, asked, 1)
	require.NotNil(t, asked[0].ProofKey)
	assert.Equal(t, "EC", asked[0].ProofKey.Kty)
}

func TestIssueToken_ARequestThatDoesNotCheckIsRefusedWithoutAsking(t *testing.T) {
	t.Run("a proof key that is not a public EC P-256 key", func(t *testing.T) {
		h := newHarness(t)
		req := request()
		req.ProofJwk = `{"kty":"EC","crv":"P-256","x":"AA","y":"AA","d":"AA"}`
		_, err := h.issue(t, gatewayToken, req)
		assert.Equal(t, codes.InvalidArgument, status.Code(err), err)
		assert.Empty(t, h.garam.asked())
	})
	t.Run("a principal that is not the GRN of the bot the Sandbox runs", func(t *testing.T) {
		h := newHarness(t)
		req := request()
		req.Principal = "grn:acme/iam/bot/other"
		_, err := h.issue(t, gatewayToken, req)
		assert.Equal(t, codes.PermissionDenied, status.Code(err), err)
		assert.Empty(t, h.garam.asked())
	})
}

func TestIssueToken_AServiceWithNoDelegationIsUnavailable(t *testing.T) {
	h := newHarness(t, func(c *tokenbroker.Config) {
		withService(&delegator{})(c)
		c.Delegation = nil
	})
	req := request()
	req.Connection = serviceName
	req.ProofJwk = proofJWK

	_, err := h.issue(t, gatewayToken, req)

	assert.Equal(t, codes.Unavailable, status.Code(err), err)
}

func TestIssueToken_ABotWithNoGRNIsRefusedWhateverPrincipalIsAsked(t *testing.T) {
	d := &delegator{}
	h := newHarness(t, withService(d), func(c *tokenbroker.Config) {
		c.Bot = func(string, string) (tokenbroker.Bot, bool) {
			return tokenbroker.Bot{DeclarationID: declarationID, UID: botUID}, true
		}
	})
	for _, connectionName := range []string{githubConnection, serviceName} {
		req := request()
		req.Connection = connectionName
		req.ProofJwk = proofJWK

		_, err := h.issue(t, gatewayToken, req)

		assert.Equal(t, codes.PermissionDenied, status.Code(err), "%s: %v", connectionName, err)
	}
	assert.Zero(t, d.calls)
	assert.Empty(t, h.garam.asked())
}

func TestIssueToken_AnOwnerGRNTheCommentCannotCarryLeavesTheCommentOutAndSaysSo(t *testing.T) {
	d := &delegator{answer: machinetoken.Delegated{
		AccessToken: accessToken, TokenType: dpop, ExpiresIn: time.Minute, Owner: "grn:acme/iam/user/mira (x)",
	}}
	h := newHarness(t, withService(d))
	req := request()
	req.Connection = serviceName
	req.ProofJwk = proofJWK

	got, err := h.issue(t, gatewayToken, req)

	require.NoError(t, err)
	assert.Empty(t, got.GetUserAgentComment())
	assert.Contains(t, h.logged(), "no user-agent comment is sent")
}
