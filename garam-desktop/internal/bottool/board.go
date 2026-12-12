package bottool

import (
	"context"
	"time"
)

// Board is what the tools do with an organization's products and the
// Store's orders, as the bot that called: the platform answers each call
// with that bot's own credential and decides what it may (ADR-0275). A
// bot with no active registration, or none of this PC's credential, is
// refused by it.
type Board interface {
	// Products lists the products of the organization the bot acts in.
	Products(ctx context.Context, bot string) ([]Product, error)
	// Product reads one product with its processes and its items.
	Product(ctx context.Context, bot, id string) (ProductBoard, error)
	AddItem(ctx context.Context, bot string, d ItemDraft) (Item, error)
	ChangeItem(ctx context.Context, bot, id, title, content string) (Item, error)
	HandOn(ctx context.Context, bot, id string, next []string) (Item, error)
	Finish(ctx context.Context, bot, id string) (Item, error)
	// Place orders from a product of the Store in the bot's own name.
	Place(ctx context.Context, bot, product string, d OrderDraft) (Order, error)
	Orders(ctx context.Context, bot string) ([]Order, error)
	Order(ctx context.Context, bot, id string) (OrderDetail, error)
}

// Product is a product of an organization.
type Product struct {
	ID           string
	Name         string
	Manager      string
	Organization string
	// Published says whether the Store shows it.
	Published bool
}

// Process is a step of a product's work and the processes that may
// follow it.
type Process struct {
	ID    string
	Name  string
	Owner string
	// Mine says the bot that asked is the process's owner.
	Mine bool
	Next []string
}

// Item is a piece of a product's work at one process.
type Item struct {
	ID        string
	Product   string
	Process   string
	Parent    string
	Title     string
	Content   string
	State     string
	SubItems  []string
	ChangedAt time.Time
}

// ProductBoard is a product with its processes and its items.
type ProductBoard struct {
	Product   Product
	Processes []Process
	Items     []Item
}

// ItemDraft is an item to add at a process.
type ItemDraft struct {
	Process string
	Title   string
	Content string
}

// OrderDraft is what a bot asks a product to make.
type OrderDraft struct {
	Title   string
	Request string
}

// Order is an order a bot placed.
type Order struct {
	ID          string
	Product     string
	ProductName string
	// Maker is the organization that makes the product.
	Maker   string
	Title   string
	Request string
	// State is open, delivered or withdrawn.
	State string
	// Turn is whose move it waits for: orderer, maker or none.
	Turn     string
	Result   string
	PlacedAt time.Time
}

// OrderStep is a process an order went through.
type OrderStep struct {
	Process string
	At      time.Time
}

// OrderDetail is an order with the processes it went through.
type OrderDetail struct {
	Order Order
	Steps []OrderStep
}
