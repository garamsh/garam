package app

import (
	"context"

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

func (s signedOutTasks) As(string, string) tasktool.Tasks { return s }

func (signedOutTasks) Questions(context.Context, string, string) ([]tasktool.Question, error) {
	return nil, errSignedOut
}

func (signedOutTasks) Self(context.Context) (string, error) { return "", errSignedOut }

func (signedOutTasks) List(context.Context, bool) (tasktool.List, error) {
	return tasktool.List{}, errSignedOut
}

func (signedOutTasks) Read(context.Context, string) (tasktool.Page, error) {
	return tasktool.Page{}, errSignedOut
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
