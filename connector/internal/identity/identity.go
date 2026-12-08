// Package identity is the connector's identity at garam: the record a
// registration bound, the key it signs with, the tokens exchanged
// under it and the key's rotation (interface 4).
package identity

import (
	"crypto/rsa"
	"log/slog"
	"time"

	"github.com/garamsh/garam/lib/errorx"
)

// RegistrationToken is the one-time token a registration spends. It
// prints and logs as redacted; only a transport reads it.
type RegistrationToken string

// String redacts the token.
func (RegistrationToken) String() string { return "[redacted]" }

// LogValue redacts the token.
func (t RegistrationToken) LogValue() slog.Value {
	return slog.StringValue(t.String())
}

// Record is what a registration answered (REG-6).
type Record struct {
	// GRN names the record at garam.
	GRN string
	// ClientID is what tokens are exchanged under.
	ClientID string
	// TokenURL is where they are exchanged.
	TokenURL string
}

// Binding is the record this connector is bound to, with its keys.
type Binding struct {
	Record Record
	// Key signs for the record.
	Key *rsa.PrivateKey
	// KeySince is when Key became the record's key.
	KeySince time.Time
	// Successor is nil unless a rotation is stored and unresolved
	// (ROT-5).
	Successor *rsa.PrivateKey
	// SuccessorRefused is set where garam refused Successor's rotation
	// and nothing has shown whether it is live: it is probed and never
	// sent again.
	SuccessorRefused bool
}

// Claim is the last daemon registration this connector claimed, and how
// it ended, so a restart reports it and no other.
type Claim struct {
	// Registration is the daemon's identifier, empty where none.
	Registration string
	// GRN is set once the claim's registration bound a record.
	GRN string
	// Failure is the message of a claim that ended without a record.
	Failure string
}

// State is what the Store keeps.
type State struct {
	// Binding is nil until a registration has succeeded.
	Binding *Binding
	// Presented is the SHA-256, in hex, of the registration token last
	// presented, so it is never presented again (REG-7). It holds no
	// token.
	Presented string
	Claim     Claim
}

// Signer is what an exchange signs as.
type Signer struct {
	Record Record
	Key    *rsa.PrivateKey
}

// Token is an exchanged access token and its lifetime.
type Token struct {
	Value    string
	Lifetime time.Duration
}

// Rotation is one send of ROT-1's request.
type Rotation struct {
	// Bearer is the token the request carries (AUTH-1).
	Bearer    string
	Record    Record
	Key       *rsa.PrivateKey
	Successor *rsa.PrivateKey
}

var (
	// ErrNotRegistered is a call that needs a record where none is
	// bound.
	ErrNotRegistered = errorx.New(errorx.KindFailedPrecondition,
		"identity: not registered with garam")
	// ErrTokenPresented is a registration token presented before
	// (REG-7).
	ErrTokenPresented = errorx.New(errorx.KindAlreadyExists,
		"identity: the registration token was presented before")
	// ErrRefused is a request garam decided against.
	ErrRefused = errorx.New(errorx.KindPermissionDenied,
		"identity: garam refused the request")
	// ErrInvalidClient is an exchange refused as invalid_client: the
	// key authenticates no record, or the assertion is untimely or
	// replayed. garam answers one code for all of them, so this alone
	// does not say the record is gone.
	ErrInvalidClient = errorx.New(errorx.KindUnauthenticated,
		"identity: garam refused the key (invalid_client)")
	// ErrClientRevoked is an invalid_client garam told apart: the
	// record is gone or its key withdrawn, and the connector must
	// register again (interface 4, `OAuthError.reason`).
	ErrClientRevoked = errorx.New(errorx.KindUnauthenticated,
		"identity: garam no longer holds the record")
	// ErrUnauthorized is a 401 to a request carrying a token.
	ErrUnauthorized = errorx.New(errorx.KindUnauthenticated,
		"identity: garam refused the access token")
	// ErrKeyConflict is a rotation answered 409 (ROT-4).
	ErrKeyConflict = errorx.New(errorx.KindAborted,
		"identity: garam holds another key live on the record")
	// ErrUnanswered is a request with no usable answer: it may or may
	// not have taken place.
	ErrUnanswered = errorx.New(errorx.KindUnavailable,
		"identity: garam did not answer")
)

// ThrottledError is a 429, with the wait garam asked for.
type ThrottledError struct{ After time.Duration }

func (e *ThrottledError) Error() string {
	return "identity: garam throttled the request for " + e.After.String()
}

// RetryAfter is the wait garam asked for.
func (e *ThrottledError) RetryAfter() time.Duration { return e.After }

// Kind classifies the error for errorx.
func (*ThrottledError) Kind() errorx.Kind {
	return errorx.KindResourceExhausted
}
