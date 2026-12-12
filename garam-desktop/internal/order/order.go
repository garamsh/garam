// Package order owns the Store's orders: an order is placed on a
// published product of an organization this PC joined, becomes an item
// at the product's first process, runs along the processes by the
// product's own rules, and is delivered as that item's content once the
// item is done (ADR-0236).
package order

import (
	"context"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/product"
	"github.com/garamsh/garam/lib/errorx"
)

// State is where an order stands.
type State string

// The states of an order.
const (
	// StateOpen is an order whose item is still on its way.
	StateOpen State = "open"
	// StateDelivered is an order whose item is done and whose result is
	// kept.
	StateDelivered State = "delivered"
	// StateWithdrawn is an order whose item the hub no longer shows:
	// its product was removed, or its organization was left.
	StateWithdrawn State = "withdrawn"
)

// Order is what an orderer asked of a product, how far it went and, once
// delivered, what came of it.
type Order struct {
	ID      string `json:"id"`
	Product string `json:"product"`
	// Organization is the product's organization when the order was
	// placed.
	Organization string `json:"organization"`
	// Orderer is the participant who placed it.
	Orderer string `json:"orderer"`
	Title   string `json:"title"`
	Request string `json:"request"`
	// Item is the item that runs the order.
	Item  string `json:"item"`
	State State  `json:"state"`
	// Steps are the processes the item went through, the first first.
	Steps    []Step    `json:"steps"`
	PlacedAt time.Time `json:"placedAt"`
	// Result is the item's content as it was when it was done, empty
	// until delivered. DeliveredAt is zero until then.
	Result      string    `json:"result"`
	DeliveredAt time.Time `json:"deliveredAt"`
}

// Step is the item reaching a process.
type Step struct {
	Process string    `json:"process"`
	Name    string    `json:"name"`
	By      string    `json:"by"`
	At      time.Time `json:"at"`
}

// Draft is what an orderer gives of an order.
type Draft struct {
	Title   string `json:"title"`
	Request string `json:"request"`
}

// Record is what the repository keeps of an order: the rest is read from
// its item.
type Record struct {
	ID           string
	Product      string
	Organization string
	Orderer      string
	Title        string
	Request      string
	Item         string
	PlacedAt     time.Time
	Result       string
	DeliveredAt  time.Time
}

var (
	// ErrNotPublished is an order on a product the Store does not show.
	ErrNotPublished = errorx.New(errorx.KindFailedPrecondition, "the product is not published in the Store")
	// ErrNoProcess is an order on a product with no process to run it.
	ErrNoProcess = errorx.New(errorx.KindFailedPrecondition, "the product has no process to run an order")
	// ErrOrderer is an order placed by one who is no participant.
	ErrOrderer = errorx.New(errorx.KindInvalidArgument, "an order is placed by a participant")
	// ErrUnknown is an order the orderer did not place, or none.
	ErrUnknown = errorx.New(errorx.KindNotFound, "no such order")
)

// Products is what orders do with products. product.Service is it.
type Products interface {
	Product(ctx context.Context, id string) (product.Product, []product.Process, error)
	CreateItem(ctx context.Context, actor, task string, d product.ItemDraft) (product.Item, error)
	Item(ctx context.Context, id string) (product.Item, []product.Move, error)
}

// Participants is who orders. participant.Service is it.
type Participants interface {
	Resolve(ctx context.Context, id string) (participant.Participant, error)
}

// Repository keeps orders.
type Repository interface {
	// Add keeps r.
	Add(ctx context.Context, r Record) error
	// Order answers the order id. None is ErrUnknown.
	Order(ctx context.Context, id string) (Record, error)
	// Orders answers the orders of orderer, or of organization where
	// orderer is empty, the latest first; both empty answers none.
	Orders(ctx context.Context, orderer, organization string) ([]Record, error)
	// Deliver keeps result as the delivery of the order id unless it
	// has one.
	Deliver(ctx context.Context, id, result string, at time.Time) error
	// Remove forgets the order id, which is none when it is unknown.
	Remove(ctx context.Context, id string) error
	// OfProduct answers the orders placed on the product.
	OfProduct(ctx context.Context, product string) ([]Record, error)
}
