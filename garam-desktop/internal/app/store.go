package app

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/order"
	"github.com/garamsh/garam/garam-desktop/internal/organization"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// StoreService is the Store's orders as the owner sees them: those
// placed on the current organization's products, and the owner's own
// (ADR-0235).
type StoreService struct {
	orders        order.Service
	organizations organization.Service
}

// NewStoreService returns the service over orders, which reads the
// current organization from organizations.
func NewStoreService(orders order.Service, organizations organization.Service) *StoreService {
	return &StoreService{orders: orders, organizations: organizations}
}

// Orders lists the orders placed on the current organization's
// products, the latest first: none for this PC only.
func (s *StoreService) Orders(ctx context.Context) ([]order.Order, error) {
	current, err := s.organizations.Current(ctx)
	if err != nil {
		return nil, err
	}
	return s.orders.Received(ctx, current)
}

// Order answers one order with the steps it went through and, once
// delivered, its result.
func (s *StoreService) Order(ctx context.Context, id string) (order.Order, error) {
	return s.orders.Order(ctx, participant.OwnerID, id)
}

// PlaceOrder places an order of the owner's on a published product.
func (s *StoreService) PlaceOrder(ctx context.Context, productID string, draft order.Draft) (order.Order, error) {
	return s.orders.Place(ctx, participant.OwnerID, productID, draft)
}
