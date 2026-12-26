package reference_test

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"

	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/go-jose/go-jose/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/cluster-connection/v1alpha1/reference"
)

const (
	workloadIssuer  = "https://oidc.cluster.example"
	workloadSubject = "system:serviceaccount:garam:connector"
)

// delegation is a record holding a workload identity, with one Bot declared on it, and what its connector
// exchanges for that bot's token.
type delegation struct {
	h     *harness
	grn   reference.GRN
	token string
	bot   string
	// key is the one the bot's process holds.
	key *ecdsa.PrivateKey
	// The claims of the workload proof and of the actor assertion, and the rest of the form.
	workload, actor map[string]any
	form            url.Values
}

func newDelegation(t *testing.T) delegation {
	t.Helper()
	h := newHarness(t)
	grn := registerWithIdentity(h)
	id := h.declare(grn, "", bot("mira"))
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	d := delegation{h: h, grn: grn, token: h.exchange(grn, testKeys()[0]), bot: "grn:reference/iam/bot/" + id, key: key}
	d.workload = h.claims(grn, h.base+"/oauth/token")
	d.workload["iss"], d.workload["sub"] = workloadIssuer, workloadSubject
	d.actor = h.claims(grn, h.base+"/oauth/token")
	d.actor["sub"] = d.bot
	d.actor["cnf"] = map[string]any{"jwk": jose.JSONWebKey{Key: &key.PublicKey}}
	d.form = url.Values{
		"grant_type":            {"urn:ietf:params:oauth:grant-type:token-exchange"},
		"subject_token":         {d.token},
		"subject_token_type":    {"urn:ietf:params:oauth:token-type:access_token"},
		"actor_token_type":      {"urn:ietf:params:oauth:token-type:jwt"},
		"requested_token_type":  {"urn:ietf:params:oauth:token-type:jwt"},
		"client_assertion_type": {"urn:garam:params:oauth:client-assertion-type:kubernetes-service-account"},
		"audience":              {"https://garam.example/api"},
		"scope":                 {"iam:message.send"},
	}
	return d
}

// registerWithIdentity registers a record whose workload proves itself by the second test key.
func registerWithIdentity(h *harness) reference.GRN {
	h.t.Helper()
	token, grn := h.mint()
	body := registration(token, publicJWK(h.t, testKeys()[0]))
	body["workloadIdentity"] = map[string]any{
		"kind": "kubernetes", "issuer": workloadIssuer, "subject": workloadSubject,
		"jwks": jose.JSONWebKeySet{Keys: []jose.JSONWebKey{
			{Key: &testKeys()[1].PublicKey, KeyID: kid(h.t, testKeys()[1]), Use: "sig"},
		}},
	}
	got := h.post(regPath, "", body)
	require.Equal(h.t, http.StatusCreated, got.status, string(got.body))
	return grn
}

// send signs the two assertions as they stand and makes the exchange.
func (d delegation) send() answer {
	d.h.t.Helper()
	d.form.Set("client_assertion", signed(d.h.t, testKeys()[1], testKeys()[1], "JWT", d.workload))
	d.form.Set("actor_token", signed(d.h.t, testKeys()[0], testKeys()[0], "JWT", d.actor))
	return d.h.do(http.MethodPost, "/oauth/token", "", "application/x-www-form-urlencoded", []byte(d.form.Encode()))
}

func TestDelegation_AnswersATokenOfTheBotBoundToTheKeyItsAssertionCarries(t *testing.T) {
	d := newDelegation(t)

	got := d.send()

	require.Equal(t, http.StatusOK, got.status, string(got.body))
	body := got.json(t)
	assert.Equal(t, "DPoP", body["token_type"])
	assert.EqualValues(t, 600, body["expires_in"])
	parts := strings.Split(body["access_token"].(string), ".")
	require.Len(t, parts, 3)
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	require.NoError(t, err)
	var claims map[string]any
	require.NoError(t, json.Unmarshal(payload, &claims))
	sum, err := (&jose.JSONWebKey{Key: &d.key.PublicKey}).Thumbprint(crypto.SHA256)
	require.NoError(t, err)
	assert.Equal(t, map[string]any{"jkt": base64.RawURLEncoding.EncodeToString(sum)}, claims["cnf"])
	assert.Equal(t, map[string]any{"sub": d.bot}, claims["act"])
	assert.Equal(t, "https://garam.example/api", claims["aud"])
	assert.Equal(t, "iam:message.send", claims["scope"])
	assert.NotEmpty(t, claims["sub"])
}

