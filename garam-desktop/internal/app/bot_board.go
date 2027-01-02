package app

import (
	"context"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/bot/api/tasktool"
	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
)

// boardOf answers the board the registered bots act on: the platform as
// each bot itself where the PC has an account, else one that asks to
// sign in.
func boardOf(platform registeredbot.Platform, acting account.Acting) bottool.Board {
	if p, ok := platform.(interface {
		Board(account.Acting) bottool.Board
	}); ok {
		return p.Board(acting)
	}
	return signedOutBoard{}
}

// signedOutBoard is the bottool.Board of a PC with no account: every
// call says to sign in.
type signedOutBoard struct{}

var _ bottool.Board = signedOutBoard{}

func (signedOutBoard) Products(context.Context, string) ([]bottool.Product, error) {
	return nil, errSignedOut
}

func (signedOutBoard) Product(context.Context, string, string) (bottool.ProductBoard, error) {
	return bottool.ProductBoard{}, errSignedOut
}

func (signedOutBoard) AddItem(context.Context, string, bottool.ItemDraft) (bottool.Item, error) {
	return bottool.Item{}, errSignedOut
}

func (signedOutBoard) ChangeItem(context.Context, string, string, string, string) (bottool.Item, error) {
	return bottool.Item{}, errSignedOut
}

func (signedOutBoard) HandOn(context.Context, string, string, []string) (bottool.Item, error) {
	return bottool.Item{}, errSignedOut
}

func (signedOutBoard) Finish(context.Context, string, string) (bottool.Item, error) {
	return bottool.Item{}, errSignedOut
}

func (signedOutBoard) Place(context.Context, string, string, bottool.OrderDraft) (bottool.Order, error) {
	return bottool.Order{}, errSignedOut
}

func (signedOutBoard) Orders(context.Context, string) ([]bottool.Order, error) {
	return nil, errSignedOut
}

func (signedOutBoard) Order(context.Context, string, string) (bottool.OrderDetail, error) {
	return bottool.OrderDetail{}, errSignedOut
}

// coworkOf answers the organization's Cowork the registered bots act
// in: the platform as each bot itself where the PC has an account, else
// one that asks to sign in.
func coworkOf(platform registeredbot.Platform, acting account.Acting) bottool.Cowork {
	if p, ok := platform.(interface {
		Cowork(account.Acting) bottool.Cowork
	}); ok {
		return p.Cowork(acting)
	}
	return signedOutCowork{}
}

// signedOutCowork is the bottool.Cowork of a PC with no account: every
// call says to sign in.
type signedOutCowork struct{}

var _ bottool.Cowork = signedOutCowork{}

func (signedOutCowork) Self(context.Context, string) (string, error) { return "", errSignedOut }

func (signedOutCowork) Children(context.Context, string, string) ([]document.Node, error) {
	return nil, errSignedOut
}

func (signedOutCowork) Node(context.Context, string, string) (document.Node, error) {
	return document.Node{}, errSignedOut
}

func (signedOutCowork) Search(context.Context, string, string, string) ([]document.Node, error) {
	return nil, errSignedOut
}

func (signedOutCowork) Backlinks(context.Context, string, string) ([]document.Node, error) {
	return nil, errSignedOut
}

func (signedOutCowork) Create(context.Context, string, document.NodeDraft) (document.Node, error) {
	return document.Node{}, errSignedOut
}

func (signedOutCowork) Change(context.Context, string, string, document.NodeChange) (document.Node, error) {
	return document.Node{}, errSignedOut
}

func (signedOutCowork) Memory(context.Context, string, string, string) ([]document.Node, error) {
	return nil, errSignedOut
}

func (signedOutCowork) MemoryNode(context.Context, string, string) (document.Node, error) {
	return document.Node{}, errSignedOut
}

func (signedOutCowork) Remember(context.Context, string, document.NodeDraft) (document.Node, error) {
	return document.Node{}, errSignedOut
}

