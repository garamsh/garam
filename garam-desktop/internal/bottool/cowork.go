package bottool

import (
	"context"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/garam-desktop/internal/document"
)

// Cowork is what the tools do with a Cowork as the bot that called
// (ADR-0295): the owner's personal Cowork on this PC for a bot of the
// owner's, and its organization's on the platform for a bot registered
// with one, where the platform decides what the bot's delegated token
// may. Each node a bot writes records the bot as its editor.
type Cowork interface {
	// Self answers how the Cowork names the bot: what a mention of it
	// and a person field naming it hold.
	Self(ctx context.Context, bot string) (string, error)
	// Children answers the nodes in the drawer at parent, empty for the
	// top, without their bodies.
	Children(ctx context.Context, bot, parent string) ([]document.Node, error)
	Node(ctx context.Context, bot, id string) (document.Node, error)
	// Search answers the nodes under the path under, empty for the whole
	// Cowork, whose name or body holds query.
	Search(ctx context.Context, bot, under, query string) ([]document.Node, error)
	// Backlinks answers the nodes whose body links the node id.
	Backlinks(ctx context.Context, bot, id string) ([]document.Node, error)
	Create(ctx context.Context, bot string, d document.NodeDraft) (document.Node, error)
	Change(ctx context.Context, bot, id string, c document.NodeChange) (document.Node, error)
	// Memory and what follows reach the bot's own drawer in the bots'
	// memory, which no other bot reaches: a path is one in that drawer.
	Memory(ctx context.Context, bot, parent, query string) ([]document.Node, error)
	MemoryNode(ctx context.Context, bot, id string) (document.Node, error)
	Remember(ctx context.Context, bot string, d document.NodeDraft) (document.Node, error)
	ChangeMemory(ctx context.Context, bot, id string, c document.NodeChange) (document.Node, error)
	Forget(ctx context.Context, bot, id string) error
}

// Coworks is the two Cowork a bot works in: Personal for a bot of the
// owner's, Organization for a bot registered with an organization.
type Coworks struct {
	Personal     Cowork
	Organization Cowork
	// The tasks of each.
	PersonalTasks     OwnersTasks
	OrganizationTasks Tasks
	// What is said about the pages of each.
	PersonalComments     OwnersComments
	OrganizationComments Comments
	// Shown is the organization's as the owner is shown it, nil where the
	// hub reaches none.
	Shown OwnersView
}

// OwnersView is the organization that bot is registered with as bot's
// owner is shown it, read as the owner: a screen reads outside the
// bot's turns, where garam takes nothing from the bot itself.
type OwnersView interface {
	// Title answers what the page is called.
	Title(ctx context.Context, bot, page string) (string, error)
	// Comments reads what is said about the page.
	Comments(ctx context.Context, bot, page string, q document.CommentQuery) (document.CommentList, error)
	// Names answers what those of ids are called, without one that is not
	// there.
	Names(ctx context.Context, bot string, ids []string) (map[string]string, error)
}

// tasks answers the tasks of a bot, registered with an organization or
// not, nil where the hub reaches none.
func (c Coworks) tasks(registered bool) Tasks {
	if registered {
		return c.OrganizationTasks
	}
	if c.PersonalTasks == nil {
		return nil
	}
	return c.PersonalTasks
}

// The names of the tools for the pages of the Cowork and for what is
// said about them.
const (
	FindInCowork        = hubtool.FindInCowork
	ReadNode            = hubtool.ReadNode
	CreatePage          = hubtool.CreatePage
	EditNode            = hubtool.EditNode
	ScheduleMeeting     = hubtool.ScheduleMeeting
	WriteMeetingNotes   = hubtool.WriteMeetingNotes
	PostInRoom          = hubtool.PostInRoom
	Recall              = hubtool.Recall
	ReadMemory          = hubtool.ReadMemory
	Remember            = hubtool.Remember
	ReviseMemory        = hubtool.ReviseMemory
	Forget              = hubtool.Forget
	ListComments        = hubtool.ListComments
	CommentOnPage       = hubtool.CommentOnPage
	ResolveConversation = hubtool.ResolveConversation
	MarkNoticesRead     = hubtool.MarkNoticesRead
)

// errNoCowork is a Cowork the hub does not reach.
var errNoCowork = hubtool.ErrNoCowork

// coworkOf answers the Cowork bot works in: its organization's where it
// is registered with one, else the owner's own.
func (s *service) coworkOf(limited bool) (Cowork, error) {
	c := s.coworks.Personal
	if limited {
		c = s.coworks.Organization
	}
	if c == nil {
		return nil, errNoCowork
	}
	return c, nil
}
