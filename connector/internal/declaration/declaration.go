// Package declaration follows the declarations garam places on this
// computer's record (interface 4) and carries each into the daemon as
// an object owned by garam (interface 12).
//
// It sends no report. Outcomes and orphans are fields of interface 4's
// one whole-view report (REP-1), whose sender reads them from Service.
package declaration

import (
	"encoding/json"
	"time"

	"github.com/garamsh/garam/lib/errorx"
)

// Op is what a change does.
type Op string

// The changes of the feed (DECL-2).
const (
	OpApply  Op = "apply"
	OpDelete Op = "delete"
)

// Change is one change of the feed. Object is empty for a delete.
type Change struct {
	Op         Op
	ID         string
	Generation int64
	Object     json.RawMessage
}

// Page is one answer of the feed.
type Page struct {
	Cursor string
	// More asks for the next page at once (DECL-5).
	More    bool
	Changes []Change
}

// Result is how a declaration came out (REP-1).
type Result string

// The results a report carries.
const (
	Applied             Result = "applied"
	Conflict            Result = "conflict"
	Invalid             Result = "invalid"
	NamespaceNotWatched Result = "namespaceNotWatched"
	// Refused is a declaration the connector will not carry out for a
	// reason of the place it serves: a plan's cap, or a workspace
	// provider that cannot host the bot.
	Refused Result = "refused"
)

// ReasonConcurrentBotCap is the reason of a Refused outcome for a Bot
// past the cap of concurrent bots its organization's plan admits,
// which garam acts on (interface 4 DECL-12, release 0.7.0).
const ReasonConcurrentBotCap = "concurrentBotCap"

// Outcome is one declaration's result at a generation.
type Outcome struct {
	Generation int64
	Result     Result
	Message    string
	// Reason is why a Refused outcome was refused, for garam to act on,
	// and empty for any other outcome or a refusal garam does not act on.
	Reason string
}

// Outcomes is every declaration's outcome, by identifier, under the
// record they were received for. A declaration not carried out yet has
// none.
type Outcomes struct {
	Record string
	ByID   map[string]Outcome
}

// Marker is the declaration a garam-owned object was applied from.
type Marker struct {
	Record     string
	ID         string
	Generation int64
}

// Object is one object of the place, as far as this package reads it.
type Object struct {
	Kind  string
	Name  string
	Owner string
	// FromFile is an object only its file changes.
	FromFile bool
	Revision string
	// Stamp is the same for as long as the object is not written or
	// made again, whatever becomes of its status. It is empty where
	// the connector did not write the object.
	Stamp string
	// Marker is nil where the object carries no valid garam marker.
	Marker *Marker
}

var (
	// ErrCursorExpired is a cursor garam no longer takes (DECL-6).
	ErrCursorExpired = errorx.New(errorx.KindFailedPrecondition,
		"declaration: the cursor expired")
	// ErrUnbound is a write the place refuses because it holds no
	// `garam` binding yet.
	ErrUnbound = errorx.New(errorx.KindFailedPrecondition,
		"declaration: the daemon holds no garam binding")
	// ErrHeld is a write to an object that is not garam's to change.
	ErrHeld = errorx.New(errorx.KindAlreadyExists,
		"declaration: another owner holds the object")
	// ErrInvalidObject is an object the place does not admit.
	ErrInvalidObject = errorx.New(errorx.KindInvalidArgument,
		"declaration: the daemon does not admit the object")
	// ErrNamespace is an object of a namespace the place does not
	// hold.
	ErrNamespace = errorx.New(errorx.KindInvalidArgument,
		"declaration: the daemon does not watch the namespace")
	// ErrChanged is a write whose precondition no longer holds.
	ErrChanged = errorx.New(errorx.KindAborted,
		"declaration: the object changed")
)

// retryAfter is an error that names the wait it asks for.
type retryAfter interface{ RetryAfter() time.Duration }
