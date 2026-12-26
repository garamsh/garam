package document

import (
	"encoding/json"
	"time"

	"github.com/garamsh/garam/lib/cowork"
	"github.com/garamsh/garam/lib/errorx"
)

// The shapes the page's CoworkPort reads and writes (ADR-0370): a page
// of either space, in the JSON of the platform's page family
// (ADR-0363), so the two spaces answer alike.

// ErrStalePage refuses a write made over a version that is no longer
// the latest.
var ErrStalePage = errorx.NewWithCode(errorx.KindAlreadyExists, "cowork.stale", "the page changed since the version this was written over", nil)

// CoworkPage is one page.
type CoworkPage struct {
	ID     string `json:"id"`
	Parent string `json:"parent,omitempty"`
	Title  string `json:"title"`
	// Body is nil where the answer carries none, as a list's does; a
	// page answered whole says an empty one.
	Body       *string                    `json:"body,omitempty"`
	Kind       cowork.PageKind            `json:"kind"`
	Properties map[string]json.RawMessage `json:"properties"`
	Sheet      cowork.Sheet               `json:"sheet"`
	// Order is the place among the pages beside it, from 1.
	Order     int        `json:"order"`
	Editor    string     `json:"editor"`
	ChangedAt time.Time  `json:"changedAt"`
	Version   int        `json:"version"`
	TrashedAt *time.Time `json:"trashedAt,omitempty"`
	// Role is what the person may do here: view, comment, edit or
	// manage.
	Role string `json:"role"`
	// Shared is set on an organization's page that is shared with anybody
	// but the person.
	Shared bool `json:"shared,omitempty"`
	// CommentsState is nil where nothing tells of the page's comments.
	CommentsState *CommentsState `json:"commentsState,omitempty"`
	// File is set on a file page.
	File *CoworkPageFile `json:"file,omitempty"`
	// Reserved is `skills` on the page an organization's skills are
	// made under (ADR-0429); no other reserved page is read.
	Reserved string `json:"reserved,omitempty"`
}

// CoworkPageList is the pages of a space, and what was read of the
// space with them.
type CoworkPageList struct {
	Pages []CoworkPage `json:"pages"`
	// Drawers says the space is known to keep drawers: this PC's always,
	// an organization's where its server says so.
	Drawers bool `json:"drawers"`
}

// CoworkPageFile is what a list tells of a file page's file.
type CoworkPageFile struct {
	Type string `json:"type"`
	Size int64  `json:"size"`
}

// CoworkPageEdit is a change of a page's title, its body or both, over
// the version it was written over.
type CoworkPageEdit struct {
	Title   *string `json:"title"`
	Body    *string `json:"body"`
	Version int     `json:"version"`
}

// CoworkErrandAuthor is a bot that wrote on an errand and the assignee
// it wrote for.
type CoworkErrandAuthor struct {
	Bot CommentPerson `json:"bot"`
	For CommentPerson `json:"for"`
}

// CoworkPageVersion is a page as one version left it.
type CoworkPageVersion struct {
	Version int       `json:"version"`
	At      time.Time `json:"at"`
	Editor  string    `json:"editor"`
	Authors []string  `json:"authors"`
	// Errands are those of Authors that wrote on an errand.
	Errands    []CoworkErrandAuthor       `json:"errands,omitempty"`
	Name       string                     `json:"name,omitempty"`
	Title      string                     `json:"title"`
	Body       *string                    `json:"body,omitempty"`
	Properties map[string]json.RawMessage `json:"properties"`
}
