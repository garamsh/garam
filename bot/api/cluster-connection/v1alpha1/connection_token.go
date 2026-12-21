package v1alpha1

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// ConnectionTokenPath is CTOK-1's route, relative to the base URL (T-3).
const ConnectionTokenPath = "/cluster-connection/v1alpha1/connections/token"

// The error codes of CTOK-3's refusals (T-5).
const (
	// CodeConnectionNotAllowed is 403: the Bot is not one the record may ask for, or the connection does
	// not allow it.
	CodeConnectionNotAllowed = "connection_not_allowed"
	// CodeConnectionNotFound is 404: the record's organization holds no connection of the name.
	CodeConnectionNotFound = "connection_not_found"
	// CodeConnectionUnusable is 409: the connection must be connected again, or was revoked.
	CodeConnectionUnusable = "connection_unusable"
)

// The bounds of CTOK-1 and CTOK-4, as sluice ADR 0008 bounds a broker secret's connection, a workspace's
// principal and an answer's hosts.
const (
	MaxConnectionName   = 253
	MaxPrincipal        = 1024
	MaxConnectionHosts  = 256
	maxDeclarationID    = 128
	maxSandboxNamespace = 63
	maxSandboxName      = 253
)

var (
	// dnsLabel is a Sandbox's namespace, and dnsSubdomain its name.
	dnsLabel     = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`)
	dnsSubdomain = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?(\.[a-z0-9]([-a-z0-9]*[a-z0-9])?)*$`)
	// headerName is an HTTP field name (RFC 9110 §5.1).
	headerName = regexp.MustCompile("^[!#$%&'*+.^_`|~0-9A-Za-z-]+$")
)

// ConnectionTokenRequest is ConnectionTokenRequest of openapi.yaml: the client asks for an access token
// of the app connection Connection, for the workspace Sandbox of the Bot declared as Bot (CTOK-1).
type ConnectionTokenRequest struct {
	Connection string `json:"connection"`
	// Bot is the declaration identifier of the garam-owned Bot of the client's record whose workspace
	// asks.
	Bot     string  `json:"bot"`
	Sandbox Sandbox `json:"sandbox"`
	// Principal is the Sandbox's sandbox.garam.sh/principal as the gateway passed it, which the server
	// compares with the Bot's GRN and acts on for nothing else (CTOK-3).
	Principal string `json:"principal"`
	// ProofKey is the public half of the key the gateway made for this token, which the server may bind the
	// token to (CTOK-7, release 0.18.0). Nil asks for a token bound to no key.
	ProofKey *ProofKey `json:"proofJwk,omitempty"`
}

// ProofKey is an EC public key on P-256 as a JSON Web Key (RFC 7517), with the members crv, kty, x and y
// alone, as sluice's IssueTokenRequest.proof_jwk carries it (sluice ADR 0013).
type ProofKey struct {
	Kty string `json:"kty"`
	Crv string `json:"crv"`
	X   string `json:"x"`
	Y   string `json:"y"`
}

// The token types of CTOK-4's answer, as RFC 9449 §7.1 names them.
const (
	TokenTypeDPoP   = "DPoP"
	TokenTypeBearer = "Bearer"
)

// MaxUserAgentComment bounds CTOK-4's userAgentComment, as sluice ADR 0015 bounds the comment it appends.
const MaxUserAgentComment = 256

// ParseProofKey reads raw as a ProofKey: a JSON object of the members kty, crv, x and y alone, an EC key on
// P-256 whose coordinates are 32 bytes in base64url without padding.
func ParseProofKey(raw []byte) (ProofKey, error) {
	var key ProofKey
	if err := key.UnmarshalJSON(raw); err != nil {
		return ProofKey{}, err
	}
	return key, nil
}

// UnmarshalJSON reads a proofJwk as ParseProofKey says, so a request whose key carries another member, a
// private one among them, does not decode (CTOK-1).
func (k *ProofKey) UnmarshalJSON(raw []byte) error {
	var members map[string]string
	if err := json.Unmarshal(raw, &members); err != nil || len(members) != 4 {
		return ErrConnectionTokenRequest
	}
	read := ProofKey{Kty: members["kty"], Crv: members["crv"], X: members["x"], Y: members["y"]}
	if read.check() != nil {
		return ErrConnectionTokenRequest
	}
	*k = read
	return nil
}

func (k ProofKey) check() error {
	if k.Kty != "EC" || k.Crv != "P-256" {
		return ErrConnectionTokenRequest
	}
	for _, coordinate := range []string{k.X, k.Y} {
		raw, err := base64.RawURLEncoding.DecodeString(coordinate)
		if err != nil || len(raw) != 32 {
			return ErrConnectionTokenRequest
		}
	}
	return nil
}

