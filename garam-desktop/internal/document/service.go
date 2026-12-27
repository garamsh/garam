package document

import (
	"context"
	"sync"
	"time"
)

// Service is what the hub does with documents (ADR-0228). Every
// participant reads every document. Who changes one directly and who
// only suggests is the rules of its folder; the writer is always the
// caller's identity, a bot's or the owner's, and never the content's.
//
// A document's content is Yjs state. An editor joins it live and pushes
// the updates it makes; a change through the hub (a bot's change, an
// accepted suggestion, an applied copy, an undo) is written over the
// version it was read at and merged into what others wrote since, then
// sent to the live editors as an update like theirs. Every change is a
// version, and a later version can undo any but the first.
type Service interface {
	// Create keeps d as a new document written by author, in d's
	// folder.
	Create(ctx context.Context, author string, d Draft) (Document, error)
	// List answers every document without its content, the one changed
	// last first.
	List(ctx context.Context) ([]Summary, error)
	// Get answers the document id with its content, with the live edits
	// up to now recorded as a version.
	Get(ctx context.Context, id string) (Document, error)
	// Change makes the document id what d says, as editor wrote it over
	// d's version. Its author stays the participant that created it.
	Change(ctx context.Context, editor, id string, d Draft) (Document, error)
	// Remove forgets the document id, as actor, who is the owner.
	Remove(ctx context.Context, actor, id string) error

	// Join opens the document id for participant's live editing.
	Join(ctx context.Context, participant, id string) (Session, error)
	// Push merges an update the session's editor made and sends it to
	// the document's other editors. An update the hub refuses is
	// ErrResync, and the session is left.
	Push(ctx context.Context, session string, update []byte) error
	// Checkpoint records the live edits up to now as a version.
	Checkpoint(ctx context.Context, id string) error
	// Leave ends the session, recording its live edits.
	Leave(ctx context.Context, session string) error
	// Editors answers who is editing the document id now.
	Editors(ctx context.Context, id string) ([]Editor, error)
	// Editing answers every document being edited now with its editors,
	// ordered by document: one read for a list of documents, where
	// Editors answers one.
	Editing(ctx context.Context) ([]Editing, error)
	// Watch calls see with every event until the answered stop is
	// called. see runs while the hub holds the document, so it calls
	// nothing of the Service.
	Watch(see func(Event)) (stop func())

	// History answers the document's versions, the first first,
	// without their content.
	History(ctx context.Context, id string) ([]Version, error)
	// Version answers one version with its content.
	Version(ctx context.Context, id string, number int) (Version, error)
	// Undo undoes what version number changed, as editor, over what
	// others wrote since.
	Undo(ctx context.Context, editor, id string, number int) (Document, error)

	// Folders answers every folder with its rules, and Top the rules at
	// the top.
	Folders(ctx context.Context) (folders []Folder, top []Rule, err error)
	// CreateFolder keeps a new folder creator made.
	CreateFolder(ctx context.Context, creator string, f NewFolder) (Folder, error)
	// ChangeFolder renames the folder id and puts it in parent, as
	// actor, who is the owner.
	ChangeFolder(ctx context.Context, actor, id string, f NewFolder) (Folder, error)
	// RemoveFolder forgets the empty folder id, as actor, who is the
	// owner.
	RemoveFolder(ctx context.Context, actor, id string) error
	// SetRule sets r, or removes it where its level is empty, as actor,
	// who is the owner.
	SetRule(ctx context.Context, actor string, r Rule) error
	// Move puts the document id in folder, as actor, who is the owner.
	Move(ctx context.Context, actor, id, folder string) (Summary, error)
	// PutImage keeps an image of the canvas document id as editor, who
	// edits it (ADR-0238), and Images answers the images it keeps.
	PutImage(ctx context.Context, editor, id string, i Image) error
	Images(ctx context.Context, id string) ([]Image, error)
	// Access answers participant's level in the document id.
	Access(ctx context.Context, participant, id string) (Level, error)

	// Suggest keeps a suggestion author made.
	Suggest(ctx context.Context, author string, s NewSuggestion) (Suggestion, error)
	// Suggestions answers the open suggestions on the document id, each
	// placed in its latest content. It takes the service's lock and
	// settles the live edits as a version first, as SuggestionsAt does.
	Suggestions(ctx context.Context, id string) ([]Suggestion, error)
	// Suggestion answers one suggestion.
	Suggestion(ctx context.Context, id string) (Suggestion, error)
	// SuggestionsAt answers the same suggestions with the version and
	// Yjs state vector of the live text their places refer to, read
	// together with the places.
	SuggestionsAt(ctx context.Context, id string) (SuggestionSet, error)
	// DecideSuggestion accepts or refuses the suggestion id as decider,
	// who edits the document, or withdraws it where decider wrote it.
	DecideSuggestion(ctx context.Context, decider, id string, accept bool) (Suggestion, error)

	// WriteCopy makes a draft copy as author, or changes author's own.
	WriteCopy(ctx context.Context, author string, c NewCopy) (Copy, error)
	// Copies answers the open draft copies of the document id, without
	// their content.
	Copies(ctx context.Context, id string) ([]Copy, error)
	// ViewCopy answers the copy id with its difference from the latest
	// content.
	ViewCopy(ctx context.Context, id string) (CopyView, error)
	// DecideCopy applies or refuses the copy id as decider, who edits
	// the document, or withdraws it where decider wrote it.
	DecideCopy(ctx context.Context, decider, id string, apply bool) (Copy, error)
}

type service struct {
	repository   Repository
	participants Participants
	engine       Engine
	now          func() time.Time

	// mu holds the rooms, sessions and watchers, and every write to a
	// document, so the hub's writes to one never interleave.
	mu       sync.Mutex
	rooms    map[string]*room
	sessions map[string]session
	watchers map[int]func(Event)
	watched  int
	// wrote is when each participant last changed each document
	// through the hub, by document.
	wrote map[string]map[string]time.Time
}

// NewService returns the Service over its parts, which tells the time
// by now.
func NewService(repository Repository, participants Participants, engine Engine, now func() time.Time) Service {
	return &service{
		repository: repository, participants: participants, engine: engine, now: now,
		rooms: map[string]*room{}, sessions: map[string]session{}, watchers: map[int]func(Event){},
		wrote: map[string]map[string]time.Time{},
	}
}
