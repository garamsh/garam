// Package document owns the hub's documents: a title, a description and
// content in md, html or txt, kept in folders and edited together by
// people and bots (ADR-0219 decision 18, ADR-0228).
package document

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/garamsh/garam/lib/errorx"
)

// Format is how a document's content is written.
type Format string

// The formats a document's content is in.
const (
	FormatMarkdown Format = "md"
	FormatHTML     Format = "html"
	FormatText     Format = "txt"
	// FormatCanvas is pages of drawn elements (ADR-0229).
	FormatCanvas Format = "canvas"
)

// Formats are the formats a document may be in.
var Formats = []Format{FormatMarkdown, FormatHTML, FormatText, FormatCanvas}

// The limits on what a document says. Content is counted in bytes of
// UTF-8 and holds no control character but a tab or a line break, so
// that a bot reads even the largest document in one tool answer: its
// content is carried once, escaped as JSON twice, at most six bytes for
// each byte, within the 1 MiB interface 12 carries. A title, a
// description, a folder's name and a note are counted in characters.
const (
	MaxContentBytes  = 128 << 10
	MaxTitleRunes    = 200
	MaxDescribeRunes = 1000
)

// Summary is a document without its content, as a list shows it.
type Summary struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Format      Format `json:"format"`
	// Folder is the folder the document is in, empty at the top.
	Folder string `json:"folder"`
	// Author is the participant that created the document.
	Author string `json:"author"`
	// Editor is the participant that last changed it, its author until
	// another does.
	Editor string `json:"editor"`
	// Version is the number of its latest version, 1 when created.
	Version   int       `json:"version"`
	CreatedAt time.Time `json:"createdAt"`
	ChangedAt time.Time `json:"changedAt"`
}

// Document is a document with its content.
type Document struct {
	Summary
	Content string `json:"content"`
}

// Draft is what a participant writes of a document. Who wrote it is the
// caller's identity, never the draft's.
type Draft struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	Content     string `json:"content"`
	Format      Format `json:"format"`
	// Folder is where a new document goes, empty for the top. A change
	// leaves a document where it is.
	Folder string `json:"folder"`
	// Version is the version a change was written over: what it does
	// to that version's content is merged into what others wrote since.
	// Zero writes the content over the latest version as it is.
	Version int `json:"version"`
}

var (
	// ErrTitle is a document with no title, or one too long.
	ErrTitle = errorx.New(errorx.KindInvalidArgument,
		fmt.Sprintf("a document needs a title of at most %d characters", MaxTitleRunes))
	// ErrDescription is a description too long.
	ErrDescription = errorx.New(errorx.KindInvalidArgument,
		fmt.Sprintf("a document's description is at most %d characters", MaxDescribeRunes))
	// ErrFormat is content in a format the hub does not keep.
	ErrFormat = errorx.New(errorx.KindInvalidArgument, "a document's format is md, html, txt or canvas")
	// ErrTooLarge is content over MaxContentBytes.
	ErrTooLarge = errorx.New(errorx.KindInvalidArgument,
		fmt.Sprintf("a document's content is at most %d bytes (%d KiB)", MaxContentBytes, MaxContentBytes>>10))
	// ErrEncoding is content, a title or a description that is not UTF-8,
	// or that holds a control character but a tab or a line break.
	ErrEncoding = errorx.New(errorx.KindInvalidArgument,
		"a document is text in UTF-8, with no control character but a tab or a line break")
	// ErrAuthor is a writer that is no participant of the hub.
	ErrAuthor = errorx.New(errorx.KindInvalidArgument, "a document is written by a participant")
	// ErrUnknown is a document the hub does not hold.
	ErrUnknown = errorx.New(errorx.KindNotFound, "no such document")
	// ErrSuggestOnly is a direct change by a participant who may only
	// suggest in the document's folder.
	ErrSuggestOnly = errorx.New(errorx.KindPermissionDenied,
		"you may only suggest changes to this document: suggest the change or write a draft copy")
	// ErrConflict is a change written over an earlier version whose
	// place others have changed since, so it does not merge.
	ErrConflict = errorx.New(errorx.KindAborted,
		"the document changed where this was written since its version: "+
			"read the latest version and write it again over that")
	// ErrNoChange is a change that changes nothing.
	ErrNoChange = errorx.New(errorx.KindInvalidArgument, "this changes nothing")
	// ErrOwnerOnly is something only the owner does.
	ErrOwnerOnly = errorx.New(errorx.KindPermissionDenied, "only the owner does this")
)

