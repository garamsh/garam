package v1alpha1

import (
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
			containsControl(r.Principal):
		return ErrConnectionTokenRequest
	}
	return nil
}

// CheckConnectionToken answers ErrConnectionToken for an answer CTOK-4 does not admit at now: a token
// that is not visible ASCII, an expiry not after now, hosts that are not 1 to MaxConnectionHosts
// non-empty values, or a header that is not an HTTP field name with a scheme of visible ASCII.
func CheckConnectionToken(t ConnectionToken, now time.Time) error {
	if !visibleASCII(t.AccessToken, 1<<16) || !t.ExpiresAt.After(now) ||
		len(t.Hosts) == 0 || len(t.Hosts) > MaxConnectionHosts ||
		!headerName.MatchString(t.Header.Name) || (t.Header.Scheme != "" && !visibleASCII(t.Header.Scheme, 64)) {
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
