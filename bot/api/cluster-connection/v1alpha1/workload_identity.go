package v1alpha1

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"strings"

	"github.com/go-jose/go-jose/v4"
)

// WorkloadIdentityPath is WID-2's route, relative to the base URL (T-3).
const WorkloadIdentityPath = "/cluster-connection/v1alpha1/clusters/self/workload-identity"

// WorkloadIdentityType is the typ header of WID-2's authorization.
const WorkloadIdentityType = "workload-identity+jwt"

// MaxWorkloadIdentityAuthorization bounds WID-2's authorization, in bytes: eight 4096-bit RSA keys fit.
const MaxWorkloadIdentityAuthorization = 16 << 10

// The kinds of a workload identity (WID-1).
const (
	// WorkloadKindKubernetes is a projected ServiceAccount token of the cluster's own OIDC issuer.
	WorkloadKindKubernetes = "kubernetes"
	// WorkloadKindSPIFFE is a JWT-SVID of the cluster's own trust domain.
	WorkloadKindSPIFFE = "spiffe"
)

// MaxWorkloadKeys bounds the keys of a workload identity's jwks (WID-1).
const MaxWorkloadKeys = 8

// minWorkloadRSABits is WID-1's floor on an RSA key's modulus.
const minWorkloadRSABits = 2048

// serviceAccount is WID-1's ServiceAccount subject, system:serviceaccount:<namespace>:<name>.
var serviceAccount = regexp.MustCompile(`^system:serviceaccount:[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?:` +
	`[a-z0-9]([-a-z0-9.]{0,251}[a-z0-9])?$`)

// WorkloadIdentity is WorkloadIdentity of openapi.yaml: what a record's workload proves itself by at
// garam's bot-token exchange (WID-1).
type WorkloadIdentity struct {
	Kind    string          `json:"kind"`
	Issuer  string          `json:"issuer"`
	Subject string          `json:"subject"`
	JWKS    json.RawMessage `json:"jwks"`
}

// ErrWorkloadIdentity is an identity a server refuses with 400 invalid_request (REG-9, WID-2).
var ErrWorkloadIdentity = errors.New("WID-1: workloadIdentity does not read as its form")

// CheckWorkloadIdentity answers ErrWorkloadIdentity where id does not read as WID-1: a kind of the two,
// its issuer and subject in that kind's form, and a jwks of 1 to MaxWorkloadKeys public signing keys,
// each with a kid of its own, RSA of at least 2048 bits or EC on P-256 or P-384.
func CheckWorkloadIdentity(id WorkloadIdentity) error {
	switch id.Kind {
	case WorkloadKindKubernetes:
		u, err := url.Parse(id.Issuer)
		if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" ||
			u.Fragment != "" || !serviceAccount.MatchString(id.Subject) {
			return ErrWorkloadIdentity
		}
	case WorkloadKindSPIFFE:
		domain, ok := trustDomain(id.Issuer)
		if !ok || id.Issuer != "spiffe://"+domain {
			return ErrWorkloadIdentity
		}
		if of, ok := trustDomain(id.Subject); !ok || of != domain || id.Subject == id.Issuer {
			return ErrWorkloadIdentity
		}
	default:
		return ErrWorkloadIdentity
	}
	var set jose.JSONWebKeySet
	if err := json.Unmarshal(id.JWKS, &set); err != nil || len(set.Keys) == 0 || len(set.Keys) > MaxWorkloadKeys {
		return ErrWorkloadIdentity
	}
	seen := map[string]bool{}
	for _, key := range set.Keys {
		if key.KeyID == "" || seen[key.KeyID] || !signingKey(key) {
			return ErrWorkloadIdentity
		}
		seen[key.KeyID] = true
	}
	return nil
}

// trustDomain answers the trust domain of a SPIFFE ID or of a trust domain's own name: lower case, with
// no port, user, query or fragment, and a path of non-empty segments.
func trustDomain(id string) (string, bool) {
	rest, ok := strings.CutPrefix(id, "spiffe://")
	if !ok {
		return "", false
	}
	domain, path, _ := strings.Cut(rest, "/")
	if domain == "" || domain != strings.ToLower(domain) || strings.ContainsAny(domain, ":@?#%") ||
		strings.ContainsAny(path, "?#") || strings.HasSuffix(id, "/") || strings.Contains(path, "//") {
		return "", false
	}
	return domain, true
}

// signingKey reports whether key is the public half of an RSA key of at least 2048 bits or an EC key on
// P-256 or P-384, for signing.
func signingKey(key jose.JSONWebKey) bool {
	if !key.Valid() || !key.IsPublic() || (key.Use != "" && key.Use != "sig") {
		return false
	}
	switch public := key.Key.(type) {
	case *rsa.PublicKey:
		return public.N.BitLen() >= minWorkloadRSABits
	case *ecdsa.PublicKey:
		return public.Curve == elliptic.P256() || public.Curve == elliptic.P384()
	default:
		return false
	}
}
