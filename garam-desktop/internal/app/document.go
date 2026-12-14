package app

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/botaccess"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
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

// CoworkChanged names a node of the personal Cowork that was made,
// changed, moved, trashed, restored or deleted, as CoworkNamed.
const CoworkChanged = "cowork-changed"

// CoworkNamed is a CoworkChanged event.
type CoworkNamed struct {
	Node string `json:"node"`
}

// CoworkFile is a file node with its file.
type CoworkFile struct {
	Node document.Node `json:"node"`
	Data []byte        `json:"data"`
}

// CoworkStore is the personal Cowork kept on this PC (ADR-0290).
type CoworkStore interface {
	document.NodeStore
	// Location is the folder it is kept in.
	Location() string
}

// CoworkPins are the nodes each space pins on top of its tree, kept on
// this PC (ADR-0291); the person's own space is the empty one.
type CoworkPins interface {
	Pinned(ctx context.Context, space string) ([]string, error)
	Pin(ctx context.Context, space, node string) error
	Unpin(ctx context.Context, space, node string) error
}

// CoworkService is the personal space's Cowork as the owner reads and
// writes it on this PC: what the page writes is the owner's. It keeps
// every space's pins.
type CoworkService struct {
	nodes CoworkStore
	pins  CoworkPins
	emit  func(event string, data any)
	// chats and participants wake the bots a node the owner writes calls
	// on; nil wakes none.
	chats        bottool.Chatter
	participants bottool.Participants
}

// NewCoworkService returns the service over the personal Cowork and the
// pins, which sends the page each change it makes through emit.
func NewCoworkService(nodes CoworkStore, pins CoworkPins, emit func(event string, data any)) *CoworkService {
	return &CoworkService{nodes: nodes, pins: pins, emit: emit}
}

// WakingBots has s wake, by a chat from the owner, each bot of this PC
// that a node the owner writes newly mentions or names (ADR-0295). It is
// a function, not a method, so the page is not bound to it.
func WakingBots(s *CoworkService, chats bottool.Chatter, participants bottool.Participants) *CoworkService {
	s.chats, s.participants = chats, participants
	return s
}

// wake wakes the bots n, written over before (nil for a new node),
// newly calls on.
func (s *CoworkService) wake(ctx context.Context, before *document.Node, n document.Node) {
	if s.chats != nil {
		bottool.WakePersonal(ctx, s.chats, s.participants, participant.OwnerID, "", n, document.Wakes(before, n))
	}
}

// CoworkTree answers every node outside the trash and the bots' memory,
// without their bodies, a drawer before what it holds.
func (s *CoworkService) CoworkTree(ctx context.Context) ([]document.Node, error) {
	return s.nodes.Tree(ctx)
}

// CoworkPins answers the nodes space pins, the first pinned first;
// space is empty for the person's own.
func (s *CoworkService) CoworkPins(ctx context.Context, space string) ([]string, error) {
	return s.pins.Pinned(ctx, space)
}

// PinCoworkNode pins node on top of space's tree.
func (s *CoworkService) PinCoworkNode(ctx context.Context, space, node string) error {
	return s.pins.Pin(ctx, space, node)
}

// UnpinCoworkNode takes node off space's pins.
func (s *CoworkService) UnpinCoworkNode(ctx context.Context, space, node string) error {
	return s.pins.Unpin(ctx, space, node)
}

// changed sends the page that the node id changed, where err is nil.
func (s *CoworkService) changed(id string, err error) {
	if err == nil {
		s.emit(CoworkChanged, CoworkNamed{Node: id})
	}
}

// CoworkLocation is the folder on this PC the personal Cowork is kept
// in.
func (s *CoworkService) CoworkLocation() string { return s.nodes.Location() }

// CoworkChildren answers the nodes in the drawer at parent, empty for the
// top, by name and without their bodies.
func (s *CoworkService) CoworkChildren(ctx context.Context, parent string) ([]document.Node, error) {
	return s.nodes.Children(ctx, parent)
}

// CoworkNode answers a node with its body.
func (s *CoworkService) CoworkNode(ctx context.Context, id string) (document.Node, error) {
	return s.nodes.Node(ctx, id)
}

