// Package connectors keeps the personal connectors the owner adds by
// hand: remote MCP servers, each with an optional token that lives in
// the Secret Service keyring and nowhere else (ADR-0219 decision 16).
// The bots given a connector are the tool.call grants on its
// identifier (decision 12). The hub lists and calls a connector's tools
// itself, so no token reaches the daemon or a workspace.
package connectors

import (
	"encoding/json"
	"log/slog"

	"github.com/garamsh/garam/lib/errorx"
)

// Connector is a remote MCP server the owner added. It never holds a
// token: KeyringRef names the keyring entry that does, and is empty
// where the connector has none.
type Connector struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	ServerURL  string `json:"serverUrl"`
	KeyringRef string `json:"keyringRef"`
	// Provider is the key of the service the owner signed in to for
	// it, empty for one added by hand.
	Provider string   `json:"provider"`
	Bots     []string `json:"bots"`
	// Asking are the bots of Bots that ask before a call that is no
	// certain read: "always ask" (ADR-0483).
	Asking []string `json:"asking,omitempty"`
	// Blocked are the bots of Bots whose calls of it are refused though
	// they were given it: an organization's doing.
	Blocked []string `json:"blocked,omitempty"`
	// KeptFromWorkers are the bots of Bots whose switch "Give to workers
	// too" is off (ADR-0505 decision 15).
	KeptFromWorkers []string `json:"keptFromWorkers,omitempty"`
	// Connected changes each time a person adds the connector or signs
	// in to it, and with no renewal of its token.
	Connected string `json:"-"`
}

// NewConnector is what the owner gives to add a connector. Token is
// optional and goes only to the keyring.
type NewConnector struct {
	Name      string `json:"name"`
	ServerURL string `json:"serverUrl"`
	Token     string `json:"token"`
}

// Token is a connector's token as the keyring answers it. It prints as
// [token], so an error or a log formatted from it holds none.
type Token string

// String implements fmt.Stringer.
func (Token) String() string { return "[token]" }

// GoString implements fmt.GoStringer.
func (Token) GoString() string { return "[token]" }

// LogValue implements slog.LogValuer.
func (Token) LogValue() slog.Value { return slog.StringValue("[token]") }

// Tool is one tool a connector's server offers.
type Tool struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	// Schema is the JSON Schema of the call's arguments, an object.
	Schema json.RawMessage `json:"schema"`
	// ReadOnly is a tool its server says only reads. It is kept for
	// the services of garam's own list alone: a server added by its
	// address is not believed.
	ReadOnly bool `json:"readOnly,omitempty"`
}

// Call is one call of a connector's tool.
type Call struct {
	Tool string `json:"tool"`
	// Arguments is a JSON object, or empty for none.
	Arguments json.RawMessage `json:"arguments"`
	// Shown is what a person was shown of the connector as they allowed
	// this call, nil for a call nobody was asked of. A call of a
	// connector that is no longer as shown is not sent.
	Shown *Shown `json:"-"`
}

// Shown is a Connector's server and Connected as a person was shown them.
type Shown struct {
	ServerURL, Connected string
}

// Answer is what a connector's tool answered. Failed is a call the
// tool reported failing, which Text says why.
type Answer struct {
	Text string `json:"text"`
	// Structured is the answer as an object, where it is one.
	Structured json.RawMessage `json:"structured,omitempty"`
	Failed     bool            `json:"failed"`
}

var (
	// ErrNoName is a connector added without a name.
	ErrNoName = errorx.NewWithCode(errorx.KindInvalidArgument, "connector.name_required", "a connector needs a name", nil)
	// ErrServerURL is a server URL that is not an absolute http or
	// https URL with a host.
	ErrServerURL = errorx.NewWithCode(errorx.KindInvalidArgument, "connector.server_url", "the server URL is not an http or https URL with a host", nil)
	// ErrCredentialInURL is a server URL with a user, a password, a
	// query or a fragment in it, any of which may be a secret the hub
	// would keep in its database and show the page.
	ErrCredentialInURL = errorx.NewWithCode(errorx.KindInvalidArgument, "connector.credential_in_url",
		"the server URL holds a user, a password, a query or a fragment; give a secret as the token instead", nil)
	// ErrInsecure is a token given for a server that is not https.
	ErrInsecure = errorx.NewWithCode(errorx.KindInvalidArgument, "connector.insecure", "a token is sent only to an https server", nil)
	// ErrNoKeyring is a computer where no Secret Service keyring
	// answers, which gets no connector.
	ErrNoKeyring = errorx.NewWithCode(errorx.KindUnavailable, "connector.no_keyring",
		"no Secret Service keyring answers on this computer, and a connector is kept only with one", nil)
	// ErrKeyringLocked is a keyring that stayed locked.
	ErrKeyringLocked = errorx.NewWithCode(errorx.KindUnavailable, "connector.keyring_locked", "the Secret Service keyring is locked", nil)
	// ErrKeyring is a keyring that refused to keep or delete a token.
	ErrKeyring = errorx.NewWithCode(errorx.KindUnavailable, "connector.keyring_refused", "the Secret Service keyring refused", nil)
	// ErrNotFound is a connector the hub does not hold.
	ErrNotFound = errorx.NewWithCode(errorx.KindNotFound, "connector.not_found", "no such connector", nil)
	// ErrTaken is an identifier another connector holds.
	ErrTaken = errorx.NewWithCode(errorx.KindAlreadyExists, "connector.taken", "the identifier is taken", nil)

	// ErrSignInAgain is a connector whose server refused its token, or
	// whose token the keyring no longer holds.
	ErrSignInAgain = errorx.NewWithCode(errorx.KindUnauthenticated, "connector.sign_in_again",
		"the connector needs signing in again: its server refused its token, or the keyring holds none", nil)
	// ErrChangedSince is a connector that is no longer what a press was
	// shown.
	ErrChangedSince = errorx.New(errorx.KindFailedPrecondition,
		"the connector is at another address or was signed in to again since it was allowed")
	// ErrNotSent is a call that certainly ran no tool.
	ErrNotSent = errorx.New(errorx.KindFailedPrecondition, "it was not sent")
	// ErrArguments is a call whose arguments are not a JSON object.
	ErrArguments = errorx.New(errorx.KindInvalidArgument, "a tool's arguments are a JSON object")
	// ErrTimeout is a server that did not answer in time.
	ErrTimeout = errorx.New(errorx.KindDeadlineExceeded, "the connector's server did not answer in time")
	// ErrTooLarge is a server that answered more than the hub reads.
	ErrTooLarge = errorx.New(errorx.KindResourceExhausted,
		"the connector's server answered more than the hub reads")
	// ErrRedirected is a server that sent the hub to another origin,
	// where the hub sends nothing.
	ErrRedirected = errorx.New(errorx.KindFailedPrecondition,
		"the connector's server redirected to another origin, which the hub does not follow")
	// ErrCallRefused is a server that answered a listing or a call with
	// an error of MCP's own, such as a tool it does not have.
	ErrCallRefused = errorx.New(errorx.KindFailedPrecondition, "the connector's server refused the request")
	// ErrUnreachable is a server that did not answer as an MCP server.
	ErrUnreachable = errorx.New(errorx.KindUnavailable, "the connector's server did not answer as an MCP server")
)
