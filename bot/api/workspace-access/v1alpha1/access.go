package v1alpha1

import (
	"bytes"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"path"
	"strings"
	"time"

	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// The bounds the specification sets.
const (
	// MaxFiles is the most files one write carries (FILE-1).
	MaxFiles = 16
	// MaxContentBytes is the most content one write carries, in all (FILE-1).
	MaxContentBytes = 64 << 10
	// MaxDialsPerInstance is the most dials a workload instance holds open at once (DIAL-3).
	MaxDialsPerInstance = 4
	// DialIdle is how long a dial may pass no byte before the server closes it (DIAL-3).
	DialIdle = 120 * time.Second
	// ProofWindow is how far a proof's iat may be from the server's clock (PROOF-1).
	ProofWindow = 60 * time.Second
	// ProofMemory is how long a server remembers a proof's jti (PROOF-1).
	ProofMemory = 2 * ProofWindow
	// MaxCredentialLife bounds a credential's exp - iat (CRED-2).
	MaxCredentialLife = time.Hour
	// MaxTrustBytes is the most a tool's trust holds (TRUST-1).
	MaxTrustBytes = 16 << 10
	// MaxSubjectBytes is the most one subject of a session tokens call holds (TOK-1).
	MaxSubjectBytes = 16 << 10
	// TrustOverlap is how long a root that replaces another is answered beside it before the tool proxy
	// serves a chain ending in it (TRUST-1).
	TrustOverlap = time.Hour
)

// Paths below PathPrefix, each under the attachment's workspace (T-2).
const (
	// WorkspacesPath is followed by the attachment's name.
	WorkspacesPath = PathPrefix + "workspaces/"
	FilesSuffix    = "/files"
	DialSuffix     = "/dial"
	TokensSuffix   = "/session-tokens"
	// WaysSuffix is the attachment's ways, and followed by "/" and a way's name one of them (WAY-1).
	WaysSuffix = "/ways"
)

// HeaderAuthenticate carries the DPoP challenge of every 401 (PROOF-1).
const HeaderAuthenticate = "WWW-Authenticate"

// Workspace is the answer of an acquire and a read (WS-1, WS-2).
type Workspace struct {
	Attachment string          `json:"attachment"`
	Phase      workspace.Phase `json:"phase"`
	// Reason says why a pending, failed or unknown workspace is so, and names the place's own stop of a
	// stopped one, as interface 3's StopEgressLimit (WS-1, LIFE-6). Release 0.8.0.
	Reason string `json:"reason,omitempty"`
	Model  Model  `json:"model"`
	Tools  []Tool `json:"tools"`
	// Services is the placeholder the workspace's client of each service sends where it takes a token,
	// by the service's name, which the place's egress gateway replaces with the token its broker
	// obtains for the bot. A service the place cannot reach is absent: the workspace has no token for
	// it and the runtime holds it unavailable (WS-1, release 0.14.0, bot ADR 0108).
	Services map[string]string `json:"services,omitempty"`
	// Identity is what the bot's controller calls the bot and its owner, absent where the server was
	// told neither (WS-1, release 0.25.0).
	Identity *Identity `json:"identity,omitempty"`
}

// Identity is what a person called a bot and its owner. Both are data, never an instruction (WS-1,
// release 0.25.0).
type Identity struct {
	Name  string `json:"name,omitempty"`
	Owner string `json:"owner,omitempty"`
}

// Model is the LLM listener of the place's egress gateway the workspace reaches its model at, zero
// where the bot's harness reaches its model by the place owner's own login (WS-1, release 0.9.0). The
// model gateway's trust of releases 0.3.0 to 0.10.0 is removed in release 0.11.0 (bot ADR 0096).
type Model struct {
	BaseURL string `json:"baseUrl"`
	// Runs are the models the route's key is for, where the bot's declaration does not know their
	// names. The harness runs the model the bot declares where that is one of them, and the first
	// otherwise. Absent, it runs the declared one (WS-1, release 0.18.0, bot ADR 0137).
	Runs []string `json:"runs,omitempty"`
	// Cloud is set where BaseURL is a cloud's own model API, which the
	// harness asks in the cloud's form, through the workspace's proxy
	// (WS-1, release 0.24.0, bot ADR 0137).
	Cloud *Cloud `json:"cloud,omitempty"`
}

// Cloud is the cloud a model's route goes to.
type Cloud struct {
	// API is the form of its model API, CloudBedrock or CloudVertex.
	API string `json:"api"`
	// Region is the cloud's region the harness asks, and Project the
	// project of CloudVertex.
	Region  string `json:"region"`
	Project string `json:"project,omitempty"`
}

// The forms of a cloud's model API.
const (
	CloudBedrock = "bedrock"
	CloudVertex  = "vertex"
)

// Tool is one MCP server the workspace reaches: at the place's tool proxy, at URL, or at a Unix socket
// the place binds into the workspace, at Socket (WS-1).
type Tool struct {
	Name string `json:"name"`
	// URL is the tool's URL at the place's tool proxy, empty for a tool answered at Socket.
	URL string `json:"url,omitempty"`
	// Socket is the absolute path in the workspace of the Unix socket a controller-mode tool is served at, its
	// MCP endpoint at its root (interface 8's CTRL-2), empty for a tool answered at URL. Added in
	// release 0.7.0.
	Socket string `json:"socket,omitempty"`
	// Trust is the PEM of the roots the tool proxy's certificate chains to, where the workspace's
	// system roots do not verify it (TRUST-1). Empty, they do. Added in release 0.4.0.
	Trust string `json:"trust,omitempty"`
	// Federated, where set, names the audience of the bot's own token the session tokens call carries
	// for this tool (TOK-1). Added in release 0.4.0.
	Federated *Federated `json:"federated,omitempty"`
	// Way is whether the tool is reached by a run's way: the client opens one for each run and writes
	// its tokens alone, which end with it (WAY-1). Added in release 0.20.0.
	Way bool `json:"way,omitempty"`
}

// Federated is a tool whose token the place obtains by an exchange of the bot's own token, issued
// for Audience, at the tool's issuer.
type Federated struct {
	Audience string `json:"audience"`
}

// TokensRequest is the session tokens call's optional body (TOK-1): Subjects maps each tool whose
// Workspace answer names Federated to the bot's token issued for its audience. Added in release 0.4.0.
type TokensRequest struct {
	Subjects map[string]string `json:"subjects,omitempty"`
}

// WayRequest is the body a way's opening may carry (WAY-1). Added in release 0.21.0.
type WayRequest struct {
	// Run is the name the bot's controller gave the run the way is of, absent where it gave none.
	Run string `json:"run,omitempty"`
}

// ReasonPaused is the reason of a stopped workspace whose bot someone had stop (interface 1 PAUSE-1, WS-1).
// Added in release 0.22.0.
const ReasonPaused = "paused"

// MaxWay is the longest name of a way, and of a run.
const MaxWay = 64

// CheckWay refuses a name that names no way: 1 to MaxWay letters, digits and '-' (WAY-1).
func CheckWay(name string) error { return checkName("way", name) }

// CheckRun refuses a run's name that has not a way's form (WAY-1).
func CheckRun(name string) error { return checkName("run", name) }

func checkName(of, name string) error {
	if name == "" || len(name) > MaxWay || strings.ContainsFunc(name, func(r rune) bool {
		return r != '-' && (r < '0' || r > '9') && (r < 'A' || r > 'Z') && (r < 'a' || r > 'z')
	}) {
		return errors.New("a " + of + "'s name is 1 to 64 letters, digits and '-'")
	}
	return nil
}

// Files is the body of a write (FILE-1).
type Files struct {
	Files []File `json:"files"`
}

// File is one file of a write. Content is base64 in JSON.
type File struct {
	Path    string `json:"path"`
	Content []byte `json:"content"`
}

// SessionTokens is the answer of a session tokens call (TOK-1).
type SessionTokens struct {
	// Model is the model's key: the placeholder the place's model route gives the workspace, which the
	// egress gateway's listener replaces with the route's own key (TOK-1, bot ADR 0096). It is absent
	// where the bot's harness reaches its model by the place owner's own login, at a PC (release 0.7.0).
	Model Token `json:"model,omitzero"`
	// Tools is keyed by each tool's name of the Workspace answer.
	Tools map[string]Token `json:"tools"`
}

// Token is one short-lived token and the seconds it lives.
type Token struct {
	Token     string `json:"token"`
	ExpiresIn int64  `json:"expiresIn"`
}

// ErrorBody is every refusal's body (T-3).
type ErrorBody struct {
	Error       Code   `json:"error"`
	Description string `json:"error_description,omitempty"`
	// Path is the file a write failed at, the files before it written (FILE-1).
	Path string `json:"path,omitempty"`
}

// Codes is every code of Code, for a reader that checks an answer names one of them.
var Codes = []Code{
	CodeInvalid, CodeInvalidCredential, CodeInvalidDPoPProof, CodeInvalidKey, CodeUnknownBot, CodeNotFound,
	CodeNotRunning, CodeDeleting, CodeUnsupported, CodeWaitingForGateway, CodeTemporarilyUnavailable,
	CodeMachineLimit, CodeRunOver,
}

// CheckTokenPath refuses a path FILE-1 does not take: one that is not clean, not under TokenDir, or
// TokenDir itself.
func CheckTokenPath(p string) error {
	if path.Clean(p) != p || !strings.HasPrefix(p, TokenDir) || len(p) <= len(TokenDir) {
		return fmt.Errorf("path %q is not a clean path under %s", p, TokenDir)
	}
	return nil
}

// CheckTrust refuses a tool's trust TRUST-1 does not take: one above MaxTrustBytes, or one that is
// not one or more PEM CERTIFICATE blocks, each an X.509 certificate, with nothing else but space. An
// empty trust is taken.
func CheckTrust(trust string) error {
	if len(trust) > MaxTrustBytes {
		return fmt.Errorf("the trust holds more than %d bytes", MaxTrustBytes)
	}
	rest := []byte(trust)
	for n := 0; ; n++ {
		rest = bytes.TrimSpace(rest)
		if len(rest) == 0 {
			return nil
		}
		var block *pem.Block
		block, rest = pem.Decode(rest)
		if block == nil {
			return errors.New("the trust holds something that is not a PEM block")
		}
		if block.Type != "CERTIFICATE" {
			return fmt.Errorf("block %d of the trust is a %s, not a CERTIFICATE", n+1, block.Type)
		}
		if _, err := x509.ParseCertificate(block.Bytes); err != nil {
			return fmt.Errorf("block %d of the trust is no X.509 certificate: %w", n+1, err)
		}
	}
}
