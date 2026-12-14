package app

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/botaccess"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// DocumentService is what the page still reads of the hub's documents:
// the images of a canvas, which the hub keeps under the ID of the
// canvas node a canvas document became (ADR-0238, ADR-0300). The
// documents themselves moved into the personal Cowork, and the page has
// no Documents screen.
type DocumentService struct {
	documents document.Service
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

// NewDocumentService returns the service over the hub's documents.
func NewDocumentService(documents document.Service) *DocumentService {
	return &DocumentService{documents: documents}
}

// PutCanvasImage keeps an image of the canvas id, as the owner: a png,
// jpeg, gif or webp of at most 2 MiB, named by the fileId of the
// elements that show it (ADR-0238).
func (s *DocumentService) PutCanvasImage(ctx context.Context, id string, image document.Image) error {
	return s.documents.PutImage(ctx, participant.OwnerID, id, image)
}

// CanvasImages answers the images of the canvas id.
func (s *DocumentService) CanvasImages(ctx context.Context, id string) ([]document.Image, error) {
	return s.documents.Images(ctx, id)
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
