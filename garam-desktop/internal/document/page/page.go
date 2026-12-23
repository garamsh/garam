package page

import (
	"encoding/json"
	"time"

	"github.com/garamsh/garam/lib/cowork"
)

// Page is one page of a personal Cowork, as it is sealed in its file.
// Everything but the ID is inside the seal.
type Page struct {
	ID string `json:"id"`
	// Parent is the ID of the page above, empty at the top. A trashed
	// page keeps its parent (ADR-0356 decision 10).
	Parent   string          `json:"parent"`
	Position int             `json:"position"`
	Kind     cowork.PageKind `json:"kind"`
	// Reserved marks the pages garam keeps at the top: "memory" and
	// "trash".
	Reserved string `json:"reserved,omitempty"`
	Title    string `json:"title"`
	Body     string `json:"body"`
	// Properties are the values by property ID, each in the form its
	// kind gives it (ADR-0363 decision 4).
	Properties map[cowork.PropertyID]json.RawMessage `json:"properties"`
	// Sheet is what the page says of its children, nil for a page
	// that says nothing.
	Sheet *cowork.Sheet `json:"sheet,omitempty"`
	// OwnSheet marks a sheet made for the page's own properties alone,
	// which does not make the page a drawer (ADR-0409).
	OwnSheet bool `json:"ownSheet,omitempty"`
	// TrashedAt marks the page in the trash.
	TrashedAt *time.Time `json:"trashedAt,omitempty"`
	File      *FileInfo  `json:"file,omitempty"`
	// Runs are the runs of bots on the page, the oldest first.
	Runs []Run `json:"runs,omitempty"`
	// Tasks is what the personal tasks keep beside the page, as
	// document.TaskRecord encodes. A version holds none.
	Tasks json.RawMessage `json:"tasks,omitempty"`
	// Extra keeps what the first-start reshape found and no field of a
	// page holds, verbatim: a value a drawer defined no field for, a key
	// of an old file's head, the shown view of a drawer. Nothing the
	// person kept is dropped.
	Extra     map[string]json.RawMessage `json:"extra,omitempty"`
	Author    string                     `json:"author"`
	Editor    string                     `json:"editor"`
	Version   int                        `json:"version"`
	CreatedAt time.Time                  `json:"createdAt"`
	ChangedAt time.Time                  `json:"changedAt"`
}

// FileInfo is what a file page's file is. A file kept in pieces has an
// ID, new for every upload, and the key that seals its pieces, which is
// sealed with the page. One without an ID is an earlier release's, kept
// whole in "<page ID>.file.cw".
type FileInfo struct {
	MediaType string `json:"mediaType"`
	Bytes     int    `json:"bytes"`
	ID        string `json:"id,omitempty"`
	Key       []byte `json:"key,omitempty"`
	Name      string `json:"name,omitempty"`
}

// Run is one run of a bot on a page.
type Run struct {
	Bot     string    `json:"bot"`
	At      time.Time `json:"at"`
	Outcome string    `json:"outcome"`
	Note    string    `json:"note,omitempty"`
}

// Version is a page as one of its changes left it.
type Version struct {
	Page
	// Cause is what made it: create, edit, move, trash, restore, file
	// or run.
	Cause string `json:"cause"`
	// Name is what the person called this version.
	Name string `json:"name,omitempty"`
	// Path is where the page lay, the titles from the top.
	Path string `json:"path"`
	// ParentSheet is the sheet of the page's parent when the version was
	// made, which names the properties its values are keyed by.
	ParentSheet *cowork.Sheet `json:"parentSheet,omitempty"`
}
