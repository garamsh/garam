package v1alpha1_test

import (
	"crypto"
	"encoding/base64"
	"strings"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	connection "github.com/garamsh/garam/bot/api/cluster-connection/v1alpha1"
)

func tokenRequest() connection.ConnectionTokenRequest {
	return connection.ConnectionTokenRequest{
		Connection: "github", Bot: "b-1",
		Sandbox:   connection.Sandbox{Namespace: "garam-sandboxes", Name: "garam-mira-main", UID: "5d1c1c6e-2a3c-4a5e-9f1e-0e0c0d0b0a09"},
		Principal: "grn:acme/iam/bot/b-1",
		ProofKey:  &connection.ProofKey{Kty: "EC", Crv: "P-256", X: proofX, Y: proofY},
	}
}

// The public key of RFC 7638 §3.1's example is RSA; these are the P-256 point of RFC 7515 Appendix A.3's key.
const (
	proofX = "f83OJ3D2xF1Bg8vub9tLe1gHMzV76e8Tus9uPHvRVEU"
	proofY = "x_FEzRu9m36HLN_tue659LNpXW6pCyStikYjKIWI5a0"
)

func TestProofKeyThumbprint_RFC7638(t *testing.T) {
	// The thumbprint is the one an independent implementation of RFC 7638 computes for the same key.
	key := connection.ProofKey{Kty: "EC", Crv: "P-256", X: proofX, Y: proofY}
	var parsed jose.JSONWebKey
	require.NoError(t, parsed.UnmarshalJSON([]byte(`{"kty":"EC","crv":"P-256","x":"`+proofX+`","y":"`+proofY+`"}`)))
	sum, err := parsed.Thumbprint(crypto.SHA256)
	require.NoError(t, err)
	assert.Equal(t, base64.RawURLEncoding.EncodeToString(sum), key.Thumbprint())
}

func TestParseProofKey_CTOK7(t *testing.T) {
	good := `{"crv":"P-256","kty":"EC","x":"` + proofX + `","y":"` + proofY + `"}`
	key, err := connection.ParseProofKey([]byte(good))
	assert.NoError(t, err)
	assert.Equal(t, proofX, key.X)
	for name, raw := range map[string]string{
		"not an object":    `[]`,
		"a private member": `{"crv":"P-256","kty":"EC","x":"` + proofX + `","y":"` + proofY + `","d":"AA"}`,
		"a missing member": `{"crv":"P-256","kty":"EC","x":"` + proofX + `"}`,
		"an RSA key":       `{"kty":"RSA","n":"AQAB","e":"AQAB"}`,
	} {
		t.Run(name, func(t *testing.T) {
			_, err := connection.ParseProofKey([]byte(raw))
			assert.ErrorIs(t, err, connection.ErrConnectionTokenRequest)
		})
	}
}

func TestUserAgentCommentOf_CTOK8(t *testing.T) {
	comment, ok := connection.UserAgentCommentOf("grn:acme/iam/bot/b-1", "grn:acme/iam/user/mira")
	assert.True(t, ok)
	assert.Equal(t, "bot grn:acme/iam/bot/b-1; owner grn:acme/iam/user/mira", comment)
	_, ok = connection.UserAgentCommentOf("grn:acme/iam/bot/b-1", "grn:acme/iam/user/m(ira")
	assert.False(t, ok, "an owner with a parenthesis sends no comment, and not the bot's part alone")
	_, ok = connection.UserAgentCommentOf("grn:acme/iam/bot/b-1", "")
	assert.False(t, ok)
}

