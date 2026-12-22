package clusteridentity

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
)

const (
	// workloadType is the typ header of WID-2's authorization.
	workloadType = "workload-identity+jwt"
	// workloadPeriod is how often the identity is read again, so a key the issuer or the trust domain
	// replaced reaches garam (WID-3).
	workloadPeriod = 5 * time.Minute
	// workloadRetry bounds the wait after a sync that did not take place: it doubles from firstBackoff.
	workloadRetry = 5 * time.Minute
	// maxWorkloadKeys is the most keys WID-1's JWK Set holds.
	maxWorkloadKeys = 8
)

// WorkloadIdentity is what the connector's workload proves itself by at garam's bot-token exchange
// (cluster-connection WID-1).
type WorkloadIdentity struct {
	Kind    string          `json:"kind"`
	Issuer  string          `json:"issuer"`
	Subject string          `json:"subject"`
	JWKS    json.RawMessage `json:"jwks"`
}

// validate refuses an identity WID-1 does not read, which garam answers 400 and, at registration, spends
// the token for (REG-9, REG-3). Nothing is sent of one it refuses.
func (id WorkloadIdentity) validate() error {
	switch id.Kind {
	case "kubernetes":
		if err := id.validateKubernetes(); err != nil {
			return err
		}
	case "spiffe":
		if err := id.validateSPIFFE(); err != nil {
			return err
		}
	default:
		return fmt.Errorf("workload identity: the kind %q is neither kubernetes nor spiffe", id.Kind)
	}
	return validateKeys(id.JWKS)
}

// validateKubernetes is WID-1's kind kubernetes: an https issuer with a host and no user, query or
// fragment, and a ServiceAccount subject.
func (id WorkloadIdentity) validateKubernetes() error {
	issuer, err := url.Parse(id.Issuer)
	if err != nil || issuer.Scheme != "https" || issuer.Host == "" || issuer.User != nil ||
		issuer.RawQuery != "" || issuer.Fragment != "" || strings.ContainsAny(id.Issuer, "#?") {
		return errors.New("workload identity: the issuer is no https URL with a host and no user, query or fragment")
	}
	parts := strings.Split(id.Subject, ":")
	if len(parts) != 4 || parts[0] != "system" || parts[1] != "serviceaccount" || parts[2] == "" || parts[3] == "" {
		return errors.New("workload identity: the subject is not system:serviceaccount:<namespace>:<name>")
	}
	return nil
}

// validateSPIFFE is WID-1's kind spiffe: the trust domain as issuer and a SPIFFE ID with a path in it.
func (id WorkloadIdentity) validateSPIFFE() error {
	domain, ok := strings.CutPrefix(id.Issuer, "spiffe://")
	if !ok || domain == "" || domain != strings.ToLower(domain) || strings.ContainsAny(domain, ":/?#@") {
		return errors.New("workload identity: the issuer is not spiffe://<lower case trust domain> with no port")
	}
	if path, ok := strings.CutPrefix(id.Subject, id.Issuer+"/"); !ok || path == "" {
		return errors.New("workload identity: the subject is not a SPIFFE ID with a path in the trust domain")
	}
	return nil
}

// validateKeys is WID-1's jwks: 1 to 8 public signing keys with distinct kids, RSA of 2048 bits or more
// or EC on P-256 or P-384.
func validateKeys(raw json.RawMessage) error {
	var set jose.JSONWebKeySet
	if err := json.Unmarshal(raw, &set); err != nil {
		return errors.New("workload identity: the jwks is no JWK Set")
	}
	if len(set.Keys) < 1 || len(set.Keys) > maxWorkloadKeys {
		return fmt.Errorf("workload identity: the jwks holds %d keys, not 1 to %d", len(set.Keys), maxWorkloadKeys)
	}
	seen := map[string]bool{}
	for _, key := range set.Keys {
		if key.KeyID == "" || seen[key.KeyID] {
			return errors.New("workload identity: a key of the jwks has no kid or repeats one")
		}
		seen[key.KeyID] = true
		if !key.Valid() || !key.IsPublic() || (key.Use != "" && key.Use != "sig") {
			return fmt.Errorf("workload identity: the key %q is not a public signing key", key.KeyID)
		}
		if !strongKey(key.Key) {
			return fmt.Errorf("workload identity: the key %q is not RSA of 2048 bits or EC on P-256 or P-384", key.KeyID)
		}
	}
	return nil
}

