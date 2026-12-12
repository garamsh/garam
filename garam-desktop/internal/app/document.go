package app

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/botaccess"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// The events the documents send the page.
const (
	// DocumentUpdate carries a Yjs update to a document's content, as
	// DocumentUpdated.
	DocumentUpdate = "document-update"
	// DocumentChanged names a document whose versions, suggestions,
	// copies, editors or folder changed, or that was removed; an empty
	// document is every one.
	DocumentChanged = "document-changed"
)

// DocumentUpdated is a DocumentUpdate event: an update made by the
// editor of session, empty for the hub's own change. An editor applies
// every update but its own session's.
type DocumentUpdated struct {
	Document string `json:"document"`
	Update   []byte `json:"update"`
	Session  string `json:"session"`
}

// DocumentNamed is a DocumentChanged event.
type DocumentNamed struct {
	Document string `json:"document"`
}

// FolderList is the folders with their rules, and the rules at the top.
type FolderList struct {
	Folders []document.Folder `json:"folders"`
	Top     []document.Rule   `json:"top"`
}

// DocumentService is the hub's documents as the owner reads and writes
// them: what the page writes is the owner's.
type DocumentService struct {
	documents document.Service
	opens     DocumentOpens
}

// DocumentOpens writes an open of a document to the record of the bot
// that made it, through the rule table, as the open of its mailbox or
// chat is (ADR-0258). A document the owner made is no bot's, so it writes
// nothing.
type DocumentOpens struct {
	Opens     Opens
	Documents document.Service
}

// Open decides that actor opens the document id. A document that cannot
// be read is the read's to refuse.
func (o DocumentOpens) Open(ctx context.Context, actor, id string) error {
	if o.Opens.Access == nil {
		return nil
	}
	d, err := o.Documents.Get(ctx, id)
	if err != nil {
		return nil
	}
	return o.Opens.open(ctx, actor, d.Author, botaccess.TargetDocument)
}

// NewDocumentService returns the service over documents, which sends
// the page each change to them through emit.
func NewDocumentService(documents document.Service, emit func(event string, data any)) *DocumentService {
	documents.Watch(func(e document.Event) {
		if e.Kind == document.EventUpdate {
			emit(DocumentUpdate, DocumentUpdated{Document: e.Document, Update: e.Update, Session: e.Session})
			return
		}
		emit(DocumentChanged, DocumentNamed{Document: e.Document})
	})
	return &DocumentService{documents: documents}
}

// Documents lists the documents without their content, the one changed
// last first.
func (s *DocumentService) Documents(ctx context.Context) ([]document.Summary, error) {
	return s.documents.List(ctx)
}

// NewAccessedDocumentService returns the service over documents whose
// owner's open of a document a bot made goes through the rule table,
// which writes it to that bot's record. It is a function rather than a
// method so the page's bindings do not carry it.
func NewAccessedDocumentService(
	documents document.Service, emit func(event string, data any), opens DocumentOpens,
) *DocumentService {
	s := NewDocumentService(documents, emit)
	s.opens = opens
	return s
}

// Document answers one document with its content.
func (s *DocumentService) Document(ctx context.Context, id string) (document.Document, error) {
	if err := s.opens.Open(ctx, participant.OwnerID, id); err != nil {
		return document.Document{}, err
	}
	return s.documents.Get(ctx, id)
}

// DocumentHTML answers one document's content as the HTML the page shows
// in its sandboxed frame, kept to what may neither run, load from
// elsewhere nor navigate (ADR-0221).
func (s *DocumentService) DocumentHTML(ctx context.Context, id string) (string, error) {
	d, err := s.documents.Get(ctx, id)
	if err != nil {
		return "", err
	}
	var images []document.Image
	if d.Format == document.FormatCanvas {
		if images, err = s.documents.Images(ctx, id); err != nil {
			return "", err
		}
	}
	return document.HTML(d, images)
}

// PutCanvasImage keeps an image of the canvas document id, as the owner:
// a png, jpeg, gif or webp of at most 2 MiB, named by the fileId of the
// elements that show it (ADR-0238).
func (s *DocumentService) PutCanvasImage(ctx context.Context, id string, image document.Image) error {
	return s.documents.PutImage(ctx, participant.OwnerID, id, image)
}

// CanvasImages answers the images of the canvas document id.
func (s *DocumentService) CanvasImages(ctx context.Context, id string) ([]document.Image, error) {
	return s.documents.Images(ctx, id)
}

// CreateDocument keeps a new document the owner wrote.
func (s *DocumentService) CreateDocument(ctx context.Context, draft document.Draft) (document.Document, error) {
	return s.documents.Create(ctx, participant.OwnerID, draft)
}

// ChangeDocument makes the document what the owner wrote, over the
// draft's version.
func (s *DocumentService) ChangeDocument(
	ctx context.Context, id string, draft document.Draft,
) (document.Document, error) {
	return s.documents.Change(ctx, participant.OwnerID, id, draft)
}

// RemoveDocument forgets the document.
func (s *DocumentService) RemoveDocument(ctx context.Context, id string) error {
	return s.documents.Remove(ctx, participant.OwnerID, id)
}

// JoinDocument opens the document for the owner's live editing.
func (s *DocumentService) JoinDocument(ctx context.Context, id string) (document.Session, error) {
	return s.documents.Join(ctx, participant.OwnerID, id)
}