// Kind says what made a version.
type Kind string

// The kinds of a Version.
const (
	// KindCreate is the document as it was created.
	KindCreate Kind = "create"
	// KindEdit is a direct change: a change through the hub, or the
	// edits a participant made live until the hub recorded them.
	KindEdit Kind = "edit"
	// KindSuggestion is a suggestion accepted.
	KindSuggestion Kind = "suggestion"
	// KindCopy is a draft copy applied.
	KindCopy Kind = "copy"
	// KindUndo is an earlier version undone.
	KindUndo Kind = "undo"
)

// Version is one step of a document's history. Every change to it is
// one, and each but the first can be undone by a later one.
type Version struct {
	Number int  `json:"number"`
	Kind   Kind `json:"kind"`
	// Author is the participant that made the change: who edited,
	// accepted a suggestion, applied a copy or undid.
	Author string `json:"author"`
	// AuthorKind tells a person from a bot, as the history shows them.
	AuthorKind string `json:"authorKind"`
	// From is who suggested or wrote the copy, for those kinds.
	From string `json:"from,omitempty"`
	// Source is the suggestion or copy applied, for those kinds.
	Source string `json:"source,omitempty"`
	// Undoes is the version an undo undid.
	Undoes int       `json:"undoes,omitempty"`
	At     time.Time `json:"at"`
	// Title, Description, Format and Content are the document as the
	// version left it. A history leaves Content out.
	Title       string `json:"title"`
	Description string `json:"description"`
	Format      Format `json:"format"`
	Content     string `json:"content,omitempty"`
}

// Level is how a participant changes the documents in a folder. Every
// participant reads every document.
type Level string

// The levels of access.
const (
	// LevelEdit changes a document directly.
	LevelEdit Level = "edit"
	// LevelSuggest only suggests changes and writes draft copies, which
	// one who edits accepts or applies.
	LevelSuggest Level = "suggest"
)

// Folder holds documents and folders. The rules on a folder hold for
// what is in it, down to the next folder with a rule for the same
// participant.
type Folder struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Parent is the folder it is in, empty at the top.
	Parent string `json:"parent"`
	// Creator is the participant that made it, who edits in it unless a
	// rule says otherwise.
	Creator   string    `json:"creator"`
	CreatedAt time.Time `json:"createdAt"`
	Rules     []Rule    `json:"rules"`
}

// Rule sets a participant's level in a folder, and at the top where
// its folder is empty.
type Rule struct {
	Folder      string `json:"folder"`
	Participant string `json:"participant"`
	Level       Level  `json:"level"`
}

// NewFolder is what a participant gives to make a folder.
type NewFolder struct {
	Name   string `json:"name"`
	Parent string `json:"parent"`
}

// State is where a suggestion or a draft copy stands.
type State string

// The states of a suggestion or a draft copy.
const (
	StateOpen      State = "open"
	StateAccepted  State = "accepted"
	StateRefused   State = "refused"
	StateWithdrawn State = "withdrawn"
)

// Range is a span of a document's content, counted in UTF-16 code
// units, as the page's editor and Yjs count.
type Range struct {
	Start int `json:"start"`
	End   int `json:"end"`
}

// Suggestion is a small change suggested inside a document, accepted or
// refused on its own.
type Suggestion struct {
	ID       string `json:"id"`
	Document string `json:"document"`
	Author   string `json:"author"`
	// Version is the version it was written over.
	Version int `json:"version"`
	// Old is what it replaces in that version, and New what it puts in
	// its place.
	Old string `json:"old"`
	New string `json:"new"`
	// At is the span Old takes in that version.
	At    Range  `json:"at"`
	Note  string `json:"note"`
	State State  `json:"state"`
	// Place is where Old now stands in the latest content. Nil is a
	// suggestion that no longer merges: its place changed since.
	Place     *Range    `json:"place"`
	CreatedAt time.Time `json:"createdAt"`
	// DecidedBy is who accepted, refused or withdrew it.
	DecidedBy string    `json:"decidedBy,omitempty"`
	DecidedAt time.Time `json:"decidedAt,omitzero"`
}

