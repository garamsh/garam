package machinetoken_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/operator/internal/machinetoken"
)

const (
	botGRN        = "grn:acme/iam/bot/b-1"
	ownerGRN      = "grn:acme/iam/user/mira"
	instanceToken = "instance-access-token"
)

var proofJWK = map[string]any{
	"kty": "EC", "crv": "P-256",
	"x": "f83OJ3D2xF1Bg8vub9tLe1gHMzV76e8Tus9uPHvRVEU", "y": "x_FEzRu9m36HLN_tue659LNpXW6pCyStikYjKIWI5a0",
}

// garamServer stands for garam's token endpoint: client_credentials answers the instance's token, and the
// token exchange of ADR-0362 answers what exchange says, after recording the form it received.
type garamServer struct {
	server *httptest.Server

	mu        sync.Mutex
	exchanges []map[string][]string
	instances int
	exchange  func(n int, w http.ResponseWriter)
}

func newGaramServer(t *testing.T) *garamServer {
	t.Helper()
	g := &garamServer{}
	g.server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.NoError(t, r.ParseForm())
		g.mu.Lock()
		defer g.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if r.PostForm.Get("grant_type") == "client_credentials" {
			g.instances++
			w.Header().Set("Garam-Contract-Version", "machine-token.v2")
			_, _ = w.Write([]byte(`{"access_token":"` + instanceToken + `","token_type":"Bearer","expires_in":3600}`))
			return
		}
		g.exchanges = append(g.exchanges, r.PostForm)
		g.exchange(len(g.exchanges), w)
	}))
	t.Cleanup(g.server.Close)
	g.exchange = func(_ int, w http.ResponseWriter) { issueDelegated(w) }
	return g
}

// jkt is the thumbprint the tests bind the token to.
const jkt = "jkt-of-the-gateways-key"

// delegated is what garam's token carries: the owner, the bot it acts for, the key it is bound to and its
// run, empty for one of none.
type delegated struct{ sub, act, jkt, run string }

// good is the token garam issues for botGRN under jkt.
var good = delegated{sub: ownerGRN, act: botGRN, jkt: jkt}

// jwt is a JWT whose payload carries d, as the token garam issues does.
func (d delegated) jwt() string {
	claims := map[string]any{
		"sub": d.sub, "act": map[string]any{"sub": d.act}, "cnf": map[string]any{"jkt": d.jkt},
	}
	if d.run != "" {
		claims["bot_run"] = d.run
	}
	payload, _ := json.Marshal(claims)
	return "e30." + base64.RawURLEncoding.EncodeToString(payload) + ".c2ln"
}

// answer writes the exchange's answer: d's token, of tokenType, living lifetime seconds.
func (d delegated) answer(w http.ResponseWriter, tokenType string, lifetime int) {
	_, _ = fmt.Fprintf(w, `{"access_token":%q,"token_type":%q,"expires_in":%d}`, d.jwt(), tokenType, lifetime)
}

func issueDelegated(w http.ResponseWriter) { good.answer(w, "DPoP", 600) }

func (g *garamServer) delegation(t *testing.T, id machinetoken.Identity, workload machinetoken.WorkloadProof) *machinetoken.Delegation {
	t.Helper()
	source := machinetoken.NewSource(machinetoken.Config{Endpoint: g.server.URL, Identity: id, HTTP: g.server.Client()})
	return machinetoken.NewDelegation(machinetoken.DelegationConfig{
		Endpoint: g.server.URL, Identity: id, Token: source.Token, Invalidate: source.Invalidate, Workload: workload, HTTP: g.server.Client(),
	})
}

func (g *garamServer) forms() []map[string][]string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]map[string][]string(nil), g.exchanges...)
}

// proofFile writes a workload proof token to a file of its own, as a projected volume or a SPIFFE helper does.
func proofFile(t *testing.T, token string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "token")
	require.NoError(t, os.WriteFile(path, []byte(token+"\n"), 0o600))
	return path
}