// CreateCoworkNode makes a node the owner wrote.
func (s *CoworkService) CreateCoworkNode(ctx context.Context, draft document.NodeDraft) (document.Node, error) {
	n, err := s.nodes.CreateNode(ctx, participant.OwnerID, draft)
	s.changed(n.ID, err)
	if err == nil {
		s.wake(ctx, nil, n)
	}
	return n, err
}

// ChangeCoworkNode changes a node as the owner.
func (s *CoworkService) ChangeCoworkNode(ctx context.Context, id string, change document.NodeChange) (document.Node, error) {
	before, readErr := s.nodes.Node(ctx, id)
	n, err := s.nodes.ChangeNode(ctx, participant.OwnerID, id, change)
	s.changed(id, err)
	if err == nil && readErr == nil {
		s.wake(ctx, &before, n)
	}
	return n, err
}

// MoveCoworkNode moves or renames a node as the owner.
func (s *CoworkService) MoveCoworkNode(ctx context.Context, id string, move document.NodeMove) (document.Node, error) {
	n, err := s.nodes.MoveNode(ctx, participant.OwnerID, id, move)
	s.changed(id, err)
	return n, err
}

// TrashCoworkNode moves a node and what it holds to the trash.
func (s *CoworkService) TrashCoworkNode(ctx context.Context, id string) (document.Node, error) {
	n, err := s.nodes.TrashNode(ctx, participant.OwnerID, id)
	s.changed(id, err)
	return n, err
}

// RestoreCoworkNode moves a node in the trash back to where it was.
func (s *CoworkService) RestoreCoworkNode(ctx context.Context, id string) (document.Node, error) {
	n, err := s.nodes.RestoreNode(ctx, participant.OwnerID, id)
	s.changed(id, err)
	return n, err
}

// PurgeCoworkNode deletes for good a node in the trash.
func (s *CoworkService) PurgeCoworkNode(ctx context.Context, id string) error {
	err := s.nodes.PurgeNode(ctx, id)
	s.changed(id, err)
	return err
}

// CoworkVersions answers a node's versions, the first first, without
// their bodies.
func (s *CoworkService) CoworkVersions(ctx context.Context, id string) ([]document.NodeVersion, error) {
	return s.nodes.Versions(ctx, id)
}

// CoworkVersion answers one version of a node.
func (s *CoworkService) CoworkVersion(ctx context.Context, id string, version int) (document.NodeVersion, error) {
	return s.nodes.Version(ctx, id, version)
}

// SearchCowork answers the nodes under the path under, empty for the whole
// Cowork, whose name or body holds query, the latest change first.
func (s *CoworkService) SearchCowork(ctx context.Context, under, query string) ([]document.Node, error) {
	return s.nodes.Search(ctx, under, query)
}

// CoworkMySchedule answers the owner's schedules from the whole
// personal Cowork that are not over yet, the earliest first: every
// schedule there is the owner's (ADR-0294).
func (s *CoworkService) CoworkMySchedule(ctx context.Context) ([]document.Node, error) {
	return s.nodes.MySchedule(ctx)
}

// CoworkMyTodos answers the owner's to-dos from the whole personal
// Cowork that are not done, the nearest due first.
func (s *CoworkService) CoworkMyTodos(ctx context.Context) ([]document.Node, error) {
	return s.nodes.MyTodos(ctx)
}

// PutCoworkFile keeps the file of a file node, as the owner.
func (s *CoworkService) PutCoworkFile(ctx context.Context, id string, data []byte) (document.Node, error) {
	n, err := s.nodes.PutFile(ctx, participant.OwnerID, id, data)
	s.changed(id, err)
	return n, err
}

// CoworkBacklinks answers the nodes whose body links the node id, by
// path (ADR-0298).
func (s *CoworkService) CoworkBacklinks(ctx context.Context, id string) ([]document.Node, error) {
	return s.nodes.Backlinks(ctx, id)
}

// CoworkFileOf answers a file node with its file.
func (s *CoworkService) CoworkFileOf(ctx context.Context, id string) (CoworkFile, error) {
	n, data, err := s.nodes.File(ctx, id)
	return CoworkFile{Node: n, Data: data}, err
}
