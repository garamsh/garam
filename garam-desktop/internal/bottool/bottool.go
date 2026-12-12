// Package bottool owns the tools the hub serves a bot: sending chat and
// mail, reading its inbox, listing whom it can address, listing,
// reading, creating and changing documents, reading products and moving
// their items along a process (ADR-0219 decisions 8 to 10, 14, 15 and
// 18), the tools of each connector the owner gave it (decisions 12
// and 16, ADR-0223), and the requests it sends with the owner's
// secrets (ADR-0227). It dispatches each call to the domains as the
// bot that made it, from the task it has in hand, and knows no
// transport: bottool/daemon carries the calls over interface 12.
package bottool

import (
	"context"
	"encoding/json"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/order"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/product"
)

// Entry is the name of the tools entry a bot declares for the hub's
// tools, the one tool server a bot of the desktop declares.
const Entry = "hub"

// Tool is one tool the hub serves, as a bot's model reads it.
type Tool struct {
	Name        string
	Description string
	// Schema is the JSON Schema of the call's arguments, an object.
	Schema json.RawMessage
}

// Call is one call a bot made. Bot and Task are what the daemon knows
// of it, never what the bot names.
type Call struct {
	Bot string
	// Task is the identifier of the message the bot's task in hand
	// handles.
	Task      string
	Name      string
	Arguments json.RawMessage
}

// Answer is what a call is answered. A failed one tells the bot why,
// which its model reads.
type Answer struct {
	Text string
	// Structured is the answer as an object, where it is one.
	Structured json.RawMessage
	Failed     bool
}

// Service is the hub's tools.
type Service interface {
	// Lists answers the tools the hub serves each bot now: its own, and
	// the tools of each connector the bot is given.
	Lists(ctx context.Context) (Lists, error)
	// Given answers the connectors each bot is given now, which Lists
	// follows: where it changed, the lists are out of date.
	Given(ctx context.Context) (Given, error)
	// Call answers c. What it cannot do is a failed answer, never an
	// error: the call ends, and not the task.
	Call(ctx context.Context, c Call) Answer
}

// Messages is what the tools do with messages, and the check of a
// connector's call. message.Service is it.
type Messages interface {
	Send(ctx context.Context, d message.Draft) (message.Message, error)
	Inbox(ctx context.Context, participant string) ([]message.Mail, error)
	MarkRead(ctx context.Context, participant, id string) error
	UseTool(ctx context.Context, bot, tool string) error
	RecordToolUse(ctx context.Context, bot, task, tool string) error
}

// Participants is who a bot can address. participant.Service is it.
type Participants interface {
	List(ctx context.Context) ([]participant.Participant, error)
}

// Documents is what the tools do with documents. document.Service is
// it.
type Documents interface {
	List(ctx context.Context) ([]document.Summary, error)
	Get(ctx context.Context, id string) (document.Document, error)
	Create(ctx context.Context, author string, d document.Draft) (document.Document, error)
	Change(ctx context.Context, editor, id string, d document.Draft) (document.Document, error)
	Access(ctx context.Context, participant, id string) (document.Level, error)
	Images(ctx context.Context, id string) ([]document.Image, error)
	Folders(ctx context.Context) ([]document.Folder, []document.Rule, error)
	Version(ctx context.Context, id string, number int) (document.Version, error)
	History(ctx context.Context, id string) ([]document.Version, error)
	Undo(ctx context.Context, editor, id string, number int) (document.Document, error)
	Suggest(ctx context.Context, author string, s document.NewSuggestion) (document.Suggestion, error)
	Suggestions(ctx context.Context, id string) ([]document.Suggestion, error)
	DecideSuggestion(ctx context.Context, decider, id string, accept bool) (document.Suggestion, error)
	WriteCopy(ctx context.Context, author string, c document.NewCopy) (document.Copy, error)
	Copies(ctx context.Context, id string) ([]document.Copy, error)
	ViewCopy(ctx context.Context, id string) (document.CopyView, error)
	DecideCopy(ctx context.Context, decider, id string, apply bool) (document.Copy, error)
}

// Products is what the tools do with products and their items.
// product.Service is it.
type Products interface {
	Products(ctx context.Context) ([]product.Product, error)
	Product(ctx context.Context, id string) (product.Product, []product.Process, error)
	Items(ctx context.Context, f product.Filter) ([]product.Item, error)
	Item(ctx context.Context, id string) (product.Item, []product.Move, error)
	CreateItem(ctx context.Context, actor, task string, d product.ItemDraft) (product.Item, error)
	ChangeItem(ctx context.Context, actor, id string, d product.ItemDraft) (product.Item, error)
	HandOn(ctx context.Context, actor, task, item string, next []string) (product.Item, error)
	Finish(ctx context.Context, actor, task, item string) (product.Item, error)
}

// Orders is what the tools do with the Store's orders. order.Service is
// it.
type Orders interface {
	Place(ctx context.Context, orderer, productID string, d order.Draft) (order.Order, error)
	Orders(ctx context.Context, orderer string) ([]order.Order, error)
	Order(ctx context.Context, orderer, id string) (order.Order, error)
}

type service struct {
	messages     Messages
	participants Participants
	documents    Documents
	products     Products
	orders       Orders
	connectors   Connectors
	secrets      Secrets
	// restricted says whether a bot is served the messaging tools alone.
	restricted func(ctx context.Context, bot string) (bool, error)
}

// Option changes how NewService serves.
type Option func(*service)

// Restricting has the hub serve a bot for which restricted answers true
// the messaging tools alone, the ones that reach its own chat and mail.
// A bot registered with an organization is one: it is made from a SOUL
// and holds nothing of the owner's, so the owner's documents, products,
// orders, connectors and secrets are not served it (ADR-0258). An
// answer it cannot read refuses the call.
func Restricting(restricted func(ctx context.Context, bot string) (bool, error)) Option {
	return func(s *service) { s.restricted = restricted }
}

// NewService returns the tools over messages, participants, documents,
// products, connectors and secrets.
func NewService(
	messages Messages, participants Participants, documents Documents, products Products, orders Orders,
	connectors Connectors, secrets Secrets, options ...Option,
) Service {
	s := &service{
		messages: messages, participants: participants, documents: documents, products: products, orders: orders,
		connectors: connectors, secrets: secrets,
	}
	for _, o := range options {
		o(s)
	}
	return s
}
