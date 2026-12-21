package bottoken

import (
	"crypto"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
	"sync"
	"time"

	"github.com/go-jose/go-jose/v4"
)

const (
	// maxProof bounds a proof read, as a DPoP proof of ES256 is well under a KiB.
	maxProof = 4 << 10
	// proofWindow is how far a proof's iat may be from the clock, and proofMemory how long a jti is
	// remembered, so a proof inside its window is taken once (PROOF-1).
	proofWindow = time.Minute
	proofMemory = 2 * proofWindow
	// nonceWindow is how long one nonce is the current one. The one before it is still accepted.
	nonceWindow = 5 * time.Minute
)

// proofKey is the key a verified proof was signed with.
type proofKey struct {
	jwk        *jose.JSONWebKey
	thumbprint string
}

// proofs verifies the process's proofs, and holds the nonce the connector asks them to carry (NONCE-1).
// The connector is the proof's verifier: garam is shown the key alone, as the delegation's cnf.
type proofs struct {
	now    func() time.Time
	secret []byte

	mu   sync.Mutex
	seen map[string]time.Time
}

func newProofs(now func() time.Time) *proofs {
	return &proofs{now: now, secret: []byte(rand.Text() + rand.Text()), seen: map[string]time.Time{}}
}

// nonceAt is the nonce of the window holding t.
func (p *proofs) nonceAt(t time.Time) string {
	mac := hmac.New(sha256.New, p.secret)
	mac.Write([]byte(strconv.FormatInt(t.Unix()/int64(nonceWindow/time.Second), 10)))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// currentNonce is the nonce a process is answered to sign with.
func (p *proofs) currentNonce() string { return p.nonceAt(p.now()) }

func (p *proofs) nonceHeld(nonce string) bool {
	now := p.now()
	for _, t := range []time.Time{now, now.Add(-nonceWindow)} {
		if subtle.ConstantTimeCompare([]byte(nonce), []byte(p.nonceAt(t))) == 1 {
			return true
		}
	}
	return false
}

// errNoNonce is a proof that is valid but names no nonce the connector holds.
var errNoNonce = errors.New("the proof names no current nonce")

// errBadProof is a proof that does not verify for this call.
var errBadProof = errors.New("the proof is not valid for this call")

// verify answers the key of proof, signed for method POST to htu: errNoNonce where it is otherwise valid
// and names no current nonce, errBadProof where it is not valid. The jti is taken only by a proof that
// passes, so a proof answered use_dpop_nonce is not spent.
func (p *proofs) verify(proof, htu string) (proofKey, error) {
	if len(proof) > maxProof {
		return proofKey{}, errBadProof
	}
	signed, err := jose.ParseSignedCompact(proof, []jose.SignatureAlgorithm{jose.ES256})
	if err != nil || len(signed.Signatures) != 1 {
		return proofKey{}, errBadProof
	}
	header := signed.Signatures[0].Header
	if header.JSONWebKey == nil || !header.JSONWebKey.IsPublic() || header.ExtraHeaders[jose.HeaderType] != "dpop+jwt" {
		return proofKey{}, errBadProof
	}
	payload, err := signed.Verify(header.JSONWebKey)
	if err != nil {
		return proofKey{}, errBadProof
	}
	var claims struct {
		HTM   string `json:"htm"`
		HTU   string `json:"htu"`
		IAT   int64  `json:"iat"`
		JTI   string `json:"jti"`
		Nonce string `json:"nonce"`
	}
	if json.Unmarshal(payload, &claims) != nil {
		return proofKey{}, errBadProof
	}
	named, err := url.Parse(claims.HTU)
	now := p.now()
	if err != nil || claims.HTM != "POST" || named.RawQuery != "" || named.Fragment != "" || claims.HTU != htu ||
		claims.JTI == "" || now.Sub(time.Unix(claims.IAT, 0)).Abs() > proofWindow {
		return proofKey{}, errBadProof
	}
	sum, err := header.JSONWebKey.Thumbprint(crypto.SHA256)
	if err != nil {
		return proofKey{}, errBadProof
	}
	if claims.Nonce == "" || !p.nonceHeld(claims.Nonce) {
		return proofKey{}, errNoNonce
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if at, seen := p.seen[claims.JTI]; seen && now.Sub(at) <= proofMemory {
		return proofKey{}, errBadProof
	}
	p.seen[claims.JTI] = now
	for jti, at := range p.seen {
		if now.Sub(at) > proofMemory {
			delete(p.seen, jti)
		}
	}
	return proofKey{jwk: header.JSONWebKey, thumbprint: base64.RawURLEncoding.EncodeToString(sum)}, nil
}
