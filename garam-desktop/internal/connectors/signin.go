package connectors

import (
	"context"
	"time"

	"github.com/garamsh/garam/lib/errorx"
)

// Provider is a service whose own MCP server the owner connects by
// signing in to it with OAuth: with the device authorization grant
// through an OAuth client garam registered with it (ADR-0222), or, for a
// service with no device flow, with a code and PKCE through a client
// registered as it is connected (ADR-0483 decision 16).
type Provider struct {
	// Key names the provider to the page and in the hub's database.
	Key string
	// Name is the connector's name.
	Name string
	// ServerURL is the service's MCP server, https.
	ServerURL string
	// ClientID is the registered client's identifier, a public value,
	// empty where a sign-in registers one.
	ClientID string
	// DeviceURL is where a sign-in asks for its codes, empty where the
	// sign-in is by a code instead.
	DeviceURL string
	// AuthorizeURL, RegisterURL and Issuer are of a sign-in by a code:
	// the page the owner approves at, where a client is registered
	// (RFC 7591), and the issuer every return names (RFC 9207).
	AuthorizeURL string
	RegisterURL  string
	Issuer       string
	// TokenURL is where a sign-in is waited for and a token refreshed.
	TokenURL string
	// Scopes is what a sign-in asks the service for.
	Scopes []string
}

// GitHub is GitHub's official remote MCP server, signed in to through
// the OAuth App "Garam Desktop" the garamsh organization registered,
// with the device flow and no client secret (#2385).
var GitHub = Provider{
	Key:       "github",
	Name:      "GitHub",
	ServerURL: "https://api.githubcopilot.com/mcp/",
	ClientID:  "Ov23liYHx1pem41sWsLt",
	DeviceURL: "https://github.com/login/device/code",
	TokenURL:  "https://github.com/login/oauth/access_token",
	Scopes:    []string{"repo", "read:org", "read:user"},
}

// Notion is Notion's official remote MCP server, signed in to with a
// code and PKCE through a client registered for that sign-in.
var Notion = Provider{
	Key:          "notion",
	Name:         "Notion",
	ServerURL:    "https://mcp.notion.com/mcp",
	AuthorizeURL: "https://mcp.notion.com/authorize",
	TokenURL:     "https://mcp.notion.com/token",
	RegisterURL:  "https://mcp.notion.com/register",
	Issuer:       "https://mcp.notion.com",
	Scopes:       []string{"default"},
}

// Device is a running sign-in as the service answered it. The owner
// enters UserCode at VerificationURI; Code is the hub's own and never
// leaves the core.
type Device struct {
	Code            Token
	UserCode        string
	VerificationURI string
	// Interval is the least time between two asks for the token.
	Interval time.Duration
	// ExpiresAt is when the codes stop being accepted.
	ExpiresAt time.Time
	// Await is set for a sign-in by a code, which has no codes of its
	// own: it waits for the browser to come back to this PC and answers
	// the tokens. It listens until it returns.
	Await func(ctx context.Context) (Tokens, error)
}

// Tokens is what a sign-in or a refresh answers. Refresh is empty where
// the service issues tokens that do not expire.
type Tokens struct {
	Access  Token
	Refresh Token
	// Client is the identifier of the client registered for the sign-in,
	// which a refresh names, empty where the provider's own is used.
	Client string
}

// Authorizer signs the owner in to a provider and refreshes its token,
// speaking OAuth to the provider's endpoints. No error it answers holds
// a token or a device code.
type Authorizer interface {
	// Start asks p for a sign-in's codes.
	Start(ctx context.Context, p Provider) (Device, error)
	// Wait asks p for the tokens of d's sign-in, at d's pace, until the
	// owner approves it, refuses it or its codes expire.
	Wait(ctx context.Context, p Provider, d Device) (Tokens, error)
	// Refresh exchanges a refresh token for new tokens. A refresh
	// token p no longer accepts answers ErrSignInAgain.
	Refresh(ctx context.Context, p Provider, refresh Token) (Tokens, error)
}

// SignIn is a sign-in the owner finishes at the provider: where, and the
// code to enter there, empty where the sign-in is by a code the provider
// sends back to this PC.
type SignIn struct {
	ID              string    `json:"id"`
	Provider        string    `json:"provider"`
	UserCode        string    `json:"userCode"`
	VerificationURI string    `json:"verificationUri"`
	ExpiresAt       time.Time `json:"expiresAt"`
}

// SignInState says how far a sign-in has come.
type SignInState string

// The states of a sign-in.
const (
	// SignInWaiting is a sign-in the owner has not finished yet.
	SignInWaiting SignInState = "waiting"
	// SignInDone is a sign-in whose connector is kept.
	SignInDone SignInState = "done"
	// SignInRefused is a sign-in the owner refused at the provider.
	SignInRefused SignInState = "refused"
	// SignInExpired is a sign-in whose codes expired first.
	SignInExpired SignInState = "expired"
	// SignInCancelled is a sign-in the owner cancelled, or a newer one
	// to the same provider replaced.
	SignInCancelled SignInState = "cancelled"
	// SignInRejected is a sign-in the service answered with an error.
	SignInRejected SignInState = "rejected"
	// SignInFailed is a sign-in that failed otherwise, as where the
	// service was not reached.
	SignInFailed SignInState = "failed"
)

// SignInProgress is how far a sign-in has come.
type SignInProgress struct {
	State SignInState `json:"state"`
	// Connector is set where State is done.
	Connector *Connector `json:"connector,omitempty"`
}

var (
	// ErrNoProvider is a sign-in to a provider the hub does not know.
	ErrNoProvider = errorx.New(errorx.KindInvalidArgument, "the hub signs in to no such service")
	// ErrNoSignIn is a sign-in the hub does not hold, or no longer.
	ErrNoSignIn = errorx.New(errorx.KindNotFound, "no such sign-in")
	// ErrSignInRefused is a sign-in the owner refused at the provider.
	ErrSignInRefused = errorx.New(errorx.KindPermissionDenied, "the sign-in was refused")
	// ErrSignInExpired is a sign-in whose codes expired before the
	// owner approved it.
	ErrSignInExpired = errorx.New(errorx.KindDeadlineExceeded, "the sign-in's code expired before it was approved")
	// ErrSignInFailed is a provider that answered a sign-in or a
	// refresh with an error of its own, or with no answer it reads.
	ErrSignInFailed = errorx.New(errorx.KindUnavailable, "the service did not sign in")
	// ErrSignInRejected is, beside ErrSignInFailed, a provider that
	// answered with an error of its own.
	ErrSignInRejected = errorx.New(errorx.KindUnavailable, "the service refused the request")
)
