package product

import (
	"context"
	"crypto/rand"
	"fmt"
	"slices"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/lib/errorx"
)

func (s *service) Products(ctx context.Context) ([]Product, error) {
	current, _, err := s.joined(ctx)
	if err != nil {
		return nil, err
	}
	if current == "" {
		return []Product{}, nil
	}
	return s.repository.Products(ctx, current)
}

func (s *service) Product(ctx context.Context, id string) (Product, []Process, error) {
	return s.within(ctx, id)
}

// joined answers the current organization, empty for this PC only,
// and the joined ones. The products kept before they had an
// organization go to the current one, the first to be chosen.
func (s *service) joined(ctx context.Context) (current string, all []string, err error) {
	if current, err = s.organizations.Current(ctx); err != nil {
		return "", nil, errorx.Wrap(err, "read the current organization")
	}
	if all, err = s.organizations.Joined(ctx); err != nil {
		return "", nil, errorx.Wrap(err, "read the joined organizations")
	}
	if current != "" {
		if err := s.repository.Adopt(ctx, current); err != nil {
			return "", nil, err
		}
	}
	if all == nil {
		all = []string{}
	}
	return current, all, nil
}

// within answers the product id with its processes where it belongs
// to an organization this PC joined, and ErrUnknownProduct otherwise:
// a product of an organization this PC left is kept and not shown.
func (s *service) within(ctx context.Context, id string) (Product, []Process, error) {
	_, all, err := s.joined(ctx)
	if err != nil {
		return Product{}, nil, err
	}
	p, processes, err := s.repository.Product(ctx, id)
	if err != nil {
		return Product{}, nil, err
	}
	if p.Organization == "" || !slices.Contains(all, p.Organization) {
		return Product{}, nil, ErrUnknownProduct
	}
	return p, processes, nil
}

// CreateProduct is the owner's alone: nobody else manages a product
// before it exists.
func (s *service) CreateProduct(ctx context.Context, actor string, d ProductDraft) (Product, error) {
	if err := s.allow(ctx, actor); err != nil {
		return Product{}, err
	}
	if actor != participant.OwnerID {
		return Product{}, fmt.Errorf("%w: only the owner creates a product", ErrNotAllowed)
	}
	current, _, err := s.joined(ctx)
	if err != nil {
		return Product{}, err
	}
	if current == "" {
		return Product{}, ErrNoOrganization
	}
	p, err := s.productDraft(ctx, d)
	if err != nil {
		return Product{}, err
	}
	p.ID, p.Organization = rand.Text(), current
	if err := s.repository.AddProduct(ctx, p); err != nil {
		return Product{}, err
	}
	return p, nil
}

func (s *service) ChangeProduct(ctx context.Context, actor, id string, d ProductDraft) (Product, error) {
	kept, _, err := s.within(ctx, id)
	if err != nil {
		return Product{}, err
	}
	if err := s.allow(ctx, actor, kept.Manager); err != nil {
		return Product{}, err
	}
	p, err := s.productDraft(ctx, d)
	if err != nil {
		return Product{}, err
	}
	p.ID = id
	if err := s.repository.ChangeProduct(ctx, p); err != nil {
		return Product{}, err
	}
	kept.Name, kept.Manager = p.Name, p.Manager
	return kept, nil
}

func (s *service) SetPromotion(ctx context.Context, actor, id string, p Promotion) (Product, error) {
	kept, _, err := s.within(ctx, id)
	if err != nil {
		return Product{}, err
	}
	if err := s.allow(ctx, actor, kept.Manager); err != nil {
		return Product{}, err
	}
	p, err = p.valid()
	if err != nil {
		return Product{}, err
	}
	// A published product keeps a title and a short intro: the card
	// the Store shows is never left empty.
	if kept.Published && (p.Title == "" || p.Summary == "") {
		return Product{}, ErrNotPublishable
	}
	if err := s.repository.SetPromotion(ctx, id, p); err != nil {
		return Product{}, err
	}
	kept.Promotion = p
	return kept, nil
}

func (s *service) Publish(ctx context.Context, actor, id string) (Product, error) {
	kept, processes, err := s.within(ctx, id)
	if err != nil {
		return Product{}, err
	}
	if err := s.allow(ctx, actor, kept.Manager); err != nil {
		return Product{}, err
	}
	if kept.Promotion.Title == "" || kept.Promotion.Summary == "" || len(processes) == 0 {
		return Product{}, ErrNotPublishable
	}
	return s.publish(ctx, kept, true)
}

func (s *service) Unpublish(ctx context.Context, actor, id string) (Product, error) {
	kept, _, err := s.within(ctx, id)
	if err != nil {
		return Product{}, err
	}
	if err := s.allow(ctx, actor, kept.Manager); err != nil {
		return Product{}, err
	}
	return s.publish(ctx, kept, false)
}

func (s *service) publish(ctx context.Context, p Product, published bool) (Product, error) {
	if err := s.repository.SetPublished(ctx, p.ID, published); err != nil {
		return Product{}, err
	}
	p.Published = published
	return p, nil
}

func (s *service) RemoveProduct(ctx context.Context, actor, id string) error {
	kept, _, err := s.within(ctx, id)
	if err != nil {
		return err
	}
	if err := s.allow(ctx, actor, kept.Manager); err != nil {
		return err
	}
	// The wakes held about its items are refused first, so that none
	// outlives them and a removal that stops between is finished by
	// removing again.
	items, err := s.repository.Items(ctx, Filter{Product: id})
	if err != nil {
		return err
	}
	if len(items) > 0 {
		about := make([]string, 0, len(items))
		for _, i := range items {
			about = append(about, i.ID)
		}
		if err := s.waker.Withdraw(ctx, about); err != nil {
			return err
		}
	}
	return s.repository.RemoveProduct(ctx, id)
}

// productDraft answers d as a product is kept, or why it cannot be.
func (s *service) productDraft(ctx context.Context, d ProductDraft) (Product, error) {
	n, err := name(d.Name)
	if err != nil {
		return Product{}, err
	}
	if err := s.resolves(ctx, d.Manager, ErrManager); err != nil {
		return Product{}, err
	}
	return Product{Name: n, Manager: d.Manager}, nil
}