func TestCheckConnectionTokenRequest_CTOK1(t *testing.T) {
	assert.NoError(t, connection.CheckConnectionTokenRequest(tokenRequest()), "control: a request CTOK-1 admits")
	for name, change := range map[string]func(*connection.ConnectionTokenRequest){
		"no connection":            func(r *connection.ConnectionTokenRequest) { r.Connection = "" },
		"a connection with space":  func(r *connection.ConnectionTokenRequest) { r.Connection = "git hub" },
		"a connection too long":    func(r *connection.ConnectionTokenRequest) { r.Connection = strings.Repeat("a", 254) },
		"no bot":                   func(r *connection.ConnectionTokenRequest) { r.Bot = "" },
		"a bot with a slash":       func(r *connection.ConnectionTokenRequest) { r.Bot = "b/1" },
		"a namespace not a label":  func(r *connection.ConnectionTokenRequest) { r.Sandbox.Namespace = "Garam" },
		"a name not a subdomain":   func(r *connection.ConnectionTokenRequest) { r.Sandbox.Name = "-x" },
		"no uid":                   func(r *connection.ConnectionTokenRequest) { r.Sandbox.UID = "" },
		"no principal":             func(r *connection.ConnectionTokenRequest) { r.Principal = "" },
		"a principal too long":     func(r *connection.ConnectionTokenRequest) { r.Principal = strings.Repeat("p", 1025) },
		"a principal with control": func(r *connection.ConnectionTokenRequest) { r.Principal = "grn:acme\n" },
		"a principal not UTF-8":    func(r *connection.ConnectionTokenRequest) { r.Principal = "\xff" },
		"a proof key of RSA":       func(r *connection.ConnectionTokenRequest) { r.ProofKey.Kty = "RSA" },
		"a proof key on P-384":     func(r *connection.ConnectionTokenRequest) { r.ProofKey.Crv = "P-384" },
		"a short coordinate":       func(r *connection.ConnectionTokenRequest) { r.ProofKey.X = r.ProofKey.X[:10] },
		"a padded coordinate":      func(r *connection.ConnectionTokenRequest) { r.ProofKey.Y += "=" },
	} {
		t.Run(name, func(t *testing.T) {
			r := tokenRequest()
			change(&r)
			assert.ErrorIs(t, connection.CheckConnectionTokenRequest(r), connection.ErrConnectionTokenRequest)
		})
	}
}

func TestCheckConnectionToken_CTOK4(t *testing.T) {
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	token := func() connection.ConnectionToken {
		return connection.ConnectionToken{
			AccessToken: "gho_stand-in", ExpiresAt: now.Add(time.Hour), Hosts: []string{"api.github.com", "*.githubusercontent.com:443"},
			Header: connection.ConnectionTokenHeader{Name: "Authorization", Scheme: "Bearer"},
		}
	}
	assert.NoError(t, connection.CheckConnectionToken(token(), now), "control: an answer CTOK-4 admits")
	noScheme := token()
	noScheme.Header.Scheme = ""
	assert.NoError(t, connection.CheckConnectionToken(noScheme, now), "an empty scheme puts the token alone")
	bound := token()
	bound.TokenType, bound.UserAgentComment = "dpop", "bot grn:acme/iam/bot/b-1; owner grn:acme/iam/user/mira"
	assert.NoError(t, connection.CheckConnectionToken(bound, now), "a token type is read without case")
	for name, change := range map[string]func(*connection.ConnectionToken){
		"no token":                func(c *connection.ConnectionToken) { c.AccessToken = "" },
		"a token with a space":    func(c *connection.ConnectionToken) { c.AccessToken = "a b" },
		"an expiry not after now": func(c *connection.ConnectionToken) { c.ExpiresAt = now },
		"no host":                 func(c *connection.ConnectionToken) { c.Hosts = nil },
		"too many hosts":          func(c *connection.ConnectionToken) { c.Hosts = make([]string, 257) },
		"an empty host":           func(c *connection.ConnectionToken) { c.Hosts = []string{""} },
		"a header not a field":    func(c *connection.ConnectionToken) { c.Header.Name = "Auth orization" },
		"a scheme with a space":   func(c *connection.ConnectionToken) { c.Header.Scheme = "Bear er" },
		"a token type of mTLS":    func(c *connection.ConnectionToken) { c.TokenType = "mTLS" },
		"a comment with a paren":  func(c *connection.ConnectionToken) { c.UserAgentComment = "bot (x)" },
		"a comment with a slash":  func(c *connection.ConnectionToken) { c.UserAgentComment = `bot \x` },
		"a comment two spaces":    func(c *connection.ConnectionToken) { c.UserAgentComment = "bot  x" },
		"a comment too long":      func(c *connection.ConnectionToken) { c.UserAgentComment = strings.Repeat("a", 257) },
		"a comment with a tab":    func(c *connection.ConnectionToken) { c.UserAgentComment = "bot\tx" },
	} {
		t.Run(name, func(t *testing.T) {
			c := token()
			change(&c)
			assert.ErrorIs(t, connection.CheckConnectionToken(c, now), connection.ErrConnectionToken)
		})
	}
}