func TestDelegation_ExchangesUnderEachWayOfProvingTheWorkload(t *testing.T) {
	for name, test := range map[string]struct {
		workload func(path string) machinetoken.FileProof
		kind     string
	}{
		"a projected ServiceAccount token": {machinetoken.KubernetesProof, "urn:garam:params:oauth:client-assertion-type:kubernetes-service-account"},
		"a SPIFFE SVID":                    {machinetoken.SPIFFEProof, "urn:ietf:params:oauth:client-assertion-type:jwt-spiffe"},
	} {
		t.Run(name, func(t *testing.T) {
			g := newGaramServer(t)
			id, instance := identity(t)
			delegation := g.delegation(t, id, test.workload(proofFile(t, "workload-proof-token")))

			got, err := delegation.Exchange(context.Background(), botGRN, "", proofJWK, jkt,
				"https://api.garam.example", []string{"pages:read", "pages:write"})

			require.NoError(t, err)
			assert.Equal(t, "DPoP", got.TokenType)
			assert.Equal(t, ownerGRN, got.Owner)
			assert.Equal(t, 10*time.Minute, got.ExpiresIn)
			forms := g.forms()
			require.Len(t, forms, 1)
			form := forms[0]
			assert.Equal(t, []string{"urn:ietf:params:oauth:grant-type:token-exchange"}, form["grant_type"])
			assert.Equal(t, []string{instanceToken}, form["subject_token"], "the instance's own token is the subject")
			assert.Equal(t, []string{"urn:ietf:params:oauth:token-type:access_token"}, form["subject_token_type"])
			assert.Equal(t, []string{"urn:ietf:params:oauth:token-type:jwt"}, form["actor_token_type"])
			assert.Equal(t, []string{test.kind}, form["client_assertion_type"])
			assert.Equal(t, []string{"workload-proof-token"}, form["client_assertion"], "the file's token without its line end")
			assert.Equal(t, []string{"https://api.garam.example"}, form["audience"])
			assert.Equal(t, []string{"pages:read pages:write"}, form["scope"])
			for _, forbidden := range []string{"client_id", "client_secret", "resource"} {
				assert.NotContains(t, form, forbidden)
			}

			parsed, err := jwt.ParseSigned(form["actor_token"][0], []jose.SignatureAlgorithm{jose.RS256})
			require.NoError(t, err)
			assert.Equal(t, kidOf(t, instance), parsed.Headers[0].KeyID)
			var claims struct {
				jwt.Claims
				Confirmation struct {
					JWK map[string]any `json:"jwk"`
				} `json:"cnf"`
			}
			require.NoError(t, parsed.Claims(instance, &claims))
			assert.Equal(t, clientID, claims.Issuer, "the instance signs")
			assert.Equal(t, botGRN, claims.Subject, "for the bot")
			assert.Equal(t, jwt.Audience{tokenURL}, claims.Audience)
			assert.LessOrEqual(t, claims.Expiry.Time().Sub(claims.IssuedAt.Time()), time.Minute)
			assert.NotEmpty(t, claims.ID)
			assert.Equal(t, proofJWK, claims.Confirmation.JWK, "the token is bound to the gateway's key")
		})
	}
}

