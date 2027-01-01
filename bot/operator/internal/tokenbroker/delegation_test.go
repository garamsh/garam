package tokenbroker_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/garamsh/sluice/tokenapi/tokenv1"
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
	dpop         = "DPoP"
	bearerScheme = "Bearer"
	// invalidRequest is the OAuth error of an exchange garam cannot take.
	invalidRequest = "invalid_request"
	// serviceName is the service the Bot's declaration names, and ownAudience an audience of the cluster's own.
	serviceName = "codehub"
	ownAudience = "garam-workspace"
	proofJWK    = `{"kty":"EC","crv":"P-256","x":"f83OJ3D2xF1Bg8vub9tLe1gHMzV76e8Tus9uPHvRVEU","y":"x_FEzRu9m36HLN_tue659LNpXW6pCyStikYjKIWI5a0"}`
	owner       = "grn:acme/iam/user/mira"
	// runName is garam's name of the run the Bot is at.
	runName = "run-1"
)

// delegator stands for the delegation exchange: it records what it was asked and answers what it holds.
type delegator struct {
	bot, run string
	jwk      any
	jkt      string
	audience string
	scope    []string
	calls    int
	answer   machinetoken.Delegated
	err      error
}

func (d *delegator) Exchange(_ context.Context, bot, run string, jwk any, jkt, audience string, scope []string) (machinetoken.Delegated, error) {
	d.calls++
	d.run, d.bot, d.jwk, d.jkt, d.audience, d.scope = run, bot, jwk, jkt, audience, scope
	return d.answer, d.err
}

// declaredService is the service of the Bot's declaration.
func declaredService() tokenbroker.Service {
	return tokenbroker.Service{
		Audience: "https://hub.example", Scope: []string{"repo.read", "repo.write"}, Hosts: []string{"hub.example"},
	}
}

func withService(d *delegator) func(*tokenbroker.Config) { return withServiceOf(d, declaredService()) }