func (signedOutCowork) ChangeMemory(context.Context, string, string, document.NodeChange) (document.Node, error) {
	return document.Node{}, errSignedOut
}

func (signedOutCowork) Forget(context.Context, string, string) error { return errSignedOut }

// botTasksOf answers the organization's tasks the registered bots work:
// the platform as each bot itself where the PC has an account, else one
// that asks to sign in.
func botTasksOf(platform registeredbot.Platform, acting account.Acting) bottool.Tasks {
	if p, ok := platform.(interface {
		Tasks(account.Acting) bottool.Tasks
	}); ok {
		return p.Tasks(acting)
	}
	return signedOutTasks{}
}

// signedOutTasks is the bottool.Tasks of a PC with no account: every
// call says to sign in.
type signedOutTasks struct{}

var (
	_ bottool.Tasks  = signedOutTasks{}
	_ tasktool.Tasks = signedOutTasks{}
)

func (signedOutTasks) Found(context.Context, string, string) (bottool.Found, error) {
	return bottool.Found{}, errSignedOut
}

func (signedOutTasks) GiveApproved(context.Context, string, string, tasktool.Draft) error {
	return errSignedOut
}

func (signedOutTasks) MoveApproved(
	context.Context, string, string, string, document.TaskSeen, tasktool.MoveDraft,
) error {
	return errSignedOut
}

func (signedOutTasks) CommentApproved(context.Context, string, string, string, string) error {
	return errSignedOut
}

func (s signedOutTasks) As(string, string) tasktool.Tasks { return s }

func (signedOutTasks) Questions(context.Context, string, string) ([]tasktool.Question, error) {
	return nil, errSignedOut
}

func (signedOutTasks) Self(context.Context) (string, error) { return "", errSignedOut }

func (signedOutTasks) List(context.Context, bool) (tasktool.List, error) {
	return tasktool.List{}, errSignedOut
}

func (signedOutTasks) Read(context.Context, string) (tasktool.Detail, error) {
	return tasktool.Detail{}, errSignedOut
}

func (signedOutTasks) Give(context.Context, tasktool.Draft) (tasktool.Task, error) {
	return tasktool.Task{}, errSignedOut
}

func (signedOutTasks) Move(context.Context, string, tasktool.MoveDraft) (tasktool.Task, error) {
	return tasktool.Task{}, errSignedOut
}

func (signedOutTasks) Answer(context.Context, string, string, tasktool.AnswerDraft) (tasktool.Task, error) {
	return tasktool.Task{}, errSignedOut
}

func (signedOutTasks) SetHelpers(context.Context, string, string, []string) (tasktool.Task, error) {
	return tasktool.Task{}, errSignedOut
}

func (signedOutTasks) Comment(context.Context, string, string) (tasktool.Task, error) {
	return tasktool.Task{}, errSignedOut
}

// botCommentsOf answers what is said about the organization's pages as
// the registered bots read and write it, else a refusal that asks to
// sign in.
func botCommentsOf(platform registeredbot.Platform, acting account.Acting) bottool.Comments {
	if p, ok := platform.(interface {
		Comments(account.Acting) bottool.Comments
	}); ok {
		return p.Comments(acting)
	}
	return signedOutComments{}
}

// signedOutComments is the bottool.Comments of a PC with no account:
// every call says to sign in.
type signedOutComments struct{}

func (signedOutComments) Title(context.Context, string, string) (string, error) {
	return "", errSignedOut
}

func (signedOutComments) List(
	context.Context, string, document.CommentedPage, document.CommentQuery,
) (document.CommentList, error) {
	return document.CommentList{}, errSignedOut
}

func (signedOutComments) Blocks(context.Context, string, string) ([]document.CommentBlock, error) {
	return nil, errSignedOut
}

func (signedOutComments) Add(
	context.Context, string, document.CommentedPage, document.CommentDraft,
) (document.Comment, error) {
	return document.Comment{}, errSignedOut
}

func (signedOutComments) Resolve(context.Context, string, document.CommentedPage, string, bool) error {
	return errSignedOut
}