func TestDelegation_RefusesWhatDoesNotHold(t *testing.T) {
	cases := map[string]struct {
		change func(d *delegation)
		status int
		code   string
	}{
		"AUTH-5: a bot of no declaration": {
			func(d *delegation) { d.actor["sub"] = "grn:reference/iam/bot/none" }, 400, "invalid_grant",
		},
		"AUTH-5: a bot placed on another record": {
			func(d *delegation) {
				other := d.h.register(testKeys()[1])
				d.actor["sub"] = "grn:reference/iam/bot/" + d.h.declare(other, "", bot("nils"))
			}, 400, "invalid_grant",
		},
		"an assertion of another client": {
			func(d *delegation) { d.actor["iss"] = "grn:reference/iam/instance/other" }, 400, "invalid_grant",
		},
		"an assertion that carries no key": {func(d *delegation) { delete(d.actor, "cnf") }, 400, "invalid_grant"},
		"a subject token that is not live": {
			func(d *delegation) { d.form.Set("subject_token", "none") }, 401, "invalid_token",
		},
		"WID-5: a proof of another issuer": {
			func(d *delegation) { d.workload["iss"] = "https://other.example" }, 401, "invalid_client",
		},
		"WID-5: a proof of another subject": {
			func(d *delegation) { d.workload["sub"] = "system:serviceaccount:garam:other" }, 401, "invalid_client",
		},
		"WID-5: a proof for another audience": {
			func(d *delegation) { d.workload["aud"] = "https://other.example" }, 401, "invalid_client",
		},
		"WID-5: an expired proof": {
			func(d *delegation) {
				now := d.h.clock.Now().Unix()
				d.workload["iat"], d.workload["exp"] = now-120, now-60
			}, 401, "invalid_client",
		},
		"WID-5: a proof that lives over an hour": {
			func(d *delegation) { d.workload["exp"] = d.h.clock.Now().Unix() + 3601 }, 401, "invalid_client",
		},
		"WID-5: the other kind's client_assertion_type": {
			func(d *delegation) {
				d.form.Set("client_assertion_type", "urn:ietf:params:oauth:client-assertion-type:jwt-spiffe")
			}, 401, "invalid_client",
		},
		"no audience": {func(d *delegation) { d.form.Del("audience") }, 400, "invalid_target"},
		"no scope":    {func(d *delegation) { d.form.Del("scope") }, 400, "invalid_scope"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			d := newDelegation(t)
			c.change(&d)
			got := d.send()
			assert.Equal(t, c.status, got.status, string(got.body))
			assert.Equal(t, c.code, got.json(t)["error"])
		})
	}
}

func TestDelegation_RefusesARecordThatHoldsNoIdentityAndAnAssertionSeenBefore(t *testing.T) {
	d := newDelegation(t)
	require.Equal(t, http.StatusOK, d.send().status, "control")

	replayed := d.send()
	assert.Equal(t, http.StatusBadRequest, replayed.status)
	assert.Equal(t, "invalid_grant", replayed.json(t)["error"])

	bare := newDelegation(t)
	grn := bare.h.register(testKeys()[0])
	bare.form.Set("subject_token", bare.h.exchange(grn, testKeys()[0]))
	got := bare.send()
	assert.Equal(t, http.StatusUnauthorized, got.status)
	assert.Equal(t, "invalid_client", got.json(t)["error"])
}
