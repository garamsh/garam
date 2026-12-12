package product

import "context"

// Repository keeps products, their processes, their items and the
// items' moves. Every list it answers is non-nil.
type Repository interface {
	// AddProduct keeps p, with its organization, promotion and
	// publication.
	AddProduct(ctx context.Context, p Product) error
	// ChangeProduct keeps p's name and manager. None is
	// ErrUnknownProduct.
	ChangeProduct(ctx context.Context, p Product) error
	// SetPromotion keeps promotion as the one of the product id. None is
	// ErrUnknownProduct.
	SetPromotion(ctx context.Context, id string, promotion Promotion) error
	// SetPublished keeps whether the product id is published. None is
	// ErrUnknownProduct.
	SetPublished(ctx context.Context, id string, published bool) error
	// Adopt gives the products of no organization to organization.
	Adopt(ctx context.Context, organization string) error
	// RemoveProduct forgets the product id with its processes, items
	// and moves. None is ErrUnknownProduct.
	RemoveProduct(ctx context.Context, id string) error
	// Products answers the products of organization, ordered by name.
	Products(ctx context.Context, organization string) ([]Product, error)
	// Product answers the product id with its processes, in the order
	// they were added. None is ErrUnknownProduct.
	Product(ctx context.Context, id string) (Product, []Process, error)

	// AddProcess keeps p. A next process that is p or none of p's
	// product's is ErrNext; no product p names is ErrUnknownProduct.
	AddProcess(ctx context.Context, p Process) error
	// ChangeProcess keeps p's name, owner and next processes, as
	// AddProcess checks them. None is ErrUnknownProcess.
	ChangeProcess(ctx context.Context, p Process) error
	// RemoveProcess forgets the process id. One that holds an item or
	// that a process names next is ErrInUse; none is ErrUnknownProcess.
	RemoveProcess(ctx context.Context, id string) error
	// Process answers the process id. None is ErrUnknownProcess.
	Process(ctx context.Context, id string) (Process, error)

	// AddItem keeps i, created by r. No process i names is
	// ErrUnknownProcess.
	AddItem(ctx context.Context, i Item, r Record) error
	// Items answers the items f picks by product, process, state and
	// organizations,
	// in the order they were made. It reads no Owner.
	Items(ctx context.Context, f Filter) ([]Item, error)
	// Item answers the item id with its moves, the first first. None is
	// ErrUnknownItem.
	Item(ctx context.Context, id string) (Item, []Move, error)
	// Advance reads the item id with its family, lets step say what
	// changes and keeps that, in one step no other process comes
	// between. None is ErrUnknownItem; an error of step keeps nothing.
	Advance(ctx context.Context, id string, step func(Family) (Change, error)) error

	// Unwoken answers the wakes of the moves the waker has not answered,
	// the first first.
	Unwoken(ctx context.Context) ([]Wake, error)
	// Woke keeps w as the outcome of the move id, unless it has one.
	Woke(ctx context.Context, id string, w Woken) error
	// Decided keeps w as the outcome of the move id whose wake was
	// held, once the owner answered it. A move not held keeps its own.
	Decided(ctx context.Context, id string, w Woken) error
}

// Family is an item with its parent and the parent's sub-items, as
// Advance reads them.
type Family struct {
	Item Item
	// Parent is the item's parent, with no ID where it has none.
	Parent Item
	// Siblings are the parent's sub-items, the item among them; none
	// where it has no parent.
	Siblings []Item
}

// Change is what a step keeps: the items as they are to be, new ones
// added, and the moves made.
type Change struct {
	Items   []Item
	Records []Record
}

// Record is a move as it is kept, with the wake it asks. A move whose
// Woken is set when it is kept asks none.
type Record struct {
	Move Move
	Wake Wake
}
