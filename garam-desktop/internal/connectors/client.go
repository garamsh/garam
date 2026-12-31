package connectors

import "context"

// Client speaks MCP to a connector's server, server being its URL. A
// token that is not empty goes only to server's own origin, and no
// error it answers holds the token.
type Client interface {
	// Tools answers the tools server offers.
	Tools(ctx context.Context, server string, token Token) ([]Tool, error)
	// Call calls one tool of server. An error that says the tool was
	// certainly not run wraps ErrNotSent.
	Call(ctx context.Context, server string, token Token, c Call) (Answer, error)
}
