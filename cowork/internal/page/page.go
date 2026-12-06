// Package page is cowork's document tree: an organization's pages,
// each under at most one parent and ordered among its siblings
// (ADR-0127), each a document of a kind and a scope (ADR-0215). A
// page's content is its Yjs document, which package collab keeps; this
// package keeps what names, places and describes the page.
package page

import (
	"time"

	"github.com/garamsh/garam/cowork/internal/platform"
	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/grn"
)

// ServiceType is a page's GRN type (ADR-0127).
const ServiceType = "page"

// Page is one page of an organization's tree. Every field is one the
// store writes and reads back, so they are exported and the store
// restores a row from outside this package.
type Page struct {
	ID string
	// Org is the identifier of the organization that owns the page.
	Org string
	// Parent is the ID of the page this one sits under, empty at the
	// top of the tree.
	Parent string
	Title  string
	// Position orders the page among its siblings, lowest first.
	Position  int
	CreatedBy grn.GRN
	CreatedAt time.Time
	UpdatedAt time.Time
	// Kind, Scope and Team place the document (ADR-0215 §3). Team
	// names the team of a team scope and is empty for every other.
	Kind  Kind
	Scope Scope
	Team  string
	// Owner is the person or bot the document is its own to.
	Owner grn.GRN
	// Attendees are who a meeting or conversation is with, in the
	// order they were named.
	Attendees []grn.GRN
	// Assignee, Status and Due are a task's. A document of another
	// kind holds none: Assignee is the zero GRN and Status and Due
	// are empty. Due is a day, as task.DateLayout writes it.
	Assignee grn.GRN
	Status   Status
	Due      string
}

// GRN is the page's resource name under its organization (ADR-0001).
func (p Page) GRN() grn.GRN {
	return grn.New(p.Org, ServiceType, p.ID)
}

// CreateInput is a new page: its title, and the page it goes under,
// empty for the top of the tree. It goes after its last sibling.
//
// The rest places and describes the document and may be left out: Kind
// is a note, Scope the organisation, and Owner the caller. A task's
// Status is todo where it is left out. A document under a parent takes
// the parent's scope and team, and Scope or Team naming another is
// refused.
type CreateInput struct {
	Title     string
	Parent    string
	Kind      Kind
	Scope     Scope
	Team      string
	Owner     grn.GRN
	Attendees []grn.GRN
	Assignee  grn.GRN
	Status    Status
	Due       string
}

// UpdateInput changes what it sets and leaves the rest. Parent set to
// an empty string moves the page to the top of the tree. Position is
// its place among its new siblings, and placing it there moves the
// siblings from that place on down by one.
//
// A document's kind never changes. Scope and Team are set together
// with the scope they belong to, and only on a document at the top of
// the tree: one beneath another takes its parent's, and moving it
// under a parent, or changing a top document's scope, sets them on
// every document beneath it. Attendees replaces the list, Assignee set
// to the zero GRN takes the assignee off, and Due set to an empty
// string the due date; those and Status are a task's alone.
type UpdateInput struct {
	Title     *string
	Parent    *string
	Position  *int
	Scope     *Scope
	Team      *string
	Owner     *grn.GRN
	Attendees *[]grn.GRN
	Assignee  *grn.GRN
	Status    *Status
	Due       *string
}

// maxTitle is the longest title a page takes, in bytes.
const maxTitle = 500

var (
	ErrPageNotFound = errorx.New(errorx.KindNotFound, "page not found")
	// ErrPageCycle is a move that would put a page under itself or
	// one of its descendants.
	ErrPageCycle        = errorx.New(errorx.KindFailedPrecondition, "a page cannot go under itself or a page beneath it")
	ErrTitleTooLong     = errorx.New(errorx.KindInvalidArgument, "a page title is at most 500 bytes")
	ErrPositionNegative = errorx.New(errorx.KindInvalidArgument, "a position is zero or more")
)

// nameable answers ErrPageNotFound for an id no GRN can name: such an
// id cannot identify a page, so there is no decision to ask for. It is
// asked before the platform is, and an organization that is no GRN is
// left to the decision's own refusal.
func nameable(org, id string) error {
	if !platform.Nameable(org, ServiceType, id) {
		return ErrPageNotFound
	}
	return nil
}