// SuggestionSet is the open suggestions on a document with the
// checkpoint their places refer to: Version is the version of the live
// text at that checkpoint and StateVector its Yjs state vector, so a
// page maps each place through the updates it holds beyond them.
type SuggestionSet struct {
	Version     int    `json:"version"`
	StateVector []byte `json:"stateVector"`
	// Snapshot is the encoded Yjs snapshot of the same text: the state
	// vector with the delete set, so a page knows the units a deletion
	// since removed were held at the checkpoint.
	Snapshot    []byte       `json:"snapshot"`
	Suggestions []Suggestion `json:"suggestions"`
}

// NewSuggestion is a suggested change to Version's content: Old, which
// stands there once, replaced by New, or the span At replaced by New.
type NewSuggestion struct {
	Document string `json:"document"`
	Version  int    `json:"version"`
	Old      string `json:"old"`
	New      string `json:"new"`
	// At names the span instead of Old, as the page's editor selects it.
	At   *Range `json:"at"`
	Note string `json:"note"`
}

// Copy is a draft copy: a rewrite of a document from one of its
// versions, shown as its difference from the latest and applied whole.
type Copy struct {
	ID       string `json:"id"`
	Document string `json:"document"`
	Author   string `json:"author"`
	// Version is the version it was copied from.
	Version int    `json:"version"`
	Note    string `json:"note"`
	State   State  `json:"state"`
	// Content is the copy's text. A list leaves it out.
	Content   string    `json:"content,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
	ChangedAt time.Time `json:"changedAt"`
	DecidedBy string    `json:"decidedBy,omitempty"`
	DecidedAt time.Time `json:"decidedAt,omitzero"`
}

// NewCopy writes a draft copy. With no ID it makes one from Version,
// zero for the latest, holding Content, or that version's content where
// Content is empty. With an ID it replaces the author's copy's content
// and, where Version is given, moves the copy onto that version.
type NewCopy struct {
	ID       string `json:"id"`
	Document string `json:"document"`
	Version  int    `json:"version"`
	Content  string `json:"content"`
	Note     string `json:"note"`
}

// Hunk is one run of a difference: text both sides keep, or text the
// copy removes or inserts.
type Hunk struct {
	Op   string `json:"op"`
	Text string `json:"text"`
}

// CopyView is a draft copy with its difference from the latest content.
type CopyView struct {
	Copy
	// Merges says whether the copy merges into the latest content; Diff
	// is then the latest content against what applying it would leave.
	// A copy that does not merge is shown against the version it was
	// copied from.
	Merges bool   `json:"merges"`
	Diff   []Hunk `json:"diff"`
}

// Session is a participant's editor joined to a document's live
// editing: the Yjs state to start from, the level it edits at, and the
// session's identifier, which its pushes and the updates it is sent
// name.
type Session struct {
	ID       string `json:"id"`
	Document string `json:"document"`
	// State is the document's Yjs state as one update.
	State   []byte `json:"state"`
	Version int    `json:"version"`
	Level   Level  `json:"level"`
}

// Editor is a participant editing a document now: one with it open, or
// one that changed it through the hub within EditingWindow.
type Editor struct {
	Participant string    `json:"participant"`
	Since       time.Time `json:"since"`
}

// EditingWindow is how long a change through the hub shows its writer
// as editing the document.
const EditingWindow = time.Minute

// EventKind says what an Event reports.
type EventKind string

// The kinds of an Event.
const (
	// EventUpdate carries a Yjs update to the document's content.
	EventUpdate EventKind = "update"
	// EventChanged says the document's versions, suggestions, copies,
	// editors or place changed, or that it was removed.
	EventChanged EventKind = "changed"
)

// Event is what a watcher of the documents is told.
type Event struct {
	Kind     EventKind `json:"kind"`
	Document string    `json:"document"`
	// Update is an EventUpdate's update, and Session the session it
	// came from, empty for the hub's own.
	Update  []byte `json:"update,omitempty"`
	Session string `json:"session,omitempty"`
}

// MaxNoteRunes bounds a suggestion's or a copy's note.
const MaxNoteRunes = 1000

var (
	// ErrUnknownFolder is a folder the hub does not hold.
	ErrUnknownFolder = errorx.New(errorx.KindNotFound, "no such folder")
	// ErrFolderName is a folder with no name, or one too long.
	ErrFolderName = errorx.New(errorx.KindInvalidArgument,
		fmt.Sprintf("a folder needs a name of at most %d characters", MaxTitleRunes))
	// ErrFolderNotEmpty is a folder removed while it holds something.
	ErrFolderNotEmpty = errorx.New(errorx.KindFailedPrecondition,
		"a folder is removed once it holds no document and no folder")
	// ErrFolderLoop is a folder moved under itself.
	ErrFolderLoop = errorx.New(errorx.KindInvalidArgument, "a folder cannot be inside itself")
	// ErrLevel is a level the hub does not know.
	ErrLevel = errorx.New(errorx.KindInvalidArgument, "a level is edit or suggest")
	// ErrUnknownVersion is a version the document does not have.
	ErrUnknownVersion = errorx.New(errorx.KindNotFound, "the document has no such version")
	// ErrFirstVersion is an undo of the version that created a document.
	ErrFirstVersion = errorx.New(errorx.KindInvalidArgument,
		"the first version created the document; remove it instead")
	// ErrUnknownSuggestion is a suggestion the hub does not hold.
	ErrUnknownSuggestion = errorx.New(errorx.KindNotFound, "no such suggestion")
	// ErrUnknownCopy is a draft copy the hub does not hold.
	ErrUnknownCopy = errorx.New(errorx.KindNotFound, "no such draft copy")
	// ErrDecided is a suggestion or a copy no longer open.
	ErrDecided = errorx.New(errorx.KindFailedPrecondition, "it is no longer open")
	// ErrNotAuthor is a change to a draft copy by another than its
	// author.
	ErrNotAuthor = errorx.New(errorx.KindPermissionDenied, "only its author changes it")
	// ErrOld is a suggestion whose old text does not stand once in its
	// version, or whose span lies outside it.
	ErrOld = errorx.New(errorx.KindInvalidArgument,
		"name text that stands exactly once in that version, or a span inside it")
	// ErrNote is a note too long, or not text.
	ErrNote = errorx.New(errorx.KindInvalidArgument,
		fmt.Sprintf("a note is text of at most %d characters", MaxNoteRunes))
	// ErrUnknownSession is a session that is not joined, or has left.
	ErrUnknownSession = errorx.New(errorx.KindNotFound, "no such editing session: join the document again")
	// ErrResync is a live update the hub refused: the editor's copy
	// of the document now differs from the hub's and joins again.
	ErrResync = errorx.New(errorx.KindFailedPrecondition,
		"the hub refused this edit, so the editor joins the document again")
)

// valid answers d with its title trimmed, or why it cannot be kept.
func (d Draft) valid() (Draft, error) {
	if !text(d.Title) || !text(d.Description) {
		return Draft{}, ErrEncoding
	}
	d.Title = strings.TrimSpace(d.Title)
	if d.Title == "" || utf8.RuneCountInString(d.Title) > MaxTitleRunes {
		return Draft{}, ErrTitle
	}
	if utf8.RuneCountInString(d.Description) > MaxDescribeRunes {
		return Draft{}, ErrDescription
	}
	if !slices.Contains(Formats, d.Format) {
		return Draft{}, ErrFormat
	}
	if err := validContent(d.Content); err != nil {
		return Draft{}, err
	}
	if err := validFormat(d.Format, d.Content); err != nil {
		return Draft{}, err
	}
	return d, nil
}

// validContent says why content cannot be kept, if it cannot.
func validContent(content string) error {
	if !text(content) {
		return ErrEncoding
	}
	if len(content) > MaxContentBytes {
		return ErrTooLarge
	}
	return nil
}

// validFormat says why content cannot be kept in format, once it passed
// validContent: a canvas reads as pages of elements.
func validFormat(format Format, content string) error {
	if format != FormatCanvas {
		return nil
	}
	_, err := ParseCanvas(content)
	return err
}

// text reports whether s is UTF-8 with no control character but a tab
// or a line break.
func text(s string) bool {
	return utf8.ValidString(s) && !strings.ContainsFunc(s, func(r rune) bool {
		return r < ' ' && r != '\t' && r != '\n' && r != '\r' || r == 0x7f
	})
}
