package app

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/document"
)

// OrgCowork is an organization's Cowork as the platform keeps it
// (ADR-0287): the signed-in account reads and writes it as the person.
type OrgCowork interface {
	OrgCoworkTree(ctx context.Context, org string) ([]document.Node, error)
	OrgCoworkChildren(ctx context.Context, org, parent string) ([]document.Node, error)
	OrgCoworkNode(ctx context.Context, org, id string) (document.Node, error)
	CreateOrgCoworkNode(ctx context.Context, org string, d document.NodeDraft) (document.Node, error)
	ChangeOrgCoworkNode(ctx context.Context, org, id string, c document.NodeChange) (document.Node, error)
	MoveOrgCoworkNode(ctx context.Context, org, id string, m document.NodeMove) (document.Node, error)
	TrashOrgCoworkNode(ctx context.Context, org, id string) (document.Node, error)
	RestoreOrgCoworkNode(ctx context.Context, org, id string) (document.Node, error)
	PurgeOrgCoworkNode(ctx context.Context, org, id string) error
	OrgCoworkMySchedule(ctx context.Context, org string) ([]document.Node, error)
	OrgCoworkMyTodos(ctx context.Context, org string) ([]document.Node, error)
	OrgCoworkBacklinks(ctx context.Context, org, id string) ([]document.Node, error)
	OrgCoworkPeople(ctx context.Context, org string) ([]document.Person, error)
	OrgTaskPeople(ctx context.Context, org string) ([]document.Person, error)
	OrgCoworkRooms
	OrgCoworkSharing
}

var _ OrgCowork = (*account.Client)(nil)

// OrgCoworkService is an organization's Cowork as the person reads and
// writes it from this PC (ADR-0291).
type OrgCoworkService struct{ cowork OrgCowork }

// NewOrgCoworkService returns the service over the organizations'
// Cowork.
func NewOrgCoworkService(cowork OrgCowork) *OrgCoworkService {
	return &OrgCoworkService{cowork: cowork}
}

// Tree answers every node of the organization's Cowork outside its
// trash and the bots' memory, without their bodies.
func (s *OrgCoworkService) Tree(ctx context.Context, org string) ([]document.Node, error) {
	return s.cowork.OrgCoworkTree(ctx, org)
}

// Children answers the nodes in the drawer at parent, empty for the
// top.
func (s *OrgCoworkService) Children(ctx context.Context, org, parent string) ([]document.Node, error) {
	return s.cowork.OrgCoworkChildren(ctx, org, parent)
}

// Node answers a node with its body.
func (s *OrgCoworkService) Node(ctx context.Context, org, id string) (document.Node, error) {
	return s.cowork.OrgCoworkNode(ctx, org, id)
}

// Create makes a node.
func (s *OrgCoworkService) Create(ctx context.Context, org string, draft document.NodeDraft) (document.Node, error) {
	return s.cowork.CreateOrgCoworkNode(ctx, org, draft)
}

// Change changes a node.
func (s *OrgCoworkService) Change(ctx context.Context, org, id string, change document.NodeChange) (document.Node, error) {
	return s.cowork.ChangeOrgCoworkNode(ctx, org, id, change)
}

// Move moves or renames a node.
func (s *OrgCoworkService) Move(ctx context.Context, org, id string, move document.NodeMove) (document.Node, error) {
	return s.cowork.MoveOrgCoworkNode(ctx, org, id, move)
}

// Trash moves a node and what it holds to the trash.
func (s *OrgCoworkService) Trash(ctx context.Context, org, id string) (document.Node, error) {
	return s.cowork.TrashOrgCoworkNode(ctx, org, id)
}

// Restore moves a node in the trash back to where it was.
func (s *OrgCoworkService) Restore(ctx context.Context, org, id string) (document.Node, error) {
	return s.cowork.RestoreOrgCoworkNode(ctx, org, id)
}

// Purge deletes for good a node in the trash.
func (s *OrgCoworkService) Purge(ctx context.Context, org, id string) error {
	return s.cowork.PurgeOrgCoworkNode(ctx, org, id)
}

// MySchedule answers the schedules of the whole organization's Cowork
// the person attends that are not over yet, the earliest first
// (ADR-0294).
func (s *OrgCoworkService) MySchedule(ctx context.Context, org string) ([]document.Node, error) {
	return s.cowork.OrgCoworkMySchedule(ctx, org)
}

// MyTodos answers the to-dos of the whole organization's Cowork the
// person is assigned or accountable for that are not done, the nearest
// due first.
func (s *OrgCoworkService) MyTodos(ctx context.Context, org string) ([]document.Node, error) {
	return s.cowork.OrgCoworkMyTodos(ctx, org)
}

// Backlinks answers the nodes whose body links the node id, by path
// (ADR-0298).
func (s *OrgCoworkService) Backlinks(ctx context.Context, org, id string) ([]document.Node, error) {
	return s.cowork.OrgCoworkBacklinks(ctx, org, id)
}

// People answers who a schedule's attendees and a to-do's assignee are
// picked from: the organization's members, then its active registered
// bots.
func (s *OrgCoworkService) People(ctx context.Context, org string) ([]document.Person, error) {
	return s.cowork.OrgCoworkPeople(ctx, org)
}

// TaskPeople answers who a task may be given to and a page may call.
func (s *OrgCoworkService) TaskPeople(ctx context.Context, org string) ([]document.Person, error) {
	return s.cowork.OrgTaskPeople(ctx, org)
}
