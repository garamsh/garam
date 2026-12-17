// Package declaration holds what interface 4's declarations route
// answers and what a connector makes of each declaration: the feed's
// pages, each declaration's outcome, and the admission and garam marker
// of a declared object (interface 1 DECL-7 to DECL-11).
package declaration

import (
	"encoding/json"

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
	// reason of the place it serves, such as a workspace provider that
	// cannot host the bot.
	Refused Result = "refused"
)

// Outcome is one declaration's result at a generation.
type Outcome struct {
	Generation int64
	Result     Result
	Message    string
}

// Marker is the declaration a garam-owned object was applied from.
type Marker struct {
	Record     string
	ID         string
	Generation int64
}

var (
	// ErrCursorExpired is a cursor garam no longer takes (DECL-6).
	ErrCursorExpired = errorx.New(errorx.KindFailedPrecondition,
		"declaration: the cursor expired")
	// ErrInvalidObject is an object interface 1 does not admit.
	ErrInvalidObject = errorx.New(errorx.KindInvalidArgument,
		"declaration: the object is not admitted")
)
