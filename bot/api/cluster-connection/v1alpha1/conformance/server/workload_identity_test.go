//go:build conformance

package server

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/cluster-connection/v1alpha1/conformance/internal/wire"
)

// workloadIdentity is a kubernetes identity (WID-1) holding a fresh EC key under each kid named.
func workloadIdentity(t *testing.T, kids ...string) map[string]any {
	t.Helper()
	set := jose.JSONWebKeySet{}
	for _, kid := range kids {
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		require.NoError(t, err)
		set.Keys = append(set.Keys, jose.JSONWebKey{Key: &key.PublicKey, KeyID: kid, Algorithm: "ES256", Use: "sig"})
	}
	raw, err := json.Marshal(set)
	require.NoError(t, err)
	var jwks map[string]any
	require.NoError(t, json.Unmarshal(raw, &jwks))
	return map[string]any{"kind": "kubernetes", "issuer": "https://oidc.cluster.example",
		"subject": "system:serviceaccount:garam:connector", "jwks": jwks}
}

// spiffeIdentity is a spiffe identity (WID-1) holding one fresh EC key.
func spiffeIdentity(t *testing.T) map[string]any {
	t.Helper()
	id := workloadIdentity(t, "bundle-1")
	id["kind"], id["issuer"], id["subject"] = "spiffe", "spiffe://cluster.example", "spiffe://cluster.example/ns/garam/sa/connector"
	return id
}

// heldIdentity is the identity the fixture says record holds, nil for none.
func heldIdentity(t *testing.T, cluster string) map[string]any {
	t.Helper()
	got := target.Fix(t, "workload-identity", cluster)
	held, _ := got["workloadIdentity"].(map[string]any)
	return held
}

// assertSameIdentity holds got to want's kind, issuer and subject and the kids of its key set, in order.
func assertSameIdentity(t *testing.T, want, got map[string]any) {
	t.Helper()
	require.NotNil(t, got, "an identity is held")
	for _, member := range []string{"kind", "issuer", "subject"} {
		assert.Equal(t, want[member], got[member], member)
	}
	kids := func(id map[string]any) []any {
		var out []any
		jwks, _ := id["jwks"].(map[string]any)
		keys, _ := jwks["keys"].([]any)
		for _, key := range keys {
			k, _ := key.(map[string]any)
			out = append(out, k["kid"])
		}
		return out
	}
	assert.Equal(t, kids(want), kids(got), "jwks")
}

// identityRequest is WID-2's request for record, signed by key, carrying id, its claims changed by change.
func identityRequest(t *testing.T, record wire.Record, key *rsa.PrivateKey, id map[string]any,
	change ...func(map[string]any)) map[string]any {
	t.Helper()
	claims := record.Claims(target.BaseURL + wire.WorkloadIdentityPath)
	claims["workloadIdentity"] = id
	for _, c := range change {
		c(claims)
	}
	return map[string]any{"authorization": wire.Signed(t, key, key, "workload-identity+jwt", claims)}
}

// putIdentity sends body to WID-2's route.
func putIdentity(t *testing.T, bearer string, body map[string]any) wire.Answer {
	t.Helper()
	encoded, err := json.Marshal(body)
	require.NoError(t, err)
	return target.Do(t, http.MethodPut, wire.WorkloadIdentityPath, bearer, "application/json", encoded)
}

func keepsRegisteredWorkloadIdentity(t *testing.T) {
	sent := spiffeIdentity(t)
	token, cluster := target.Mint(t)
	body := wire.Registration(t, token, wire.Key(t))
	body["workloadIdentity"] = sent
	got := target.Register(t, body)
	require.Equal(t, http.StatusCreated, got.Status, string(got.Body))
	assertSameIdentity(t, sent, heldIdentity(t, cluster))

	again, _ := target.Mint(t, "--cluster", cluster)
	target.RegisterKey(t, again, wire.Key(t))
	assert.Nil(t, heldIdentity(t, cluster), "REG-9: a registration with none leaves none")
}