func TestDelegation_ReExchangesTheInstanceTokenOnceAfterA401(t *testing.T) {
	g := newGaramServer(t)
	g.exchange = func(n int, w http.ResponseWriter) {
		if n == 1 {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"invalid_token"}`))
			return
		}
		issueDelegated(w)
	}
	id, _ := identity(t)
	delegation := g.delegation(t, id, machinetoken.KubernetesProof(proofFile(t, "p")))

	_, err := delegation.Exchange(context.Background(), botGRN, "", proofJWK, jkt, "aud", []string{"s"})

	require.NoError(t, err)
	assert.Len(t, g.forms(), 2)
	assert.Equal(t, 2, g.instances, "the instance token is exchanged again")
}

func TestDelegation_NamesGaramsRefusalWithoutTheTokens(t *testing.T) {
	for name, test := range map[string]struct {
		status  int
		refused bool
	}{
		"400 invalid_grant": {http.StatusBadRequest, true},
		"403":               {http.StatusForbidden, true},
		"429":               {http.StatusTooManyRequests, false},
		"503":               {http.StatusServiceUnavailable, false},
	} {
		t.Run(name, func(t *testing.T) {
			g := newGaramServer(t)
			g.exchange = func(_ int, w http.ResponseWriter) {
				w.WriteHeader(test.status)
				_, _ = w.Write([]byte(`{"error":"invalid_grant","error_description":"no"}`))
			}
			id, _ := identity(t)
			delegation := g.delegation(t, id, machinetoken.SPIFFEProof(proofFile(t, "secret-proof")))

			_, err := delegation.Exchange(context.Background(), botGRN, "", proofJWK, jkt, "aud", []string{"s"})

			var failed *machinetoken.DelegationError
			require.ErrorAs(t, err, &failed)
			assert.Equal(t, test.status, failed.Status)
			assert.Equal(t, test.refused, failed.Refused())
			assert.NotContains(t, err.Error(), "secret-proof")
			assert.NotContains(t, err.Error(), instanceToken)
		})
	}
}

func TestDelegation_RefusesAnAnswerThatIsNotTheTokenItAskedFor(t *testing.T) {
	for name, answer := range map[string]func(w http.ResponseWriter){
		"no JWT": func(w http.ResponseWriter) {
			_, _ = w.Write([]byte(`{"access_token":"not-a-jwt","token_type":"DPoP","expires_in":600}`))
		},
		"a lifetime over 10 minutes": func(w http.ResponseWriter) { good.answer(w, "DPoP", 601) },
		"a Bearer token":             func(w http.ResponseWriter) { good.answer(w, "Bearer", 600) },
		"no owner":                   func(w http.ResponseWriter) { delegated{act: botGRN, jkt: jkt}.answer(w, "DPoP", 600) },
		"a token bound to another key": func(w http.ResponseWriter) {
			delegated{sub: ownerGRN, act: botGRN, jkt: "another"}.answer(w, "DPoP", 600)
		},
		"a token for another bot": func(w http.ResponseWriter) {
			delegated{sub: ownerGRN, act: "grn:acme/iam/bot/other", jkt: jkt}.answer(w, "DPoP", 600)
		},
	} {
		t.Run(name, func(t *testing.T) {
			g := newGaramServer(t)
			g.exchange = func(_ int, w http.ResponseWriter) { answer(w) }
			id, _ := identity(t)
			delegation := g.delegation(t, id, machinetoken.KubernetesProof(proofFile(t, "p")))

			_, err := delegation.Exchange(context.Background(), botGRN, "", proofJWK, jkt, "aud", []string{"s"})

			var failed *machinetoken.DelegationError
			require.ErrorAs(t, err, &failed)
			assert.False(t, failed.Refused(), "a token garam should not have issued is garam's failure, not a refusal")
		})
	}
}

func TestDelegation_DoesNotAskAgainWhenTheWorkloadProofIsRefused(t *testing.T) {
	g := newGaramServer(t)
	g.exchange = func(_ int, w http.ResponseWriter) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"invalid_client"}`))
	}
	id, _ := identity(t)
	delegation := g.delegation(t, id, machinetoken.KubernetesProof(proofFile(t, "p")))

	_, err := delegation.Exchange(context.Background(), botGRN, "", proofJWK, jkt, "aud", []string{"s"})

	require.Error(t, err)
	assert.Len(t, g.forms(), 1, "a new instance token does not mend a refused workload proof")
	assert.Equal(t, 1, g.instances)
}

func TestFileProof_ReadsTheTokenTheClusterKeepsFresh(t *testing.T) {
	path := proofFile(t, "first")
	proof := machinetoken.KubernetesProof(path)

	got, err := proof.Proof(context.Background())
	require.NoError(t, err)
	assert.Equal(t, machinetoken.Proof{Type: machinetoken.AssertionTypeKubernetes, Token: "first"}, got)

	require.NoError(t, os.WriteFile(path, []byte("second"), 0o600))
	got, err = proof.Proof(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "second", got.Token, "a token the cluster replaced is the one the next exchange presents")

	require.NoError(t, os.WriteFile(path, []byte(" \n"), 0o600))
	_, err = proof.Proof(context.Background())
	assert.Error(t, err, "an empty file is no proof")
	_, err = machinetoken.SPIFFEProof(path + ".missing").Proof(context.Background())
	assert.Error(t, err)

	require.NoError(t, os.WriteFile(path, []byte(strings.Repeat("a", 16<<10+1)), 0o600))
	_, err = proof.Proof(context.Background())
	assert.Error(t, err, "a file larger than a token is no proof")
	require.NoError(t, os.WriteFile(path, []byte(strings.Repeat("a", 16<<10)), 0o600))
	_, err = proof.Proof(context.Background())
	assert.NoError(t, err, "control: the largest a token may be")
}