// Thumbprint is the key's RFC 7638 SHA-256 thumbprint, base64url without padding, which a token's cnf.jkt
// names. The members come in the lexicographic order RFC 7638 §3.2 gives.
func (k ProofKey) Thumbprint() string {
	sum := sha256.Sum256([]byte(`{"crv":"` + k.Crv + `","kty":"` + k.Kty + `","x":"` + k.X + `","y":"` + k.Y + `"}`))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// Sandbox is a Kubernetes agent-sandbox Sandbox, by its namespace, name and uid.
type Sandbox struct {
	Namespace string `json:"namespace"`
	Name      string `json:"name"`
	UID       string `json:"uid"`
}

// ConnectionToken is ConnectionToken of openapi.yaml: an access token and where it goes (CTOK-4).
type ConnectionToken struct {
	AccessToken string                `json:"accessToken"`
	ExpiresAt   time.Time             `json:"expiresAt"`
	Hosts       []string              `json:"hosts"`
	Header      ConnectionTokenHeader `json:"header"`
	// TokenType is TokenTypeDPoP where the server bound the token to the request's ProofKey, and
	// TokenTypeBearer or empty where it did not (CTOK-7). It is compared without case.
	TokenType string `json:"tokenType,omitempty"`
	// UserAgentComment is the comment the gateway appends to the User-Agent of each request it puts the token
	// in, empty for none (CTOK-8).
	UserAgentComment string `json:"userAgentComment,omitempty"`
}

// ConnectionTokenHeader is the header the token goes in, and the scheme before it, empty for none.
type ConnectionTokenHeader struct {
	Name   string `json:"name"`
	Scheme string `json:"scheme"`
}

// ErrConnectionTokenRequest is a request a server refuses with 400 invalid_request (CTOK-1).
var ErrConnectionTokenRequest = errors.New("CTOK-1: the request does not check")

// ErrConnectionToken is an answer a client takes as no answer (CTOK-4).
var ErrConnectionToken = errors.New("CTOK-4: the answer does not check")

// CheckConnectionTokenRequest answers ErrConnectionTokenRequest for a request CTOK-1 does not admit.
func CheckConnectionTokenRequest(r ConnectionTokenRequest) error {
	switch {
	case !visibleASCII(r.Connection, MaxConnectionName),
		!visibleASCII(r.Bot, maxDeclarationID) || strings.Contains(r.Bot, "/"),
		len(r.Sandbox.Namespace) > maxSandboxNamespace || !dnsLabel.MatchString(r.Sandbox.Namespace),
		len(r.Sandbox.Name) > maxSandboxName || !dnsSubdomain.MatchString(r.Sandbox.Name),
		!visibleASCII(r.Sandbox.UID, maxSandboxName),
		r.Principal == "" || len(r.Principal) > MaxPrincipal || !utf8.ValidString(r.Principal) ||
			containsControl(r.Principal),
		r.ProofKey != nil && r.ProofKey.check() != nil:
		return ErrConnectionTokenRequest
	}
	return nil
}

// CheckConnectionToken answers ErrConnectionToken for an answer CTOK-4 does not admit at now: a token
// that is not visible ASCII, an expiry not after now, hosts that are not 1 to MaxConnectionHosts
// non-empty values, a header that is not an HTTP field name with a scheme of visible ASCII, a token type
// that is neither DPoP nor Bearer, or a comment CTOK-8 does not admit.
func CheckConnectionToken(t ConnectionToken, now time.Time) error {
	if !visibleASCII(t.AccessToken, 1<<16) || !t.ExpiresAt.After(now) ||
		len(t.Hosts) == 0 || len(t.Hosts) > MaxConnectionHosts ||
		!headerName.MatchString(t.Header.Name) || (t.Header.Scheme != "" && !visibleASCII(t.Header.Scheme, 64)) ||
		!tokenTypes(t.TokenType) || !userAgentComment(t.UserAgentComment) {
		return ErrConnectionToken
	}
	for _, host := range t.Hosts {
		if !visibleASCII(host, MaxConnectionName+6) {
			return ErrConnectionToken
		}
	}
	return nil
}

// visibleASCII reports whether s is 1 to max characters, each visible ASCII.
func visibleASCII(s string, max int) bool {
	if s == "" || len(s) > max {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < 0x21 || s[i] > 0x7e {
			return false
		}
	}
	return true
}

func containsControl(s string) bool {
	for _, r := range s {
		if unicode.IsControl(r) {
			return true
		}
	}
	return false
}

// tokenTypes reports whether t is empty, DPoP or Bearer, the last two without case.
func tokenTypes(t string) bool {
	return t == "" || strings.EqualFold(t, TokenTypeDPoP) || strings.EqualFold(t, TokenTypeBearer)
}

// userAgentComment reports whether c is empty or at most MaxUserAgentComment bytes of visible ASCII and
// single spaces between them, with no parenthesis or backslash (CTOK-8).
func userAgentComment(c string) bool {
	if c == "" {
		return true
	}
	if len(c) > MaxUserAgentComment || c[0] == ' ' || c[len(c)-1] == ' ' || strings.Contains(c, "  ") {
		return false
	}
	for i := 0; i < len(c); i++ {
		if c[i] < 0x20 || c[i] > 0x7e || c[i] == '(' || c[i] == ')' || c[i] == '\\' {
			return false
		}
	}
	return true
}

// UserAgentCommentOf is CTOK-8's comment for a token the bot acts with for its owner: "bot <bot>; owner
// <owner>", each a GRN. It answers false, and no comment, where either is not made of characters CTOK-8 admits.
func UserAgentCommentOf(bot, owner string) (string, bool) {
	comment := "bot " + bot + "; owner " + owner
	if bot == "" || owner == "" || !userAgentComment(comment) {
		return "", false
	}
	return comment, true
}
