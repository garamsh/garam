package product

import (
	"context"
	"time"
)

// Service is what the hub does with products. An actor is a
// participant, the owner or a bot, never a group; a task is the bot's
// task in hand as the daemon names it, empty for the owner. Everyone
// reads everything; who changes what is acts.go's rule. A creation, a
// hand-on or a finish from a task the waker refuses keeps nothing.
type Service interface {
	// Products answers the current organization's products, ordered by
	// name, and none for this PC only.
	Products(ctx context.Context) ([]Product, error)
	// Product answers the product id with its processes. A product of
	// an organization this PC has not joined is none.
	Product(ctx context.Context, id string) (Product, []Process, error)
	// CreateProduct keeps a new product in the current organization,
	// which this PC only has not: ErrNoOrganization.
	CreateProduct(ctx context.Context, actor string, d ProductDraft) (Product, error)
	// ChangeProduct makes the product id what d says.
	ChangeProduct(ctx context.Context, actor, id string, d ProductDraft) (Product, error)
	// SetPromotion keeps what the Store shows of the product id. The
	// owner and the product's manager may.
	SetPromotion(ctx context.Context, actor, id string, p Promotion) (Product, error)
	// Publish has the Store show the product id: it needs a promotion
	// title and short intro and a process. The owner and the product's
	// manager may.
	Publish(ctx context.Context, actor, id string) (Product, error)
	// Unpublish has the Store stop showing the product id.
	Unpublish(ctx context.Context, actor, id string) (Product, error)
	// RemoveProduct forgets the product id with its processes and items,
	// refusing the wakes about its items still held for the owner.
	RemoveProduct(ctx context.Context, actor, id string) error
	// AddProcess keeps a new process of the product.
	AddProcess(ctx context.Context, actor, product string, d ProcessDraft) (Process, error)
	// ChangeProcess makes the process id what d says.
	ChangeProcess(ctx context.Context, actor, id string, d ProcessDraft) (Process, error)
	// RemoveProcess forgets the process id, which holds no item and is
	// no process's next.
	RemoveProcess(ctx context.Context, actor, id string) error
	// Items answers the items f picks, in the order they were made.
	Items(ctx context.Context, f Filter) ([]Item, error)
	// Item answers the item id with its moves, the first first, a held
	// wake's as the owner has since answered it.
	Item(ctx context.Context, id string) (Item, []Move, error)
	// CreateItem keeps a new item in the process d names and wakes that
	// process's owner.
	CreateItem(ctx context.Context, actor, task string, d ItemDraft) (Item, error)
	// ChangeItem makes the item id's title and content what d says.
	ChangeItem(ctx context.Context, actor, id string, d ItemDraft) (Item, error)
	// HandOn moves the item to the one next process named, or splits it
	// into a sub-item in each of several, and wakes each next owner.
	HandOn(ctx context.Context, actor, task, item string, next []string) (Item, error)
	// Finish makes an item at a final process done; the last of a
	// parent's sub-items to finish opens the parent again and wakes its
	// process's owner.
	Finish(ctx context.Context, actor, task, item string) (Item, error)
	// Resume asks again the wakes the waker never answered.
	Resume(ctx context.Context) error
}

type service struct {
	repository    Repository
	participants  Participants
	organizations Organizations
	waker         Waker
	now           func() time.Time
}

// NewService returns the Service over its parts, which wakes the next
// owners through waker, keeps products in the organizations and tells
// the time by now.
func NewService(
	repository Repository, participants Participants, organizations Organizations, waker Waker, now func() time.Time,
) Service {
	return &service{
		repository: repository, participants: participants, organizations: organizations, waker: waker, now: now,
	}
}