func TestDelegation_SaysTheRunInTheAssertionAlone(t *testing.T) {
	const run = "0f1e2d3c-4b5a-4697-8877-665544332211"
	for name, asked := range map[string]string{"a run": run, "none": ""} {
		t.Run(name, func(t *testing.T) {
			g := newGaramServer(t)
			g.exchange = func(_ int, w http.ResponseWriter) {
				delegated{sub: ownerGRN, act: botGRN, jkt: jkt, run: asked}.answer(w, "DPoP", 600)
			}
			id, instance := identity(t)
			delegation := g.delegation(t, id, machinetoken.KubernetesProof(proofFile(t, "p")))

			_, err := delegation.Exchange(context.Background(), botGRN, asked, proofJWK, jkt, "aud", []string{"s"})

			require.NoError(t, err)
			form := g.forms()[0]
			parsed, err := jwt.ParseSigned(form["actor_token"][0], []jose.SignatureAlgorithm{jose.RS256})
			require.NoError(t, err)
			claims := map[string]any{}
			require.NoError(t, parsed.Claims(instance, &claims))
			if asked == "" {
				assert.NotContains(t, claims, "bot_run")
			} else {
				assert.Equal(t, run, claims["bot_run"])
			}
			assert.NotContains(t, form, "bot_run")
		})
	}
}

func TestDelegation_NamesWhyGaramRefusesARun(t *testing.T) {
	g := newGaramServer(t)
	g.exchange = func(_ int, w http.ResponseWriter) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"invalid_request","reason":"bot.run_over"}`))
	}
	id, _ := identity(t)

	_, err := g.delegation(t, id, machinetoken.KubernetesProof(proofFile(t, "p"))).
		Exchange(context.Background(), botGRN, "run-1", proofJWK, jkt, "aud", []string{"s"})

	var failed *machinetoken.DelegationError
	require.ErrorAs(t, err, &failed)
	assert.Equal(t, machinetoken.ReasonRunOver, failed.Reason)
	assert.Contains(t, err.Error(), machinetoken.ReasonRunOver)
	assert.Len(t, g.forms(), 1, "it is not asked again without the run")
}

func TestDelegation_RefusesATokenOfAnotherRunThanItAskedFor(t *testing.T) {
	const run = "run-1"
	for name, test := range map[string]struct{ asked, answered string }{
		"of none":          {run, ""},
		"of another":       {run, "run-2"},
		"of one not asked": {"", run},
	} {
		t.Run(name, func(t *testing.T) {
			g := newGaramServer(t)
			g.exchange = func(_ int, w http.ResponseWriter) {
				delegated{sub: ownerGRN, act: botGRN, jkt: jkt, run: test.answered}.answer(w, "DPoP", 600)
			}
			id, _ := identity(t)

			_, err := g.delegation(t, id, machinetoken.KubernetesProof(proofFile(t, "p"))).
				Exchange(context.Background(), botGRN, test.asked, proofJWK, jkt, "aud", []string{"s"})

			var failed *machinetoken.DelegationError
			require.ErrorAs(t, err, &failed)
			assert.False(t, failed.Refused())
		})
	}
}

func TestDelegation_SaysOnceOfEachBotThatGaramRefusesItForNamingNoRun(t *testing.T) {
	g := newGaramServer(t)
	g.exchange = func(_ int, w http.ResponseWriter) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"invalid_request","reason":"bot.no_run"}`))
	}
	id, _ := identity(t)
	var log bytes.Buffer
	source := machinetoken.NewSource(machinetoken.Config{Endpoint: g.server.URL, Identity: id, HTTP: g.server.Client()})
	delegation := machinetoken.NewDelegation(machinetoken.DelegationConfig{
		Endpoint: g.server.URL, Identity: id, Token: source.Token, Invalidate: source.Invalidate,
		Workload: machinetoken.KubernetesProof(proofFile(t, "p")), HTTP: g.server.Client(),
		Log: slog.New(slog.NewTextHandler(&log, nil)),
	})
	other := botGRN + "-two"

	for _, bot := range []string{botGRN, botGRN, other} {
		_, err := delegation.Exchange(context.Background(), bot, "", proofJWK, jkt, "aud", []string{"s"})
		require.Error(t, err)
	}

	assert.Equal(t, 1, strings.Count(log.String(), "bot="+botGRN+"\n"), log.String())
	assert.Equal(t, 1, strings.Count(log.String(), "bot="+other+"\n"), log.String())
}