func refusesMalformedRegisteredWorkloadIdentity(t *testing.T) {
	token, cluster := target.Mint(t)
	body := wire.Registration(t, token, wire.Key(t))
	id := workloadIdentity(t, "k1")
	id["issuer"] = "http://oidc.cluster.example"
	body["workloadIdentity"] = id

	got := target.Register(t, body)

	assert.Equal(t, http.StatusBadRequest, got.Status, string(got.Body))
	assert.Equal(t, "invalid_request", got.ErrorCode(t))
	again := target.Register(t, wire.Registration(t, token, wire.Key(t)))
	assert.Equal(t, http.StatusUnauthorized, again.Status, "REG-3: the token is spent: %s", again.Body)
	assert.Nil(t, heldIdentity(t, cluster))
}

func replacesSignedIdentity(t *testing.T) {
	record, bearer := target.Connect(t)
	first := workloadIdentity(t, "old")

	got := putIdentity(t, bearer, identityRequest(t, record, record.Key, first))

	require.Equal(t, http.StatusOK, got.Status, string(got.Body))
	answered, _ := got.JSON(t)["workloadIdentity"].(map[string]any)
	assertSameIdentity(t, first, answered)
	assertSameIdentity(t, first, heldIdentity(t, record.Cluster))

	overlap := workloadIdentity(t, "old", "new")
	got = putIdentity(t, bearer, identityRequest(t, record, record.Key, overlap))
	require.Equal(t, http.StatusOK, got.Status, string(got.Body))
	assertSameIdentity(t, overlap, heldIdentity(t, record.Cluster))
}

func acceptsEightLargeKeys(t *testing.T) {
	record, bearer := target.Connect(t)
	set := jose.JSONWebKeySet{}
	for i := range 8 {
		key, err := rsa.GenerateKey(rand.Reader, 4096)
		require.NoError(t, err)
		set.Keys = append(set.Keys, jose.JSONWebKey{Key: &key.PublicKey, KeyID: "rsa-" + string(rune('a'+i)),
			Algorithm: "RS256", Use: "sig"})
	}
	raw, err := json.Marshal(set)
	require.NoError(t, err)
	id := workloadIdentity(t)
	var jwks map[string]any
	require.NoError(t, json.Unmarshal(raw, &jwks))
	id["jwks"] = jwks

	got := putIdentity(t, bearer, identityRequest(t, record, record.Key, id))

	require.Equal(t, http.StatusOK, got.Status, "WID-2: eight 4096-bit keys fit 16 KiB: %s", got.Body)
	assertSameIdentity(t, id, heldIdentity(t, record.Cluster))
}

func refusesUnprovedIdentity(t *testing.T) {
	cases := map[string]func(record wire.Record, id map[string]any) map[string]any{
		"no authorization: the bearer token alone": func(wire.Record, map[string]any) map[string]any {
			return map[string]any{}
		},
		"signed by a key not on the record": func(record wire.Record, id map[string]any) map[string]any {
			return identityRequest(t, record, wire.Key(t), id)
		},
		"for another audience": func(record wire.Record, id map[string]any) map[string]any {
			return identityRequest(t, record, record.Key, id, func(c map[string]any) { c["aud"] = record.TokenURL })
		},
		"expired": func(record wire.Record, id map[string]any) map[string]any {
			return identityRequest(t, record, record.Key, id, func(c map[string]any) {
				c["iat"], c["exp"] = time.Now().Unix()-180, time.Now().Unix()-120
			})
		},
		"iss not the client": func(record wire.Record, id map[string]any) map[string]any {
			return identityRequest(t, record, record.Key, id, func(c map[string]any) { c["iss"] = "grn:other/iam/instance/0" })
		},
		"sub not the client": func(record wire.Record, id map[string]any) map[string]any {
			return identityRequest(t, record, record.Key, id, func(c map[string]any) { c["sub"] = "grn:other/iam/instance/0" })
		},
		"living past 60 seconds": func(record wire.Record, id map[string]any) map[string]any {
			return identityRequest(t, record, record.Key, id, func(c map[string]any) {
				c["exp"] = c["iat"].(int64) + 61
			})
		},
		"without a jti": func(record wire.Record, id map[string]any) map[string]any {
			return identityRequest(t, record, record.Key, id, func(c map[string]any) { delete(c, "jti") })
		},
		"of the wrong typ": func(record wire.Record, id map[string]any) map[string]any {
			claims := record.Claims(target.BaseURL + wire.WorkloadIdentityPath)
			claims["workloadIdentity"] = id
			return map[string]any{"authorization": wire.Signed(t, record.Key, record.Key, "key-rotation+jwt", claims)}
		},
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			record, bearer := target.Connect(t)
			id := workloadIdentity(t, "k1")

			got := putIdentity(t, bearer, body(record, id))

			assert.Equal(t, http.StatusBadRequest, got.Status, string(got.Body))
			assert.Equal(t, "invalid_proof", got.ErrorCode(t))
			assert.Nil(t, heldIdentity(t, record.Cluster), "nothing unproved is held")
			control := putIdentity(t, bearer, identityRequest(t, record, record.Key, id))
			assert.Equal(t, http.StatusOK, control.Status, "control: proved: %s", control.Body)
		})
	}
}

