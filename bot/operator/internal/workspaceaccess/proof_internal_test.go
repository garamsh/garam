package workspaceaccess

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
)

func TestProofs_ForgetsAJTIPastItsMemoryAndKeepsAYoungerOne(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	p, err := newProofs([]string{testOrigin}, func() time.Time { return now })
	require.NoError(t, err)
	p.seen["old"] = now.Add(-access.ProofMemory - time.Second)
	p.seen["young"] = now.Add(-access.ProofMemory + time.Second)

	p.forget()

	assert.NotContains(t, p.seen, "old")
	assert.Contains(t, p.seen, "young")
}

// A process started again no longer holds the jti the one before it took, while the credential they go with
// is still accepted (ADR 0131).
func TestProofs_RefusesAProofSignedBeforeItStarted(t *testing.T) {
	const credential, path = "credential", "/workspaces/main"
	started := time.Unix(1_800_000_000, 0)
	p, err := newProofs([]string{testOrigin}, func() time.Time { return started })
	require.NoError(t, err)
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.ES256, Key: key},
		(&jose.SignerOptions{EmbedJWK: true}).WithType("dpop+jwt"))
	require.NoError(t, err)
	digest := sha256.Sum256([]byte(credential))
	earlier := started.Add(-time.Second)
	verify := func(issued, signedAt time.Time) error {
		proof, err := jwt.Signed(signer).Claims(map[string]any{
			"htm": http.MethodGet, "htu": testOrigin + path, "iat": signedAt.Unix(), "jti": rand.Text(),
			"ath": base64.RawURLEncoding.EncodeToString(digest[:]),
		}).Serialize()
		require.NoError(t, err)
		request := httptest.NewRequest(http.MethodGet, testOrigin+path, nil)
		request.Header.Set(access.HeaderProof, proof)
		_, err = p.verify(request, credential, issued)
		return err
	}

	assert.ErrorIs(t, verify(earlier, earlier), errProof)
	assert.NoError(t, verify(earlier, started), "control: signed as it started")
	assert.NoError(t, verify(started, earlier), "a credential the process before never saw, from a slower clock")
}