// PushDocumentUpdate merges an update the session's editor made.
func (s *DocumentService) PushDocumentUpdate(ctx context.Context, session string, update []byte) error {
	return s.documents.Push(ctx, session, update)
}

// LeaveDocument ends the session.
func (s *DocumentService) LeaveDocument(ctx context.Context, session string) error {
	return s.documents.Leave(ctx, session)
}

// CheckpointDocument records the live edits up to now as a version.
func (s *DocumentService) CheckpointDocument(ctx context.Context, id string) error {
	return s.documents.Checkpoint(ctx, id)
}

// DocumentEditors answers who is editing the document now.
func (s *DocumentService) DocumentEditors(ctx context.Context, id string) ([]document.Editor, error) {
	return s.documents.Editors(ctx, id)
}

// DocumentsEditing answers the documents being edited now, each with its
// editors: one read for a list of documents.
func (s *DocumentService) DocumentsEditing(ctx context.Context) ([]document.Editing, error) {
	return s.documents.Editing(ctx)
}

// DocumentHistory answers the document's versions without their
// content.
func (s *DocumentService) DocumentHistory(ctx context.Context, id string) ([]document.Version, error) {
	return s.documents.History(ctx, id)
}

// DocumentVersion answers one version with its content.
func (s *DocumentService) DocumentVersion(ctx context.Context, id string, number int) (document.Version, error) {
	return s.documents.Version(ctx, id, number)
}

// UndoDocumentVersion undoes what the version changed, as the owner.
func (s *DocumentService) UndoDocumentVersion(
	ctx context.Context, id string, number int,
) (document.Document, error) {
	return s.documents.Undo(ctx, participant.OwnerID, id, number)
}

// DocumentFolders answers the folders and the rules.
func (s *DocumentService) DocumentFolders(ctx context.Context) (FolderList, error) {
	folders, top, err := s.documents.Folders(ctx)
	if err != nil {
		return FolderList{}, err
	}
	if folders == nil {
		folders = []document.Folder{}
	}
	return FolderList{Folders: folders, Top: top}, nil
}

// CreateDocumentFolder keeps a folder the owner made.
func (s *DocumentService) CreateDocumentFolder(ctx context.Context, f document.NewFolder) (document.Folder, error) {
	return s.documents.CreateFolder(ctx, participant.OwnerID, f)
}

// ChangeDocumentFolder renames the folder and puts it in its parent.
func (s *DocumentService) ChangeDocumentFolder(
	ctx context.Context, id string, f document.NewFolder,
) (document.Folder, error) {
	return s.documents.ChangeFolder(ctx, participant.OwnerID, id, f)
}

// RemoveDocumentFolder forgets the empty folder.
func (s *DocumentService) RemoveDocumentFolder(ctx context.Context, id string) error {
	return s.documents.RemoveFolder(ctx, participant.OwnerID, id)
}

// SetDocumentRule sets a participant's level in a folder, or at the
// top, or removes it where the level is empty.
func (s *DocumentService) SetDocumentRule(ctx context.Context, r document.Rule) error {
	return s.documents.SetRule(ctx, participant.OwnerID, r)
}

// MoveDocument puts the document in the folder, empty for the top.
func (s *DocumentService) MoveDocument(ctx context.Context, id, folder string) (document.Summary, error) {
	return s.documents.Move(ctx, participant.OwnerID, id, folder)
}

// DocumentAccess answers the owner's level in the document.
func (s *DocumentService) DocumentAccess(ctx context.Context, id string) (document.Level, error) {
	return s.documents.Access(ctx, participant.OwnerID, id)
}

// SuggestDocumentChange keeps a suggestion the owner made.
func (s *DocumentService) SuggestDocumentChange(
	ctx context.Context, suggestion document.NewSuggestion,
) (document.Suggestion, error) {
	return s.documents.Suggest(ctx, participant.OwnerID, suggestion)
}

// DocumentSuggestions answers the open suggestions on the document with
// the version and Yjs state vector of the live text their places refer to.
func (s *DocumentService) DocumentSuggestions(ctx context.Context, id string) (document.SuggestionSet, error) {
	return s.documents.SuggestionsAt(ctx, id)
}

// DecideDocumentSuggestion accepts or refuses a suggestion as the
// owner.
func (s *DocumentService) DecideDocumentSuggestion(
	ctx context.Context, id string, accept bool,
) (document.Suggestion, error) {
	return s.documents.DecideSuggestion(ctx, participant.OwnerID, id, accept)
}

// WriteDocumentCopy makes a draft copy as the owner, or changes the
// owner's own.
func (s *DocumentService) WriteDocumentCopy(ctx context.Context, c document.NewCopy) (document.Copy, error) {
	return s.documents.WriteCopy(ctx, participant.OwnerID, c)
}

// DocumentCopies answers the open draft copies of the document.
func (s *DocumentService) DocumentCopies(ctx context.Context, id string) ([]document.Copy, error) {
	return s.documents.Copies(ctx, id)
}

// DocumentCopy answers a draft copy with its difference from the latest
// content.
func (s *DocumentService) DocumentCopy(ctx context.Context, id string) (document.CopyView, error) {
	return s.documents.ViewCopy(ctx, id)
}

// DecideDocumentCopy applies or refuses a draft copy as the owner.
func (s *DocumentService) DecideDocumentCopy(ctx context.Context, id string, apply bool) (document.Copy, error) {
	return s.documents.DecideCopy(ctx, participant.OwnerID, id, apply)
}
