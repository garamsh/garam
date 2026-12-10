// Package connectors keeps the personal connectors the owner adds by
// hand: remote MCP servers, each with an optional token that lives in
// the Secret Service keyring and nowhere else (ADR-0219 decision 16).
// The bots given a connector are the tool.call grants on its
// identifier (decision 12).
package connectors

import "github.com/garamsh/garam/lib/errorx"

// Connector is a remote MCP server the owner added. It never holds a
// token: KeyringRef names the keyring entry that does, and is empty
// where the connector has none.
type Connector struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	ServerURL  string   `json:"serverUrl"`
	KeyringRef string   `json:"keyringRef"`
	Bots       []string `json:"bots"`
}

// NewConnector is what the owner gives to add a connector. Token is
// optional and goes only to the keyring.
type NewConnector struct {
	Name      string `json:"name"`
	ServerURL string `json:"serverUrl"`
	Token     string `json:"token"`
}

var (
	// ErrNoName is a connector added without a name.
	ErrNoName = errorx.New(errorx.KindInvalidArgument, "a connector needs a name")
	// ErrServerURL is a server URL that is not an absolute http or
	// https URL with a host.
	ErrServerURL = errorx.New(errorx.KindInvalidArgument, "the server URL is not an http or https URL with a host")
	// ErrCredentialInURL is a server URL with a user or password in it,
	// which the hub would keep in its database.
	ErrCredentialInURL = errorx.New(errorx.KindInvalidArgument,
		"the server URL holds a user or password; give it as the token instead")
	// ErrInsecure is a token given for a server that is not https.
	ErrInsecure = errorx.New(errorx.KindInvalidArgument, "a token is sent only to an https server")
	// ErrNoKeyring is a computer where no Secret Service keyring
	// answers, which gets no connector.
	ErrNoKeyring = errorx.New(errorx.KindUnavailable,
		"no Secret Service keyring answers on this computer, and a connector is kept only with one")
	// ErrKeyringLocked is a keyring that stayed locked.
	ErrKeyringLocked = errorx.New(errorx.KindUnavailable, "the Secret Service keyring is locked")
	// ErrKeyring is a keyring that refused to keep or delete a token.
	ErrKeyring = errorx.New(errorx.KindUnavailable, "the Secret Service keyring refused")
	// ErrNotFound is a connector the hub does not hold.
	ErrNotFound = errorx.New(errorx.KindNotFound, "no such connector")
	// ErrTaken is an identifier another connector holds.
	ErrTaken = errorx.New(errorx.KindAlreadyExists, "the identifier is taken")
)