// strongKey is whether key is RSA of at least 2048 bits or EC on P-256 or P-384.
func strongKey(key any) bool {
	switch k := key.(type) {
	case *rsa.PublicKey:
		return k.N.BitLen() >= 2048
	case *ecdsa.PublicKey:
		return k.Curve == elliptic.P256() || k.Curve == elliptic.P384()
	}
	return false
}

// workloadClaims are WID-2's claims: the registered ones and the identity.
type workloadClaims struct {
	jwt.Claims
	WorkloadIdentity WorkloadIdentity `json:"workloadIdentity"`
}

// signWorkload signs WID-2's authorization by key for client, carrying id.
func (s *service) signWorkload(key *rsa.PrivateKey, client string, id WorkloadIdentity) (string, error) {
	kid, err := thumbprint(key)
	if err != nil {
		return "", err
	}
	signer, err := jose.NewSigner(
		jose.SigningKey{Algorithm: jose.RS256, Key: jose.JSONWebKey{Key: key, KeyID: kid}},
		(&jose.SignerOptions{}).WithType(jose.ContentType(workloadType)),
	)
	if err != nil {
		return "", fmt.Errorf("prepare a workload identity signer: %w", err)
	}
	nonce := make([]byte, jtiBytes)
	if _, err := io.ReadFull(s.cfg.Random, nonce); err != nil {
		return "", fmt.Errorf("draw a jti: %w", err)
	}
	issued := s.cfg.Now().Truncate(time.Second)
	return jwt.Signed(signer).Claims(workloadClaims{
		Issuer:           client,
		Subject:          client,
		Audience:         jwt.Audience{s.cfg.BaseURL + workloadPath},
		IssuedAt:         jwt.NewNumericDate(issued),
		Expiry:           jwt.NewNumericDate(issued.Add(signedLifetime)),
		ID:               base64.RawURLEncoding.EncodeToString(nonce),
		WorkloadIdentity: id,
	}).Serialize()
}

// SyncWorkload sends the identity at start and whenever it is read to differ from the one garam answered,
// until ctx ends. A sync that fails is logged with its reason, and sent again
// after a doubling wait (T-6). A refusal other than 429 is retried at the slowest wait, as an
// administrator may correct the cause.
func (c *connection) SyncWorkload(ctx context.Context) error {
	read := c.s.cfg.Workload
	if read == nil {
		return nil
	}
	var sent []byte
	wait := firstBackoff
	for {
		id, err := read(ctx)
		if err == nil {
			err = id.validate()
		}
		if err == nil {
			var encoded []byte
			if encoded, err = json.Marshal(id); err == nil && !bytes.Equal(encoded, sent) {
				if err = c.putWorkload(ctx, id); err == nil {
					sent = encoded
				}
			}
		}
		next := workloadPeriod
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			c.s.cfg.Log.Error("the cluster's workload identity is not at garam; sending it again", "error", err, "wait", wait)
			next, wait = wait, min(2*wait, workloadRetry)
		} else {
			wait = firstBackoff
		}
		if err := c.s.cfg.Sleep(ctx, next); err != nil {
			return err
		}
	}
}

// putWorkload is WID-2's request, once.
func (c *connection) putWorkload(ctx context.Context, id WorkloadIdentity) error {
	state, _ := c.current()
	authorization, err := c.s.signWorkload(state.Key, state.Record.ClientID, id)
	if err != nil {
		return err
	}
	got := c.s.send(ctx, c.Client(), http.MethodPut, workloadPath, map[string]string{"authorization": authorization})
	if got.outcome == accepted {
		c.s.cfg.Log.Info("the cluster's workload identity is at garam", "kind", id.Kind, "issuer", id.Issuer, "subject", id.Subject)
		return nil
	}
	if got.status == 0 {
		return errors.New("garam did not answer the workload identity")
	}
	return fmt.Errorf("garam answered the workload identity with status %d", got.status)
}