func withServiceOf(d *delegator, service tokenbroker.Service) func(*tokenbroker.Config) {
	return func(c *tokenbroker.Config) {
		c.Delegation = d
		bot := c.Bot
		c.Bot = func(namespace, name string) (tokenbroker.Bot, bool) {
			answered, ok := bot(namespace, name)
			answered.Services = map[string]tokenbroker.Service{serviceName: service}
			return answered, ok
		}
		c.OwnAudience = func(_ context.Context, audience string) (bool, error) { return audience == ownAudience, nil }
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
	assert.Equal(t, []string{"hub.example"}, got.GetHosts())
	assert.Equal(t, dpop, got.GetHeader().GetScheme())
	assert.WithinDuration(t, time.Now().Add(10*time.Minute), got.GetExpiresAt().AsTime(), time.Minute)
	assert.Equal(t, principal, d.bot, "the principal is the bot's GRN")
	assert.Equal(t, connection.ProofKey{Kty: "EC", Crv: "P-256", X: "f83OJ3D2xF1Bg8vub9tLe1gHMzV76e8Tus9uPHvRVEU",
		Y: "x_FEzRu9m36HLN_tue659LNpXW6pCyStikYjKIWI5a0"}.Thumbprint(), d.jkt, "the token is to be bound to the key's thumbprint")
	assert.Equal(t, "https://hub.example", d.audience)
	assert.Equal(t, []string{"repo.read", "repo.write"}, d.scope)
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
		invalidRequest:     {&machinetoken.DelegationError{Status: http.StatusBadRequest, Code: invalidRequest}, codes.Internal},
		"a run that ended": {&machinetoken.DelegationError{Status: http.StatusBadRequest, Code: invalidRequest, Reason: machinetoken.ReasonRunOver}, codes.Unavailable},
		"no run":           {&machinetoken.DelegationError{Status: http.StatusBadRequest, Code: invalidRequest, Reason: machinetoken.ReasonNoRun}, codes.Unavailable},
		"invalid_grant":    {&machinetoken.DelegationError{Status: http.StatusBadRequest, Code: "invalid_grant"}, codes.PermissionDenied},
		"403":              {&machinetoken.DelegationError{Status: http.StatusForbidden, Code: "access_denied"}, codes.PermissionDenied},
		"401":              {&machinetoken.DelegationError{Status: http.StatusUnauthorized, Code: "invalid_client"}, codes.Unavailable},
		"429":              {&machinetoken.DelegationError{Status: http.StatusTooManyRequests}, codes.Unavailable},
		"503":              {&machinetoken.DelegationError{Status: http.StatusServiceUnavailable}, codes.Unavailable},
		"no answer":        {&machinetoken.DelegationError{Err: context.DeadlineExceeded}, codes.Unavailable},
		"not a delegated":  {context.Canceled, codes.Unavailable},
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

func TestIssueToken_AServiceItsDeclarationDoesNotFullyNameOrOfTheClustersOwnAudienceIsRefused(t *testing.T) {
	for name, change := range map[string]func(*tokenbroker.Service){
		"no scope":                   func(s *tokenbroker.Service) { s.Scope = nil },
		"no audience":                func(s *tokenbroker.Service) { s.Audience = "" },
		"no host":                    func(s *tokenbroker.Service) { s.Hosts = nil },
		"the cluster's own audience": func(s *tokenbroker.Service) { s.Audience = ownAudience },
	} {
		t.Run(name, func(t *testing.T) {
			d := &delegator{}
			service := declaredService()
			change(&service)
			h := newHarness(t, withServiceOf(d, service))
			req := request()
			req.Connection, req.ProofJwk = serviceName, proofJWK

			_, err := h.issue(t, gatewayToken, req)

			assert.Equal(t, codes.PermissionDenied, status.Code(err), err)
			assert.Zero(t, d.calls)
			assert.Empty(t, h.garam.asked(), "it is not asked of garam as an app connection instead")
		})
	}
	t.Run("the cluster's own audiences are not read", func(t *testing.T) {
		d := &delegator{}
		h := newHarness(t, withService(d), func(c *tokenbroker.Config) {
			c.OwnAudience = func(context.Context, string) (bool, error) { return false, assert.AnError }
		})
		req := request()
		req.Connection, req.ProofJwk = serviceName, proofJWK

		_, err := h.issue(t, gatewayToken, req)

		assert.Equal(t, codes.Unavailable, status.Code(err), err)
		assert.Zero(t, d.calls)
	})
}

func TestIssueToken_AServiceTheDeclarationDoesNotNameIsNotExchangedAndGaramDecidesIt(t *testing.T) {
	d := &delegator{}
	h := newHarness(t, withService(d))
	h.garam.set(refused(http.StatusNotFound, "connection_not_found"))
	req := request()
	req.Connection, req.ProofJwk = "wiki", proofJWK

	_, err := h.issue(t, gatewayToken, req)

	assert.Equal(t, codes.NotFound, status.Code(err), err)
	assert.Zero(t, d.calls)
	assert.Len(t, h.garam.asked(), 1)
}

func TestIssueToken_AnotherBotsSandboxIsGivenNoTokenOfTheService(t *testing.T) {
	for name, change := range map[string]func(*tokenbroker.Config, *tokenv1.IssueTokenRequest){
		"a Sandbox the release did not make": func(_ *tokenbroker.Config, r *tokenv1.IssueTokenRequest) { r.Workspace.GetSandbox().Name = "other" },
		"a Sandbox made again":               func(_ *tokenbroker.Config, r *tokenv1.IssueTokenRequest) { r.Workspace.GetSandbox().Uid = "another" },
		"a Sandbox of a Bot made again": func(c *tokenbroker.Config, _ *tokenv1.IssueTokenRequest) {
			c.Workspace = func(context.Context, string, string) (tokenbroker.Workspace, bool, error) {
				return tokenbroker.Workspace{UID: sandboxUID, BotNamespace: botNamespace, BotName: botName, BotUID: "another"}, true, nil
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			d := &delegator{}
			req := request()
			req.Connection, req.ProofJwk = serviceName, proofJWK
			h := newHarness(t, withService(d), func(c *tokenbroker.Config) { change(c, req) })

			_, err := h.issue(t, gatewayToken, req)

			assert.Equal(t, codes.PermissionDenied, status.Code(err), err)
			assert.Zero(t, d.calls)
		})
	}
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

func TestIssueToken_AServicesTokenIsOfTheRunTheBotIsAtAndKeptNoLongerThanItMayBe(t *testing.T) {
	for name, test := range map[string]struct {
		run    string
		ok     bool
		code   codes.Code
		stands time.Duration
	}{
		"in a run":               {runName, true, codes.OK, 10 * time.Second},
		"no run was named yet":   {"", true, codes.OK, 10 * time.Minute},
		"the run cannot be told": {"", false, codes.Unavailable, 0},
	} {
		t.Run(name, func(t *testing.T) {
			d := &delegator{answer: machinetoken.Delegated{AccessToken: accessToken, TokenType: dpop, ExpiresIn: 10 * time.Minute, Owner: owner}}
			var of string
			h := newHarness(t, withService(d), func(c *tokenbroker.Config) {
				c.Run = func(uid string) (string, bool) { of = uid; return test.run, test.ok }
				c.Stands = func(context.Context, string, string) bool { return true }
				c.Held = func(context.Context, string, string, time.Time) {}
			})
			req := request()
			req.Connection = serviceName
			req.ProofJwk = proofJWK

			got, err := h.issue(t, gatewayToken, req)

			assert.Equal(t, test.code, status.Code(err), err)
			assert.Equal(t, botUID, of)
			if test.code != codes.OK {
				assert.Zero(t, d.calls, "no token is asked of garam")
				return
			}
			assert.Equal(t, test.run, d.run)
			assert.WithinDuration(t, time.Now().Add(test.stands), got.GetExpiresAt().AsTime(), 5*time.Second)
		})
	}
}

// Nothing of a company's is given to a run that does not stand, and garam is asked for no token of it.
func TestIssueToken_GivesARunThatDoesNotStandNothing(t *testing.T) {
	stands := true
	var asked, held []string
	d := &delegator{answer: machinetoken.Delegated{AccessToken: accessToken, TokenType: dpop, ExpiresIn: tokenLife, Owner: owner}}
	h, at := inRun(t, withService(d), withBodies(&bodies{}), func(c *tokenbroker.Config) {
		c.Stands = func(_ context.Context, uid, run string) bool {
			asked = append(asked, uid+" "+run)
			return stands
		}
		c.Held = func(_ context.Context, uid, run string, until time.Time) {
			held = append(held, fmt.Sprint(uid, " ", run, " ", until.Sub(c.Now()).Round(time.Second)))
		}
	})
	h.follow(t, gatewayToken)
	h.garam.set(func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(connection.ConnectionToken{
			AccessToken: accessToken, ExpiresAt: at.now().Add(time.Hour), Hosts: []string{host},
			Header: connection.ConnectionTokenHeader{Name: authorization, Scheme: bearerScheme}, TokenType: bearerScheme,
		})
	})
	connected := request()
	connected.Workspace.Id = workspaceID
	service := request()
	service.Connection, service.ProofJwk, service.Workspace.Id = serviceName, proofJWK, workspaceID
	requests := map[string]*tokenv1.IssueTokenRequest{
		"an app connection": connected, "a service": service, "a body's tool": boxRequest("tools-0", toolConnection),
	}
	for name, req := range requests {
		got, err := h.issue(t, gatewayToken, req)
		require.NoError(t, err, name)
		assert.Equal(t, time.Minute, got.GetExpiresAt().AsTime().Sub(at.now()).Round(time.Second), name)
	}
	assert.Equal(t, slices.Repeat([]string{botUID + " " + runName}, 3), asked)
	assert.Equal(t, slices.Repeat([]string{botUID + " " + runName + " 1m0s"}, 3), held)
	issued, exchanged := len(h.garam.asked()), d.calls

	stands = false
	for name, req := range requests {
		_, err := h.issue(t, gatewayToken, req)
		assert.Equal(t, codes.Unavailable, status.Code(err), name)
	}
	assert.Len(t, h.garam.asked(), issued)
	assert.Equal(t, exchanged, d.calls)
	assert.Len(t, held, 3)
	_, err := h.issue(t, gatewayToken, boxRequest("computer", nodeConnection))
	assert.NoError(t, err, "the computer is the place's own")
}

// The gateway is told to drop the token of a connection too as the run ends, and keeps it as short, also where the
// run is one garam gave no name.
func TestIssueToken_AnAppConnectionsTokenOfARunIsDroppedAsTheRunEnds(t *testing.T) {
	for name, run := range map[string]string{"a run": runName, "one without a name": ""} {
		t.Run(name, func(t *testing.T) { dropsAnAppConnectionsToken(t, run) })
	}
}

func dropsAnAppConnectionsToken(t *testing.T, run string) {
	t.Helper()
	held := 0
	h, at := inRun(t, func(c *tokenbroker.Config) {
		c.Run = func(string) (string, bool) { return run, true }
		c.Held = func(context.Context, string, string, time.Time) { held++ }
	})
	h.garam.set(func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(connection.ConnectionToken{
			AccessToken: accessToken, ExpiresAt: at.now().Add(time.Hour), Hosts: []string{host},
			Header: connection.ConnectionTokenHeader{Name: authorization, Scheme: bearerScheme}, TokenType: bearerScheme,
		})
	})
	stream, _ := h.follow(t, gatewayToken)
	req := request()
	req.Workspace.Id = workspaceID
	got, err := h.issue(t, gatewayToken, req)
	require.NoError(t, err)
	assert.Equal(t, time.Minute, got.GetExpiresAt().AsTime().Sub(at.now()).Round(time.Second))
	assert.Equal(t, run != "", held == 1, "garam is asked on about a run it knows")

	h.broker.Discard(botUID)

	assert.Equal(t, workspaceID, word(t, stream).GetWorkspace().GetId())
}
