package page

import (
	"slices"
	"time"

	"github.com/garamsh/garam/cowork/internal/platform"
	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/grn"
)

// Kind is what a document is for (ADR-0215 §3).
type Kind string

const (
	KindNote         Kind = "note"
	KindMeeting      Kind = "meeting"
	KindTask         Kind = "task"
	KindConversation Kind = "conversation"
)

// Valid reports whether k is one of the four kinds.
func (k Kind) Valid() bool {
	return slices.Contains([]Kind{KindNote, KindMeeting, KindTask, KindConversation}, k)
}

// Scope is where a document is placed. It places and restricts
// nobody: the reader list restricts (ADR-0215 §4).
type Scope string

const (
	ScopeMine         Scope = "mine"
	ScopeTeam         Scope = "team"
	ScopeOrganisation Scope = "organisation"
)

// Valid reports whether s is one of the three scopes.
func (s Scope) Valid() bool {
	return slices.Contains([]Scope{ScopeMine, ScopeTeam, ScopeOrganisation}, s)
}

// Status is where a task stands.
type Status string

const (
	StatusTodo  Status = "todo"
	StatusDoing Status = "doing"
	StatusDone  Status = "done"
)

// Valid reports whether s is one of the three statuses.
func (s Status) Valid() bool {
	return slices.Contains([]Status{StatusTodo, StatusDoing, StatusDone}, s)
}

// maxAttendees bounds a document's attendee list.
const maxAttendees = 200

var (
	ErrInvalidKind   = errorx.New(errorx.KindInvalidArgument, "a kind is note, meeting, task or conversation")
	ErrInvalidScope  = errorx.New(errorx.KindInvalidArgument, "a scope is mine, team or organisation")
	ErrInvalidStatus = errorx.New(errorx.KindInvalidArgument, "a status is todo, doing or done")
	ErrInvalidDue    = errorx.New(errorx.KindInvalidArgument, "a due date is a day, as YYYY-MM-DD")
	// ErrTeamScope is a team named without the team scope, or the team
	// scope without a team.
	ErrTeamScope = errorx.New(errorx.KindInvalidArgument, "a team scope names a team, and no other scope does")
	// ErrNotAMember is an owner, attendee or assignee that is no
	// person's or bot's GRN.
	ErrNotAMember = errorx.New(errorx.KindInvalidArgument, "an owner, attendee or assignee is a person's or a bot's GRN")
	// ErrTaskField is a status, assignee or due date on a document
	// that is not a task.
	ErrTaskField = errorx.New(errorx.KindInvalidArgument, "only a task has an assignee, a status and a due date")
	// ErrTooManyAttendees is a list longer than maxAttendees.
	ErrTooManyAttendees = errorx.New(errorx.KindInvalidArgument, "a document has at most 200 attendees")
	// ErrScopeFromParent is a scope or team set on a document beneath
	// another, which takes its parent's.
	ErrScopeFromParent = errorx.New(errorx.KindFailedPrecondition, "a document beneath another takes its parent's scope and team")
	// ErrNotOnList is a caller the platform allows who is not on the
	// reader list of a document (ADR-0215 §4).
	ErrNotOnList = errorx.New(errorx.KindPermissionDenied, "not on this document's reader list")
)

// member checks that g names a person or a bot. Whether it belongs to
// the organization is the platform's directory's to say, which cowork
// does not ask (ADR-0215 §1).
func member(g grn.GRN) error {
	if g.Validate() != nil || (g.ServiceType != "user" && !platform.IsBot(g)) {
		return ErrNotAMember
	}
	return nil
}

// check refuses a document whose fields do not fit one another. It
// reads the page as it would be stored.
func (p Page) check() error {
	switch {
	case !p.Kind.Valid():
		return ErrInvalidKind
	case !p.Scope.Valid():
		return ErrInvalidScope
	case (p.Scope == ScopeTeam) != (p.Team != ""):
		return ErrTeamScope
	case len(p.Attendees) > maxAttendees:
		return ErrTooManyAttendees
	}
	if err := member(p.Owner); err != nil {
		return err
	}
	for _, a := range p.Attendees {
		if err := member(a); err != nil {
			return err
		}
	}
	if p.Kind != KindTask {
		if !p.Assignee.IsZero() || p.Status != "" || p.Due != "" {
			return ErrTaskField
		}
		return nil
	}
	if !p.Status.Valid() {
		return ErrInvalidStatus
	}
	if !p.Assignee.IsZero() {
		if err := member(p.Assignee); err != nil {
			return err
		}
	}
	if p.Due != "" {
		if _, err := time.Parse(DateLayout, p.Due); err != nil {
			return ErrInvalidDue
		}
	}
	return nil
}

// DateLayout is how a due date is written: a day, in no time zone.
const DateLayout = time.DateOnly

// distinctGRNs answers the GRNs without repeats, in order.
func distinctGRNs(in []grn.GRN) []grn.GRN {
	var out []grn.GRN
	for _, g := range in {
		if !slices.Contains(out, g) {
			out = append(out, g)
		}
	}
	return out
}

// onList reports whether who may read a document whose list is its
// owner's and attendees': the list of a `mine` document. A document of
// another scope has none.
func (p Page) onList(who grn.GRN) bool {
	return p.Scope != ScopeMine || p.Owner == who || slices.Contains(p.Attendees, who)
}

// Described answers the page with the document fields in set, the
// kind, scope and team resolved against the parent a caller moves it
// under. A scope set without a team takes the team off, and a team set
// without a scope keeps the scope it has. Title, parent and position
// are the tree's, which a repository places.
func (p Page) Described(in UpdateInput) Page {
	if in.Scope != nil {
		p.Scope = *in.Scope
		p.Team = ""
	}
	if in.Team != nil {
		p.Team = *in.Team
	}
	if in.Owner != nil {
		p.Owner = *in.Owner
	}
	if in.Attendees != nil {
		p.Attendees = distinctGRNs(*in.Attendees)
	}
	if in.Assignee != nil {
		p.Assignee = *in.Assignee
	}
	if in.Status != nil {
		p.Status = *in.Status
	}
	if in.Due != nil {
		p.Due = *in.Due
	}
	return p
}

// Under answers the page placed beneath parent: it takes the parent's
// scope and team.
func (p Page) Under(parent Page) Page {
	p.Scope, p.Team = parent.Scope, parent.Team
	return p
}
