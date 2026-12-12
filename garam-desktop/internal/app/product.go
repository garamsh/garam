package app

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/order"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/product"
)

// ProductService is the hub's products as the owner changes them: what
// the page does is the owner's, with no task in hand.
type ProductService struct {
	products product.Service
	orders   order.Service
}

// NewProductService returns the service over products, which keeps the
// deliveries of orders on a product before it is removed.
func NewProductService(products product.Service, orders order.Service) *ProductService {
	return &ProductService{products: products, orders: orders}
}

// ProductDetail is a product with its processes, in the order they
// were added.
type ProductDetail struct {
	product.Product
	Processes []product.Process `json:"processes"`
}

// ItemDetail is an item with its moves, the first first.
type ItemDetail struct {
	product.Item
	Moves []product.Move `json:"moves"`
}

// Products lists the current organization's products, ordered by name:
// none while the app works for this PC only.
func (s *ProductService) Products(ctx context.Context) ([]product.Product, error) {
	return s.products.Products(ctx)
}

// Product answers one product with its processes.
func (s *ProductService) Product(ctx context.Context, id string) (ProductDetail, error) {
	p, processes, err := s.products.Product(ctx, id)
	if err != nil {
		return ProductDetail{}, err
	}
	return ProductDetail{Product: p, Processes: processes}, nil
}

// CreateProduct keeps a new product.
func (s *ProductService) CreateProduct(ctx context.Context, draft product.ProductDraft) (product.Product, error) {
	return s.products.CreateProduct(ctx, participant.OwnerID, draft)
}

// ChangeProduct makes the product what the owner wrote.
func (s *ProductService) ChangeProduct(
	ctx context.Context, id string, draft product.ProductDraft,
) (product.Product, error) {
	return s.products.ChangeProduct(ctx, participant.OwnerID, id, draft)
}

// SetPromotion keeps what the Store shows of the product: its title,
// short intro, introduction and cover image.
func (s *ProductService) SetPromotion(
	ctx context.Context, id string, promotion product.Promotion,
) (product.Product, error) {
	return s.products.SetPromotion(ctx, participant.OwnerID, id, promotion)
}

// Publish has the Store show the product.
func (s *ProductService) Publish(ctx context.Context, id string) (product.Product, error) {
	return s.products.Publish(ctx, participant.OwnerID, id)
}

// Unpublish has the Store stop showing the product.
func (s *ProductService) Unpublish(ctx context.Context, id string) (product.Product, error) {
	return s.products.Unpublish(ctx, participant.OwnerID, id)
}

// RemoveProduct forgets the product with its processes and items.
func (s *ProductService) RemoveProduct(ctx context.Context, id string) error {
	// An order whose item is done keeps its result, which the removal
	// takes with the item unless it was kept first (ADR-0236).
	if err := s.orders.Settle(ctx, id); err != nil {
		return err
	}
	return s.products.RemoveProduct(ctx, participant.OwnerID, id)
}

// AddProcess keeps a new process of the product.
func (s *ProductService) AddProcess(
	ctx context.Context, productID string, draft product.ProcessDraft,
) (product.Process, error) {
	return s.products.AddProcess(ctx, participant.OwnerID, productID, draft)
}

// ChangeProcess makes the process what the owner wrote.
func (s *ProductService) ChangeProcess(
	ctx context.Context, id string, draft product.ProcessDraft,
) (product.Process, error) {
	return s.products.ChangeProcess(ctx, participant.OwnerID, id, draft)
}

// RemoveProcess forgets a process that holds no item and is no
// process's next.
func (s *ProductService) RemoveProcess(ctx context.Context, id string) error {
	return s.products.RemoveProcess(ctx, participant.OwnerID, id)
}

// Items lists the items the filter picks, in the order they were made.
func (s *ProductService) Items(ctx context.Context, filter product.Filter) ([]product.Item, error) {
	return s.products.Items(ctx, filter)
}

// Item answers one item with its moves.
func (s *ProductService) Item(ctx context.Context, id string) (ItemDetail, error) {
	i, moves, err := s.products.Item(ctx, id)
	if err != nil {
		return ItemDetail{}, err
	}
	return ItemDetail{Item: i, Moves: moves}, nil
}

// CreateItem keeps a new item in the process the draft names.
func (s *ProductService) CreateItem(ctx context.Context, draft product.ItemDraft) (product.Item, error) {
	return s.products.CreateItem(ctx, participant.OwnerID, "", draft)
}

// ChangeItem makes the item's title and content what the owner wrote.
func (s *ProductService) ChangeItem(ctx context.Context, id string, draft product.ItemDraft) (product.Item, error) {
	return s.products.ChangeItem(ctx, participant.OwnerID, id, draft)
}

// HandOn hands the item on to one next process, or splits it into a
// sub-item in each of several.
func (s *ProductService) HandOn(ctx context.Context, item string, next []string) (product.Item, error) {
	return s.products.HandOn(ctx, participant.OwnerID, "", item, next)
}

// FinishItem makes an item at a final process done.
func (s *ProductService) FinishItem(ctx context.Context, id string) (product.Item, error) {
	return s.products.Finish(ctx, participant.OwnerID, "", id)
}
