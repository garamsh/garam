package bottasks

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"time"

	"github.com/go-jose/go-jose/v4"
)

// signingKey is the key the bots' tokens of the task tools are bound to. It never leaves the connector.
type signingKey struct {
	signer     jose.Signer
	public     jose.JSONWebKey
	thumbprint string
}

func newSigningKey(private *ecdsa.PrivateKey) (*signingKey, error) {
	public := jose.JSONWebKey{Key: &private.PublicKey}
	sum, err := public.Thumbprint(crypto.SHA256)
	if err != nil {
		return nil, fmt.Errorf("thumbprint the task tools' key: %w", err)
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.ES256, Key: private},
		(&jose.SignerOptions{EmbedJWK: true}).WithType("dpop+jwt"))
	if err != nil {
		return nil, fmt.Errorf("sign with the task tools' key: %w", err)
	}
	return &signingKey{signer: signer, public: public, thumbprint: base64.RawURLEncoding.EncodeToString(sum)}, nil
}

// proof is the DPoP proof of one request for method at url presenting token (RFC 9449). url carries no
// query.
func (k *signingKey) proof(method, url, token string, now time.Time) (string, error) {
	hashed := sha256.Sum256([]byte(token))
	claims, err := json.Marshal(map[string]any{
		"htm": method, "htu": url, "iat": now.Unix(), "jti": rand.Text(),
		"ath": base64.RawURLEncoding.EncodeToString(hashed[:]),
	})
	if err != nil {
		return "", fmt.Errorf("write a proof: %w", err)
	}
	signed, err := k.signer.Sign(claims)
	if err != nil {
		return "", fmt.Errorf("sign a proof: %w", err)
	}
	return signed.CompactSerialize()
}
