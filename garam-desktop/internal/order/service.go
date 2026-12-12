package order

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/product"
	"github.com/garamsh/garam/lib/errorx"
)

// Service is what the hub does with orders. An orderer is a participant
// and reads only the orders it placed; the owner's reads are Organization
// and Order with the owner as orderer.
type Service interface {
	// Place places an order by orderer on the published product, which
	// becomes an item at the product's first process, whose owner is
	// woken as the owner's act, through the check every wake meets.
	Place(ctx context.Context, orderer, productID string, d Draft) (Order, error)
	// Orders answers the orders orderer placed, the latest first, each as
	// far as it went.
	Orders(ctx context.Context, orderer string) ([]Order, error)
	// Order answers the order id when orderer placed it, ErrUnknown
	// otherwise.
	Order(ctx context.Context, orderer, id string) (Order, error)
	// Received answers the orders placed on the products of
	// organization, whoever placed them, the latest first.
	Received(ctx context.Context, organization string) ([]Order, error)
	// Settle keeps the delivery of every order of the product whose item
	// is done and not yet read, which the removal of the product would
	// otherwise take with its items.
	Settle(ctx context.Context, productID string) error
}

type service struct {
	repository   Repository
	products     Products
	participants Participants
	now          func() time.Time
}

// NewService returns the Service over its parts, which tells the time
// by now.
func NewService(repository Repository, products Products, participants Participants, now func() time.Time) Service {
	return &service{repository: repository, products: products, participants: participants, now: now}
}

func (s *service) Place(ctx context.Context, orderer, productID string, d Draft) (Order, error) {
	_, err := s.orderer(ctx, orderer)
	if err != nil {
		return Order{}, err
	}
	prod, processes, err := s.products.Product(ctx, productID)
	if err != nil {
		return Order{}, err
	}
	if !prod.Published {
		return Order{}, ErrNotPublished
	}
	if len(processes) == 0 {
		return Order{}, ErrNoProcess
	}
	// The order is kept before its item exists, under the identifier the
	// item will take, so that a write that fails leaves no item without
	// an order: an order whose item was never made reads as withdrawn,
	// and is forgotten again below.
	r := Record{
		ID: rand.Text(), Product: prod.ID, Organization: prod.Organization, Orderer: orderer,
		Title: strings.TrimSpace(d.Title), Request: d.Request, Item: rand.Text(), PlacedAt: s.now(),
	}
	if err := s.repository.Add(ctx, r); err != nil {
		return Order{}, err
	}
	_, err = s.products.CreateItem(ctx, participant.OwnerID, "", product.ItemDraft{
		ID: r.Item, Product: prod.ID, Process: entry(processes).ID, Title: d.Title,
		Content: fmt.Sprintf("Order from %s.\n\n%s", orderer, d.Request),
	})
	if err != nil {
		return Order{}, errors.Join(err, s.repository.Remove(context.WithoutCancel(ctx), r.ID))
	}
	return s.read(ctx, r)
}

func (s *service) Settle(ctx context.Context, productID string) error {
	records, err := s.repository.OfProduct(ctx, productID)
	if err != nil {
		return err
	}
	_, err = s.readAll(ctx, records)
	return err
}

// orderer answers nil where id is a participant, not a group.
func (s *service) orderer(ctx context.Context, id string) (participant.Participant, error) {
	p, err := s.participants.Resolve(ctx, id)
	if errors.Is(err, participant.ErrUnknown) || err == nil && p.ID != id {
		return participant.Participant{}, fmt.Errorf("%w: %q", ErrOrderer, id)
	}
	if err != nil {
		return participant.Participant{}, errorx.Wrap(err, fmt.Sprintf("find the orderer %q", id))
	}
	return p, nil
}

func (s *service) Orders(ctx context.Context, orderer string) ([]Order, error) {
	if _, err := s.orderer(ctx, orderer); err != nil {
		return nil, err
	}
	records, err := s.repository.Orders(ctx, orderer, "")
	if err != nil {
		return nil, err
	}
	return s.readAll(ctx, records)
}

func (s *service) Received(ctx context.Context, organization string) ([]Order, error) {
	if organization == "" {
		return []Order{}, nil
	}
	records, err := s.repository.Orders(ctx, "", organization)
	if err != nil {
		return nil, err
	}
	return s.readAll(ctx, records)
}

func (s *service) Order(ctx context.Context, orderer, id string) (Order, error) {
	r, err := s.repository.Order(ctx, id)
	if err != nil {
		return Order{}, err
	}
	// Another orderer's order is answered as none, so that no one learns
	// which orders exist.
	if r.Orderer != orderer && orderer != participant.OwnerID {
		return Order{}, ErrUnknown
	}
	return s.read(ctx, r)
}

func (s *service) readAll(ctx context.Context, records []Record) ([]Order, error) {
	all := make([]Order, 0, len(records))
	for _, r := range records {
		o, err := s.read(ctx, r)
		if err != nil {
			return nil, err
		}
		all = append(all, o)
	}
	return all, nil
}

// read answers r as far as its item went, and keeps the delivery the
// first time the item is read done.
func (s *service) read(ctx context.Context, r Record) (Order, error) {
	o := Order{
		ID: r.ID, Product: r.Product, Organization: r.Organization, Orderer: r.Orderer, Title: r.Title,
		Request: r.Request, Item: r.Item, PlacedAt: r.PlacedAt, Steps: []Step{}, State: StateOpen,
	}
	if !r.DeliveredAt.IsZero() {
		o.State, o.Result, o.DeliveredAt = StateDelivered, r.Result, r.DeliveredAt
	}
	item, moves, err := s.products.Item(ctx, r.Item)
	if errors.Is(err, product.ErrUnknownItem) || errors.Is(err, product.ErrUnknownProduct) {
		if o.State != StateDelivered {
			o.State = StateWithdrawn
		}
		return o, nil
	}
	if err != nil {
		return Order{}, err
	}
	o.Steps, err = s.steps(ctx, r.Product, moves)
	if err != nil {
		return Order{}, err
	}
	if o.State == StateDelivered || item.State != product.StateDone {
		return o, nil
	}
	at := s.now()
	if err := s.repository.Deliver(ctx, r.ID, item.Content, at); err != nil {
		return Order{}, err
	}
	kept, err := s.repository.Order(ctx, r.ID)
	if err != nil {
		return Order{}, err
	}
	o.State, o.Result, o.DeliveredAt = StateDelivered, kept.Result, kept.DeliveredAt
	return o, nil
}

// steps are the processes the moves reached, named as the product names
// them now; a process since removed has no name.
func (s *service) steps(ctx context.Context, productID string, moves []product.Move) ([]Step, error) {
	_, processes, err := s.products.Product(ctx, productID)
	if err != nil {
		return nil, err
	}
	names := make(map[string]string, len(processes))
	for _, p := range processes {
		names[p.ID] = p.Name
	}
	steps := []Step{}
	for _, m := range moves {
		for _, to := range m.To {
			steps = append(steps, Step{Process: to, Name: names[to], By: m.By, At: m.At})
		}
	}
	return steps, nil
}

// entry is the process an order starts at: the first, in the order the
// product keeps them, that no other process names as next, so that an
// order meets every process the product runs. Processes that all name
// each other have no such head, and the first of them is the entry.
func entry(processes []product.Process) product.Process {
	named := map[string]bool{}
	for _, p := range processes {
		for _, next := range p.Next {
			named[next] = true
		}
	}
	for _, p := range processes {
		if !named[p.ID] {
			return p
		}
	}
	return processes[0]
}
