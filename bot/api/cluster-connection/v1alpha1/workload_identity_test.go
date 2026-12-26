package v1alpha1_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/go-jose/go-jose/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	connection "github.com/garamsh/garam/bot/api/cluster-connection/v1alpha1"
)

// keySet is keys as a JWK Set, the i-th key's kid kid<i>.
func keySet(t *testing.T, keys ...any) json.RawMessage {
	t.Helper()
	set := jose.JSONWebKeySet{}
	for i, key := range keys {
		set.Keys = append(set.Keys, jose.JSONWebKey{Key: key, KeyID: fmt.Sprintf("kid%d", i), Use: "sig"})
	}
	raw, err := json.Marshal(set)
	require.NoError(t, err)
	return raw
}

func rsaKey(t *testing.T, bits int) *rsa.PrivateKey {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, bits)
	require.NoError(t, err)
	return key
}

func ecKey(t *testing.T, curve elliptic.Curve) *ecdsa.PrivateKey {
	t.Helper()
	key, err := ecdsa.GenerateKey(curve, rand.Reader)
	require.NoError(t, err)
	return key
}

func serviceAccountIdentity(jwks json.RawMessage) connection.WorkloadIdentity {
	return connection.WorkloadIdentity{Kind: connection.WorkloadKindKubernetes, Issuer: "https://oidc.cluster.example",
		Subject: "system:serviceaccount:garam:connector", JWKS: jwks}
}

func spiffeIdentity(jwks json.RawMessage) connection.WorkloadIdentity {
	return connection.WorkloadIdentity{Kind: connection.WorkloadKindSPIFFE, Issuer: "spiffe://cluster.example",
		Subject: "spiffe://cluster.example/ns/garam/sa/connector", JWKS: jwks}
}

func TestCheckWorkloadIdentity_TakesEitherKindWithUpToEightKeys(t *testing.T) {
	rsaPublic, ecPublic := &rsaKey(t, 2048).PublicKey, &ecKey(t, elliptic.P256()).PublicKey
	assert.NoError(t, connection.CheckWorkloadIdentity(serviceAccountIdentity(keySet(t, rsaPublic))))
	assert.NoError(t, connection.CheckWorkloadIdentity(spiffeIdentity(keySet(t, ecPublic, rsaPublic))))
	eight := make([]any, connection.MaxWorkloadKeys)
	for i := range eight {
		eight[i] = &ecKey(t, elliptic.P384()).PublicKey
	}
	assert.NoError(t, connection.CheckWorkloadIdentity(serviceAccountIdentity(keySet(t, eight...))))
}

func TestCheckWorkloadIdentity_RefusesWhatDoesNotReadAsWID1(t *testing.T) {
	public := keySet(t, &rsaKey(t, 2048).PublicKey)
	nine := make([]any, connection.MaxWorkloadKeys+1)
	for i := range nine {
		nine[i] = &ecKey(t, elliptic.P256()).PublicKey
	}
	twice, err := json.Marshal(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{
		{Key: &ecKey(t, elliptic.P256()).PublicKey, KeyID: "same"},
		{Key: &ecKey(t, elliptic.P256()).PublicKey, KeyID: "same"}}})
	require.NoError(t, err)
	noKID, err := json.Marshal(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &ecKey(t, elliptic.P256()).PublicKey}}})
	require.NoError(t, err)
	encrypting, err := json.Marshal(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{
		{Key: &ecKey(t, elliptic.P256()).PublicKey, KeyID: "enc", Use: "enc"}}})
	require.NoError(t, err)
	change := func(base connection.WorkloadIdentity, f func(*connection.WorkloadIdentity)) connection.WorkloadIdentity {
		f(&base)
		return base
	}
	sa, sv := serviceAccountIdentity(public), spiffeIdentity(public)
	for name, id := range map[string]connection.WorkloadIdentity{
		"another kind":             change(sa, func(i *connection.WorkloadIdentity) { i.Kind = "x509" }),
		"an http issuer":           change(sa, func(i *connection.WorkloadIdentity) { i.Issuer = "http://oidc.cluster.example" }),
		"an issuer with a query":   change(sa, func(i *connection.WorkloadIdentity) { i.Issuer += "?a=b" }),
		"an issuer with a user":    change(sa, func(i *connection.WorkloadIdentity) { i.Issuer = "https://u@oidc.cluster.example" }),
		"a subject not an SA":      change(sa, func(i *connection.WorkloadIdentity) { i.Subject = "connector" }),
		"an SA of upper case":      change(sa, func(i *connection.WorkloadIdentity) { i.Subject = "system:serviceaccount:Garam:c" }),
		"a trust domain with path": change(sv, func(i *connection.WorkloadIdentity) { i.Issuer = "spiffe://cluster.example/ns" }),
		"a trust domain with port": change(sv, func(i *connection.WorkloadIdentity) {
			i.Issuer, i.Subject = "spiffe://cluster.example:8443", "spiffe://cluster.example:8443/a"
		}),
		"an upper case domain": change(sv, func(i *connection.WorkloadIdentity) {
			i.Issuer, i.Subject = "spiffe://Cluster.example", "spiffe://Cluster.example/a"
		}),
		"an ID in another domain": change(sv, func(i *connection.WorkloadIdentity) { i.Subject = "spiffe://other.example/a" }),
		"an ID with no path":      change(sv, func(i *connection.WorkloadIdentity) { i.Subject = i.Issuer }),
		"an ID ending in /":       change(sv, func(i *connection.WorkloadIdentity) { i.Subject += "/" }),
		"no keys":                 serviceAccountIdentity(json.RawMessage(`{"keys":[]}`)),
		"no key set":              serviceAccountIdentity(json.RawMessage(`[]`)),
		"nine keys":               serviceAccountIdentity(keySet(t, nine...)),
		"a kid twice":             serviceAccountIdentity(twice),
		"a key with no kid":       serviceAccountIdentity(noKID),
		"a key for encryption":    serviceAccountIdentity(encrypting),
		"a private key":           serviceAccountIdentity(keySet(t, ecKey(t, elliptic.P256()))),
		"an RSA key under 2048":   serviceAccountIdentity(keySet(t, &rsaKey(t, 1024).PublicKey)),
		"an EC key on P-521":      serviceAccountIdentity(keySet(t, &ecKey(t, elliptic.P521()).PublicKey)),
		"a symmetric key":         serviceAccountIdentity(keySet(t, []byte("0123456789abcdef0123456789abcdef"))),
	} {
		assert.ErrorIs(t, connection.CheckWorkloadIdentity(id), connection.ErrWorkloadIdentity, name)
	}
}