func (signedOutComments) Notices(context.Context, string, bool) ([]bottool.Notice, bool, error) {
	return nil, false, errSignedOut
}

func (signedOutComments) ReadNotices(context.Context, string, []string) error { return errSignedOut }

// shownOf answers what the owner is shown of their registered bots'
// organizations, else a refusal that asks to sign in.
func shownOf(platform registeredbot.Platform, acting account.Acting) bottool.OwnersView {
	if p, ok := platform.(interface {
		OwnersView(account.Acting) bottool.OwnersView
	}); ok {
		return p.OwnersView(acting)
	}
	return signedOutView{}
}

// signedOutView is the bottool.OwnersView of a PC with no account.
type signedOutView struct{}

func (signedOutView) Title(context.Context, string, string) (string, error) { return "", errSignedOut }

func (signedOutView) Comments(context.Context, string, string, document.CommentQuery) (document.CommentList, error) {
	return document.CommentList{}, errSignedOut
}

func (signedOutView) Names(context.Context, string, []string) (map[string]string, error) {
	return nil, errSignedOut
}

// skillsOf answers the skills the registered bots are given, else a
// refusal that asks to sign in.
func skillsOf(platform registeredbot.Platform, acting account.Acting) bottool.Skills {
	if p, ok := platform.(interface {
		Skills(account.Acting) bottool.Skills
	}); ok {
		return p.Skills(acting)
	}
	return signedOutSkills{}
}

// signedOutSkills is the bottool.Skills of a PC with no account: every
// call says to sign in.
type signedOutSkills struct{}

func (signedOutSkills) List(context.Context, string) ([]hubtool.Skill, error) {
	return nil, errSignedOut
}

func (signedOutSkills) Read(context.Context, string, string) (hubtool.SkillText, error) {
	return hubtool.SkillText{}, errSignedOut
}

// connectionsOf answers the connections of their organizations that
// garam calls for the registered bots, nil on a PC with no account,
// whose bots have none.
func connectionsOf(platform registeredbot.Platform, acting account.Acting) bottool.OrganizationConnections {
	if p, ok := platform.(interface {
		Connections(account.Acting) bottool.OrganizationConnections
	}); ok {
		return p.Connections(acting)
	}
	return nil
}

// emailOf answers the email of the registered bots, nil on a PC with no
// account, whose bots have none.
func emailOf(platform registeredbot.Platform, acting account.Acting) bottool.OrganizationEmail {
	if p, ok := platform.(interface {
		Email(account.Acting) bottool.OrganizationEmail
	}); ok {
		return p.Email(acting)
	}
	return nil
}

// contactsOf answers whom the registered bots can write to in their
// organization, else a refusal that asks to sign in.
func contactsOf(platform registeredbot.Platform, acting account.Acting) bottool.Contacts {
	if p, ok := platform.(interface {
		Contacts(account.Acting) bottool.Contacts
	}); ok {
		return p.Contacts(acting)
	}
	return signedOutContacts{}
}

// signedOutContacts is the bottool.Contacts of a PC with no account:
// every call says to sign in.
type signedOutContacts struct{}

func (signedOutContacts) TeamMail(context.Context, string) ([]hubtool.Mail, bool, error) {
	return nil, false, errSignedOut
}

func (signedOutContacts) List(context.Context, string) (hubtool.ContactList, error) {
	return hubtool.ContactList{}, errSignedOut
}

func (signedOutContacts) Find(context.Context, string, hubtool.ContactSearch) (hubtool.ContactsFound, error) {
	return hubtool.ContactsFound{}, errSignedOut
}

func (signedOutContacts) Lookup(context.Context, string, []string) (map[string]hubtool.Contact, error) {
	return nil, errSignedOut
}

func (signedOutContacts) Self(context.Context, string) (string, error) { return "", errSignedOut }

func (signedOutContacts) Write(context.Context, string, hubtool.Addressee, hubtool.Message) (hubtool.Sent, error) {
	return hubtool.Sent{}, errSignedOut
}
