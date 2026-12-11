package product

import (
	"context"
	"crypto/rand"
	"fmt"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

func (s *service) Products(ctx context.Context) ([]Product, error) {
	return s.repository.Products(ctx)
}

func (s *service) Product(ctx context.Context, id string) (Product, []Process, error) {
	return s.repository.Product(ctx, id)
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
	p, err := s.productDraft(ctx, d)
	if err != nil {
		return Product{}, err
	}
	p.ID = rand.Text()
	if err := s.repository.AddProduct(ctx, p); err != nil {
		return Product{}, err
	}
	return p, nil
}

func (s *service) ChangeProduct(ctx context.Context, actor, id string, d ProductDraft) (Product, error) {
	kept, _, err := s.repository.Product(ctx, id)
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
	return p, nil
}

func (s *service) RemoveProduct(ctx context.Context, actor, id string) error {
	kept, _, err := s.repository.Product(ctx, id)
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
