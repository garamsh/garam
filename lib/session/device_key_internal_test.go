package session

import (
	"fmt"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNormalizeURL_LowercasesSchemeAndHostDropsDefaultPortQueryAndFragment(t *testing.T) {
	tests := map[string]string{
		"HTTPS://Example.COM:443/api/oauth/token?a=b#frag": "https://example.com/api/oauth/token",
		"http://EXAMPLE.com:80/api/oauth/token":            "http://example.com/api/oauth/token",
		"https://example.com:8443/api/oauth/token?":        "https://example.com:8443/api/oauth/token",
		"http://127.0.0.1:45755/api/oauth/token":           "http://127.0.0.1:45755/api/oauth/token",
		"https://[::1]:443/Api/Token":                      "https://[::1]/Api/Token",
		"http://[::1]:9/t":                                 "http://[::1]:9/t",
		"https://example.com:80/t":                         "https://example.com:80/t",
	}
	for in, want := range tests {
		t.Run(in, func(t *testing.T) {
			got, err := normalizeURL(in)
			require.NoError(t, err)
			assert.Equal(t, want, got)
		})
	}
	_, err := normalizeURL("/api/oauth/token")
	assert.Error(t, err)
}

func TestProof_NamesTheNormalizedURLAndEachProofHasAJTIOfItsOwn(t *testing.T) {
	key, _, err := newDeviceKey()
	require.NoError(t, err)
	now := time.Unix(1_800_000_000, 0)
	jtis := map[string]bool{}
	for range 50 {
		signed, err := proof(key, "HTTPS://Example.com:443/api/oauth/token?x=1#y", "n1", now)
		require.NoError(t, err)
		parsed, err := jwt.ParseSigned(signed, []jose.SignatureAlgorithm{jose.ES256})
		require.NoError(t, err)
		var claims map[string]any
		require.NoError(t, parsed.Claims(&key.PublicKey, &claims))
		assert.Equal(t, "https://example.com/api/oauth/token", claims["htu"])
		assert.Equal(t, "n1", claims["nonce"])
		jtis[fmt.Sprint(claims["jti"])] = true
	}
	assert.Len(t, jtis, 50, "no two proofs share a jti")
}