// refusesIdentityByRetiredKey retires a key the one way a black box can: by registering the record again,
// which withdraws every key it held (REG-6).
func refusesIdentityByRetiredKey(t *testing.T) {
	first, _ := target.Connect(t)
	token, _ := target.Mint(t, "--cluster", first.Cluster)
	second := target.RegisterKey(t, token, wire.Key(t))
	bearer := target.Exchange(t, second, second.Key)
	id := workloadIdentity(t, "k1")

	got := putIdentity(t, bearer, identityRequest(t, second, first.Key, id))

	assert.Equal(t, http.StatusBadRequest, got.Status, string(got.Body))
	assert.Equal(t, "invalid_proof", got.ErrorCode(t))
	assert.Nil(t, heldIdentity(t, second.Cluster), "nothing a retired key signed is held")
	control := putIdentity(t, bearer, identityRequest(t, second, second.Key, id))
	assert.Equal(t, http.StatusOK, control.Status, "control: the live key: %s", control.Body)
}

func refusesReplayedIdentity(t *testing.T) {
	record, bearer := target.Connect(t)
	body := identityRequest(t, record, record.Key, workloadIdentity(t, "k1"))
	require.Equal(t, http.StatusOK, putIdentity(t, bearer, body).Status, "control: first use")

	got := putIdentity(t, bearer, body)

	assert.Equal(t, http.StatusBadRequest, got.Status, "the same jti twice: %s", got.Body)
	assert.Equal(t, "invalid_proof", got.ErrorCode(t))
}

func refusesMalformedIdentity(t *testing.T) {
	for name, change := range map[string]func(map[string]any){
		"another kind":                        func(id map[string]any) { id["kind"] = "x509" },
		"an http issuer":                      func(id map[string]any) { id["issuer"] = "http://oidc.cluster.example" },
		"a subject that is no ServiceAccount": func(id map[string]any) { id["subject"] = "connector" },
		"no keys":                             func(id map[string]any) { id["jwks"] = map[string]any{"keys": []any{}} },
	} {
		t.Run(name, func(t *testing.T) {
			record, bearer := target.Connect(t)
			id := workloadIdentity(t, "k1")
			change(id)

			got := putIdentity(t, bearer, identityRequest(t, record, record.Key, id))

			assert.Equal(t, http.StatusBadRequest, got.Status, string(got.Body))
			assert.Equal(t, "invalid_request", got.ErrorCode(t))
			assert.Nil(t, heldIdentity(t, record.Cluster))
		})
	}
	record, bearer := target.Connect(t)
	padded := identityRequest(t, record, record.Key, workloadIdentity(t, "k1"),
		func(c map[string]any) { c["pad"] = strings.Repeat("a", 16<<10) })
	got := putIdentity(t, bearer, padded)
	assert.Equal(t, http.StatusBadRequest, got.Status, "an authorization over 16 KiB: %s", got.Body)
	assert.Equal(t, "invalid_request", got.ErrorCode(t))

	nine := make([]string, 9)
	for i := range nine {
		nine[i] = string(rune('a' + i))
	}
	got = putIdentity(t, bearer, identityRequest(t, record, record.Key, workloadIdentity(t, nine...)))
	assert.Equal(t, "invalid_request", got.ErrorCode(t), "nine keys: %s", got.Body)
}
