package app

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/account"
)

// Shop is the Store and the products of an organization as the
// platform keeps them (ADR-0266, ADR-0267): the signed-in account
// reads and writes them as the person.
type Shop interface {
	StoreProducts(ctx context.Context, query, kind string) ([]account.StoreProduct, error)
	StoreProduct(ctx context.Context, id string) (account.StoreProduct, error)
	StoreCover(ctx context.Context, id string) (string, error)
	PlaceOrder(ctx context.Context, product string, draft account.OrderDraft) (account.Order, error)
	OrderingNames(ctx context.Context) ([]account.OrderingName, error)
	MyOrders(ctx context.Context) ([]account.Order, error)
	MyOrder(ctx context.Context, id string) (account.OrderDetail, error)
	SayToMaker(ctx context.Context, id, body string) error
	AskChanges(ctx context.Context, id, body string) error
	Withdraw(ctx context.Context, id string) error
	MyOrderFile(ctx context.Context, order, file string) (account.FileContent, error)

	OrgProducts(ctx context.Context, org string) ([]account.MakerProduct, error)
	ProductBoard(ctx context.Context, org, product string) (account.Board, error)
	ReceivedOrders(ctx context.Context, org, product string) ([]account.Order, error)
	ReceivedOrder(ctx context.Context, org, id string) (account.OrderDetail, error)
	SayToOrderer(ctx context.Context, org, id, body string) error
	FinishItem(ctx context.Context, org, item string) error
	Promote(ctx context.Context, org, product string, p account.Promotion) (account.MakerProduct, error)
	Publish(ctx context.Context, org, product string, shown bool) (account.MakerProduct, error)
	ReceivedOrderFile(ctx context.Context, org, order, file string) (account.FileContent, error)
	AddOrderResult(ctx context.Context, org, order string, f account.FileUpload) (account.OrderFile, error)
	RemoveOrderResult(ctx context.Context, org, order, file string) error
}

var _ Shop = (*account.Client)(nil)

// ShopService is the Store as a person uses it: the shop window, a
// product, an order in a name of the person's choosing, and the
// person's own orders with their conversation (mockup 9).
type ShopService struct{ shop Shop }

// NewShopService returns the service over shop.
func NewShopService(shop Shop) *ShopService { return &ShopService{shop: shop} }

// Products lists the published products, narrowed by query and by
// kind where one is named.
func (s *ShopService) Products(ctx context.Context, query, kind string) ([]account.StoreProduct, error) {
	return s.shop.StoreProducts(ctx, query, kind)
}

// Product answers one published product with its introduction.
func (s *ShopService) Product(ctx context.Context, id string) (account.StoreProduct, error) {
	return s.shop.StoreProduct(ctx, id)
}

// Cover answers a product's cover as a data: URL, empty for none.
func (s *ShopService) Cover(ctx context.Context, id string) (string, error) {
	return s.shop.StoreCover(ctx, id)
}

// Names answers the names an order may be placed in besides the
// person's own.
func (s *ShopService) Names(ctx context.Context) ([]account.OrderingName, error) {
	return s.shop.OrderingNames(ctx)
}

// Place places an order for a product in the name the draft gives.
func (s *ShopService) Place(ctx context.Context, product string, draft account.OrderDraft) (account.Order, error) {
	return s.shop.PlaceOrder(ctx, product, draft)
}

// Orders lists the person's orders, the newest first.
func (s *ShopService) Orders(ctx context.Context) ([]account.Order, error) {
	return s.shop.MyOrders(ctx)
}

// Order answers one of the person's orders with its steps and its
// conversation.
func (s *ShopService) Order(ctx context.Context, id string) (account.OrderDetail, error) {
	return s.shop.MyOrder(ctx, id)
}

// Say writes to the maker of an order.
func (s *ShopService) Say(ctx context.Context, id, body string) error {
	return s.shop.SayToMaker(ctx, id, body)
}

// AskChanges asks the maker of a delivered order for changes.
func (s *ShopService) AskChanges(ctx context.Context, id, body string) error {
	return s.shop.AskChanges(ctx, id, body)
}

// Withdraw withdraws an open order.
func (s *ShopService) Withdraw(ctx context.Context, id string) error {
	return s.shop.Withdraw(ctx, id)
}

// File reads a document the person attached to an order or a file the
// maker handed over.
func (s *ShopService) File(ctx context.Context, order, file string) (account.FileContent, error) {
	return s.shop.MyOrderFile(ctx, order, file)
}

// MakerService is an organization's products as its members work on
// them: the work board, the orders received and what the Store shows
// (ADR-0266).
type MakerService struct{ shop Shop }

// NewMakerService returns the service over shop.
func NewMakerService(shop Shop) *MakerService { return &MakerService{shop: shop} }

// Products lists the organization's products.
func (s *MakerService) Products(ctx context.Context, org string) ([]account.MakerProduct, error) {
	return s.shop.OrgProducts(ctx, org)
}

// Board answers one product with its processes and items.
func (s *MakerService) Board(ctx context.Context, org, product string) (account.Board, error) {
	return s.shop.ProductBoard(ctx, org, product)
}

// Finish finishes an item of a product.
func (s *MakerService) Finish(ctx context.Context, org, item string) error {
	return s.shop.FinishItem(ctx, org, item)
}

// Orders lists the orders a product received.
func (s *MakerService) Orders(ctx context.Context, org, product string) ([]account.Order, error) {
	return s.shop.ReceivedOrders(ctx, org, product)
}

// Order answers one received order with its steps and conversation.
func (s *MakerService) Order(ctx context.Context, org, id string) (account.OrderDetail, error) {
	return s.shop.ReceivedOrder(ctx, org, id)
}

// Say writes to the orderer of a received order.
func (s *MakerService) Say(ctx context.Context, org, id, body string) error {
	return s.shop.SayToOrderer(ctx, org, id, body)
}

// Promote changes what the Store shows of a product.
func (s *MakerService) Promote(ctx context.Context, org, product string, p account.Promotion) (account.MakerProduct, error) {
	return s.shop.Promote(ctx, org, product, p)
}

// Publish shows the product in the Store, or takes it out.
func (s *MakerService) Publish(ctx context.Context, org, product string, shown bool) (account.MakerProduct, error) {
	return s.shop.Publish(ctx, org, product, shown)
}

// File reads a document the orderer attached to an order the
// organization received, or a result file it handed over.
func (s *MakerService) File(ctx context.Context, org, order, file string) (account.FileContent, error) {
	return s.shop.ReceivedOrderFile(ctx, org, order, file)
}

// AddResult hands a file over with the result of a received order.
func (s *MakerService) AddResult(ctx context.Context, org, order string, f account.FileUpload) (account.OrderFile, error) {
	return s.shop.AddOrderResult(ctx, org, order, f)
}

// RemoveResult takes a result file back from a received order.
func (s *MakerService) RemoveResult(ctx context.Context, org, order, file string) error {
	return s.shop.RemoveOrderResult(ctx, org, order, file)
}
