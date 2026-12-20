package v1alpha1

// TrustPolicy access values a report's connector.trustPolicyAccess takes (REP-13): the right a client's
// installer gave it on its cluster's TrustPolicy.
const (
	TrustPolicyAccessNone  = "none"
	TrustPolicyAccessRead  = "read"
	TrustPolicyAccessWrite = "write"
)

// TrustPolicySpec is TrustPolicySpec of openapi.yaml: the spec of the cluster-scoped TrustPolicy
// (sandbox.garam.sh/v1alpha1), named default, that a declarations answer carries as the organization's
// trusted signers (DECL-17) and a report as the cluster's (REP-13). Its members are the TrustPolicy's field names.
type TrustPolicySpec struct {
	RequireSignature bool          `json:"requireSignature"`
	Cosign           CosignTrust   `json:"cosign,omitzero"`
	Notation         NotationTrust `json:"notation,omitzero"`
}

// CosignTrust is the cosign keys and keyless identities a TrustPolicySpec trusts.
type CosignTrust struct {
	PublicKeys  []string         `json:"publicKeys,omitempty"`
	Identities  []CosignIdentity `json:"identities,omitempty"`
	TrustedRoot string           `json:"trustedRoot,omitempty"`
}

// CosignIdentity is one keyless signer: an issuer and a subject, each exact or a regular expression.
type CosignIdentity struct {
	Issuer        string `json:"issuer,omitempty"`
	IssuerRegExp  string `json:"issuerRegExp,omitempty"`
	Subject       string `json:"subject,omitempty"`
	SubjectRegExp string `json:"subjectRegExp,omitempty"`
}

// NotationTrust is the Notation trust store and identities a TrustPolicySpec trusts.
type NotationTrust struct {
	Certificates []string `json:"certificates,omitempty"`
	Identities   []string `json:"identities,omitempty"`
}
