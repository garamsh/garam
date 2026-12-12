package document

import (
	"context"
	"time"

	"github.com/garamsh/garam/lib/errorx"
)

// Repository keeps documents, their versions and live state, their
// folders and rules, and the suggestions and draft copies made of them.
type Repository interface {
	// Add keeps d with its first version and its Yjs state.
	Add(ctx context.Context, d Document, first Version, state []byte) error
	// List answers every document without its content, the one changed
	// last first.
	List(ctx context.Context) ([]Summary, error)
	// Get answers the document id as its latest version left it. None
	// is ErrUnknown.
	Get(ctx context.Context, id string) (Document, error)
	// Remove forgets the document id and all that is kept of it. None
	// is ErrUnknown.
	Remove(ctx context.Context, id string) error

	// PutImage keeps i over one of its id, then forgets the other images
	// of its canvas that limits.Keep refuses, and refuses i, with
	// ErrImage, where the canvas would hold more than the limits allow.
	PutImage(ctx context.Context, i Image, limits ImageLimits) error
	// Images answers the images of the canvas id, with their bytes.
	Images(ctx context.Context, id string) ([]Image, error)

	// Head answers where the document's editing stands, and Live that
	// with its Yjs state as it is kept. None is ErrUnknown.
	Head(ctx context.Context, id string) (Head, error)
	Live(ctx context.Context, id string) (Live, error)
	// Write keeps one step of the document's editing, in one step no
	// other process comes between, and answers the revision after it.
	// A revision that is no longer the document's is ErrStale.
	Write(ctx context.Context, w Write) (int64, error)
	// Compact keeps state in place of the document's state and update
	// log, and answers the revision after it, or ErrStale.
	Compact(ctx context.Context, id string, revision int64, state []byte) (int64, error)

	// Versions answers the document's versions, the first first,
	// without their content.
	Versions(ctx context.Context, id string) ([]Version, error)
	// Version answers the version number of the document id. None is
	// ErrUnknownVersion.
	Version(ctx context.Context, id string, number int) (Version, error)

	// AddFolder keeps f.
	AddFolder(ctx context.Context, f Folder) error
	// Folders answers every folder by name, and Rules every rule,
	// those at the top included.
	Folders(ctx context.Context) ([]Folder, error)
	Rules(ctx context.Context) ([]Rule, error)
	// ChangeFolder lets change alter the folder id and keeps it. None
	// is ErrUnknownFolder.
	ChangeFolder(ctx context.Context, id string, change func(*Folder) error) (Folder, error)
	// RemoveFolder forgets the folder id and its rules. One holding a
	// document or a folder is ErrFolderNotEmpty.
	RemoveFolder(ctx context.Context, id string) error
	// SetRule keeps r in place of the participant's rule in its folder,
	// or removes that rule where r's level is empty.
	SetRule(ctx context.Context, r Rule) error
	// Move puts the document id in folder.
	Move(ctx context.Context, id, folder string) (Summary, error)

	// AddSuggestion keeps s.
	AddSuggestion(ctx context.Context, s Suggestion) error
	// Suggestions answers the open suggestions on the document, oldest
	// first.
	Suggestions(ctx context.Context, document string) ([]Suggestion, error)
	// Suggestion answers one. None is ErrUnknownSuggestion.
	Suggestion(ctx context.Context, id string) (Suggestion, error)

	// AddCopy keeps c.
	AddCopy(ctx context.Context, c Copy) error
	// Copies answers the open draft copies of the document, oldest
	// first, without their content.
	Copies(ctx context.Context, document string) ([]Copy, error)
	// Copy answers one with its content. None is ErrUnknownCopy.
	Copy(ctx context.Context, id string) (Copy, error)
	// ChangeCopy lets change alter the open copy id and keeps it.
	ChangeCopy(ctx context.Context, id string, change func(*Copy) error) (Copy, error)

	// Decide closes an open suggestion or copy as d says. One no longer
	// open is ErrDecided.
	Decide(ctx context.Context, d Decision) error
}

// ErrStale is a write over a revision of a document another write has
// moved on from.
var ErrStale = errorx.NewWithCode(errorx.KindAborted, "document.stale", "the document changed in another process", nil)

// Head is where a document's editing stands: the revision its state is
// at, its latest version, and whose live edits no version records yet.
type Head struct {
	Revision int64
	Latest   int
	Pending  string
}

// Live is a document's Yjs state as it is kept: a state and the updates
// after it.
type Live struct {
	Head
	// State is empty for a document kept before its content was Yjs
	// state, which is then made from the latest version's content.
	State   []byte
	Updates [][]byte
}

// Write is one step of a document's editing.
type Write struct {
	Document string
	Revision int64
	// Update is a change to the Yjs state, if it holds one.
	Update []byte
	// Pending is who made Update live, kept until a version records
	// it. The hub's own update comes with its Version instead.
	Pending string
	// Version records the content as it stands, makes the document
	// what it says and clears Pending.
	Version *Version
	// Settle clears Pending where the live edits left the content as
	// the latest version has it.
	Settle bool
	// Decision closes the suggestion or copy the version applies.
	Decision *Decision
}

// Decision closes a suggestion or a draft copy.
type Decision struct {
	// Suggestion or Copy names what is closed.
	Suggestion string
	Copy       string
	State      State
	By         string
	At         time.Time
}
