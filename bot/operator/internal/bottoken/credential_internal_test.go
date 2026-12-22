package bottoken

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/operator/internal/keypins"
)

type oneIssuer struct{ keys jose.JSONWebKeySet }

func (o oneIssuer) Keys(context.Context) (Issuer, error) {
	return Issuer{URL: "https://issuer.invalid", Keys: o.keys}, nil
}

// signCredential is a credential of the Bot team/mira signed with key.
func signCredential(t *testing.T, algorithm jose.SignatureAlgorithm, key any) string {
	t.Helper()
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: algorithm, Key: key},
		(&jose.SignerOptions{}).WithHeader("kid", string(algorithm)))
	require.NoError(t, err)
	raw, err := jwt.Signed(signer).Claims(jwt.Claims{
		Issuer: "https://issuer.invalid", Subject: serviceAccountPrefix + "team:mira", Audience: jwt.Audience{DefaultAudience},
		IssuedAt: jwt.NewNumericDate(time.Now()), Expiry: jwt.NewNumericDate(time.Now().Add(10 * time.Minute)),
		ID: rand.Text(),
	}).Claims(map[string]any{"kubernetes.io": map[string]any{
		"namespace": "team", "pod": map[string]string{"name": "mira-0", "uid": "pod-uid"},
		"serviceaccount": map[string]string{"name": "mira", "uid": "sa-uid"},
	}}).Serialize()
	require.NoError(t, err)
	return raw
}

// spareBits is encoded with a bit set that its base64url leaves unused, which decodes to the same bytes.
func spareBits(t *testing.T, encoded string) string {
	t.Helper()
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
	require.NotZero(t, len(encoded)%4, "the encoding leaves no bit unused")
	last := strings.IndexByte(alphabet, encoded[len(encoded)-1])
	return encoded[:len(encoded)-1] + string(alphabet[last|1])
}

// A credential is one credential however its text is encoded, so its pin holds for each (CRED-3).
func TestCredentials_APinHoldsHoweverTheCredentialIsEncoded(t *testing.T) {
	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	ecKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	keys := oneIssuer{jose.JSONWebKeySet{Keys: []jose.JSONWebKey{
		{Key: &rsaKey.PublicKey, KeyID: string(jose.RS256), Algorithm: string(jose.RS256), Use: "sig"},
		{Key: &ecKey.PublicKey, KeyID: string(jose.ES256), Algorithm: string(jose.ES256), Use: "sig"},
	}}}
	rs, es := signCredential(t, jose.RS256, rsaKey), signCredential(t, jose.ES256, ecKey)

	for name, test := range map[string]struct {
		raw     string
		another func(parts []string)
	}{
		"unused bits of the signature": {rs, func(parts []string) { parts[2] = spareBits(t, parts[2]) }},
		"line breaks":                  {rs, func(parts []string) { parts[1] = parts[1][:8] + "\r\n" + parts[1][8:] }},
		"the other ES256 signature": {es, func(parts []string) {
			signature, err := base64.RawURLEncoding.DecodeString(parts[2])
			require.NoError(t, err)
			s := new(big.Int).SetBytes(signature[32:])
			s.Sub(elliptic.P256().Params().N, s).FillBytes(signature[32:])
			parts[2] = base64.RawURLEncoding.EncodeToString(signature)
		}},
	} {
		t.Run(name, func(t *testing.T) {
			c := newCredentials(keys, DefaultAudience, time.Now, keypins.Stores{keypins.NewMemory(time.Now())})
			held, err := c.take(t.Context(), test.raw)
			require.NoError(t, err)
			require.NoError(t, c.commit(t.Context(), held, "key-1", keypins.Container{}))
			parts := strings.Split(test.raw, ".")
			test.another(parts)
			encoded := strings.Join(parts, ".")
			require.NotEqual(t, test.raw, encoded)

			again, err := c.take(t.Context(), encoded)
			if err != nil {
				assert.ErrorIs(t, err, errCredential, "it is not taken at all")
				return
			}
			assert.Equal(t, held.digest, again.digest)
			assert.ErrorIs(t, again.serves("key-2", keypins.Container{}), errCredential)
			assert.ErrorIs(t, c.commit(t.Context(), again, "key-2", keypins.Container{}), errCredential)
			assert.NoError(t, again.serves("key-1", keypins.Container{}))
		})
	}
}
