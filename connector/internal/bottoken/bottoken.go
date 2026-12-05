// Package bottoken obtains a garam bot token for a Bot's process at
// this computer: it serves interface 6 (garam-bot bot-token v1alpha1)
// to the daemon's host child, and keeps the daemon's `garam` controller
// binding that names that server (ADR-0212).
package bottoken

import (
	"strings"
	"time"

	"github.com/garamsh/garam/lib/errorx"
)

// Audience is the one audience a place credential for this server
// names (CRED-2).
const Audience = "garam-connector"

// BindingName is the daemon's controller binding of garam.
const BindingName = "garam"

// Request is one call of interface 6.
type Request struct {
	// Credential is the place's, empty where none was carried.
	Credential string
	// Proofs and Bots are every DPoP and Garam-Bot header given.
	Proofs []string
	Bots   []string
}

// Token is garam's answer for a bot (TOK-1).
type Token struct {
	Value     string
	Type      string
	ExpiresIn time.Duration
}

// BotGRN names the bot of declaration id in record's organization
// (EXCH-1, ADR-0189).
func BotGRN(record, id string) (string, error) {
	rest, ok := strings.CutPrefix(record, "grn:")
	org, resource, found := strings.Cut(rest, "/")
	if !ok || !found || org == "" || !strings.HasPrefix(resource, "iam/") {
		return "", errorx.New(errorx.KindInternal,
			"bottoken: the record is not a record GRN")
	}
	return "grn:" + org + "/iam/bot/" + id, nil
}

var (
	// ErrCredential is a place credential that is not accepted.
	ErrCredential = errorx.New(errorx.KindUnauthenticated,
		"bottoken: the place credential is not accepted")
	// ErrUnknownBot is a request naming no garam-owned bot of the
	// host.
	ErrUnknownBot = errorx.New(errorx.KindNotFound,
		"bottoken: no garam-owned bot of that name")
	// ErrRefused is an exchange garam refused for the bot.
	ErrRefused = errorx.New(errorx.KindPermissionDenied,
		"bottoken: garam refused the bot")
	// ErrActorRefused is garam's 401 to the connector's own token.
	ErrActorRefused = errorx.New(errorx.KindUnauthenticated,
		"bottoken: garam refused the connector's token")
	// ErrUnavailable is garam or the daemon not answering.
	ErrUnavailable = errorx.New(errorx.KindUnavailable,
		"bottoken: cannot answer now")
)

// The proof refusals relayed to the client.
const (
	CodeUseNonce     = "use_dpop_nonce"
	CodeInvalidProof = "invalid_dpop_proof"
)

// ProofError asks the client to sign again, or refuses its proof.
type ProofError struct {
	Code string
	// Nonce is garam's, where one is held.
	Nonce string
	// TokenURL is the htu a proof names.
	TokenURL string
}

func (e *ProofError) Error() string {
	return "bottoken: proof refused: " + e.Code
}

// Kind classifies the error for errorx.
func (*ProofError) Kind() errorx.Kind { return errorx.KindInvalidArgument }

// LimitedError is a limit reached, the bot's or garam's.
type LimitedError struct {
	// After is the wait to answer, zero where none was given.
	After time.Duration
}

func (e *LimitedError) Error() string {
	return "bottoken: the exchanges are limited"
}

// Kind classifies the error for errorx.
func (*LimitedError) Kind() errorx.Kind {
	return errorx.KindResourceExhausted
}
