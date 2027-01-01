package session_test

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"testing"

	"github.com/go-jose/go-jose/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/session"
)

// proofKey is a gateway's proof key: its public half as a JWK.
func proofKey(t *testing.T) json.RawMessage {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	raw, err := jose.JSONWebKey{Key: &key.PublicKey}.MarshalJSON()
	require.NoError(t, err)
	return raw
}

func TestExchangeForBot_SignsTheAssertionWithTheSessionKeyAndBindsTheTokenToTheProofKey(t *testing.T) {
	s, issuer := vaultSession(t, session.NewMemoryVault())
	jwk := proofKey(t)

	got, err := s.ExchangeForBot(t.Context(), "grn:acme/iam/bot/ann", "", jwk, "codehub", []string{"read", "write"})

	require.NoError(t, err)
	assert.Equal(t, "DPoP", got.TokenType)
	assert.Equal(t, 600, int(got.ExpiresIn.Seconds()))
	require.Len(t, issuer.Exchanges, 1)
	assert.Equal(t, "grn:acme/iam/bot/ann", issuer.Exchanges[0].Bot)
	assert.Equal(t, "codehub", issuer.Exchanges[0].Audience)
	assert.Equal(t, []string{"read", "write"}, issuer.Exchanges[0].Scope)
	var key jose.JSONWebKey
	require.NoError(t, key.UnmarshalJSON(jwk))
	sum, err := key.Thumbprint(crypto.SHA256)
	require.NoError(t, err)
	assert.Equal(t, base64.RawURLEncoding.EncodeToString(sum), issuer.Exchanges[0].Bound, "the delegated token is bound to the proof key, not the session key")
}

func TestExchangeForBot_RefusesAProofKeyThatIsNotAPublicP256Key(t *testing.T) {
	s, issuer := vaultSession(t, session.NewMemoryVault())
	private, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	require.NoError(t, err)
	p384, err := jose.JSONWebKey{Key: &private.PublicKey}.MarshalJSON()
	require.NoError(t, err)
	p256private, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	withPrivate, err := jose.JSONWebKey{Key: p256private}.MarshalJSON()
	require.NoError(t, err)

	for name, jwk := range map[string]json.RawMessage{"P-384": p384, "private": withPrivate, "not a key": json.RawMessage(`{}`)} {
		_, err := s.ExchangeForBot(t.Context(), "grn:acme/iam/bot/ann", "", jwk, "codehub", []string{"read"})
		require.Error(t, err, name)
	}
	assert.Empty(t, issuer.Exchanges, "nothing is sent for a key garam would refuse")
}

func TestExchangeForBot_ReportsTheEndpointsRefusalWithItsStatusAndCode(t *testing.T) {
	s, issuer := vaultSession(t, session.NewMemoryVault())
	jwk := proofKey(t)
	_, err := s.ExchangeForBot(t.Context(), "grn:acme/iam/bot/ann", "", jwk, "codehub", nil)

	var refused *session.ExchangeRefusal
	require.ErrorAs(t, err, &refused, "the issuer takes no exchange without a scope")
	assert.Equal(t, 400, refused.Status)
	assert.Equal(t, "invalid_request", refused.Code)
	assert.Empty(t, issuer.Exchanges)
}

func TestExchangeForBot_SendsTheKeyAsItParsedAndNotTheBytesTheCallerHeld(t *testing.T) {
	s, issuer := vaultSession(t, session.NewMemoryVault())
	var members map[string]any
	require.NoError(t, json.Unmarshal(proofKey(t), &members))
	members["note"] = "not a member the exchange uses"
	members["use"] = "sig"
	loose, err := json.MarshalIndent(members, "  ", "\t")
	require.NoError(t, err)

	_, err = s.ExchangeForBot(t.Context(), "grn:acme/iam/bot/ann", "", loose, "codehub", []string{"read"})

	require.NoError(t, err)
	require.Len(t, issuer.Exchanges, 1)
	var sent map[string]any
	require.NoError(t, json.Unmarshal(issuer.Exchanges[0].JWK, &sent))
	assert.NotContains(t, sent, "note", "a member of the caller's bytes the key does not hold")
	assert.NotContains(t, string(issuer.Exchanges[0].JWK), "\n", "no whitespace of the caller's")
	assert.Equal(t, "EC", sent["kty"])
	assert.Equal(t, "P-256", sent["crv"])
}

func TestExchangeForBot_ClaimsTheRunTheTokenActsIn(t *testing.T) {
	s, issuer := vaultSession(t, session.NewMemoryVault())

	_, err := s.ExchangeForBot(t.Context(), "grn:acme/iam/bot/ann", "run-1", proofKey(t), "codehub", []string{"read"})
	require.NoError(t, err)
	_, err = s.ExchangeForBot(t.Context(), "grn:acme/iam/bot/ann", "", proofKey(t), "codehub", []string{"read"})
	require.NoError(t, err)

	require.Len(t, issuer.Exchanges, 2)
	assert.Equal(t, "run-1", issuer.Exchanges[0].Run)
	assert.Empty(t, issuer.Exchanges[1].Run)
}
