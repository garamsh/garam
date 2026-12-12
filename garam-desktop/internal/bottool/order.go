package bottool

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/order"
)

var orderTools = [...]Tool{
	{
		Name: PlaceOrder,
		Description: "Order from a published product of the Store (list_products says which are published). " +
			"The order becomes an item at the product's first process, whose owner is woken for it, and runs " +
			"along the product's processes; read_order shows how far it went and, once done, the result. " +
			itemLimits,
		Schema: json.RawMessage(`{"type":"object","properties":{` +
			`"product":{"type":"string","description":"The product's id, from list_products"},` +
			`"title":{"type":"string","description":"What the order is called"},` +
			`"request":{"type":"string","description":"What you ask the product to make"}},` +
			`"required":["product","title","request"],"additionalProperties":false}`),
	},
	{
		Name:        ListOrders,
		Description: "List the orders you placed, the latest first, with each one's state: open, delivered or withdrawn.",
		Schema:      json.RawMessage(`{"type":"object","additionalProperties":false}`),
	},
	{
		Name: ReadOrder,
		Description: "Read an order you placed: its request, the processes it went through and, once delivered, " +
			"its result. Another's order is none.",
		Schema: json.RawMessage(`{"type":"object","properties":{` +
			`"id":{"type":"string","description":"The order's id, from list_orders or place_order"}},` +
			`"required":["id"],"additionalProperties":false}`),
	},
}

// ordered is one order as a bot reads it; the request and the result
// are left out of a list.
type ordered struct {
	ID       string    `json:"id"`
	Product  string    `json:"product"`
	Title    string    `json:"title"`
	State    string    `json:"state"`
	PlacedAt time.Time `json:"placedAt"`
}

func orderedOf(o order.Order) ordered {
	return ordered{ID: o.ID, Product: o.Product, Title: o.Title, State: string(o.State), PlacedAt: o.PlacedAt}
}

type placeOrderArguments struct {
	Product string `json:"product"`
	Title   string `json:"title"`
	Request string `json:"request"`
}

func (s *service) placeOrder(ctx context.Context, c Call) (any, error) {
	var a placeOrderArguments
	if err := arguments(c, &a); err != nil {
		return nil, err
	}
	o, err := s.orders.Place(ctx, c.Bot, a.Product, order.Draft{Title: a.Title, Request: a.Request})
	if err != nil {
		return nil, fmt.Errorf("place the order: %w", err)
	}
	return orderedOf(o), nil
}

func (s *service) listOrders(ctx context.Context, c Call) (any, error) {
	if err := arguments(c, &struct{}{}); err != nil {
		return nil, err
	}
	all, err := s.orders.Orders(ctx, c.Bot)
	if err != nil {
		return nil, err
	}
	orders := []ordered{}
	for _, o := range all {
		orders = append(orders, orderedOf(o))
	}
	return map[string][]ordered{"orders": orders}, nil
}

func (s *service) readOrder(ctx context.Context, c Call) (any, error) {
	var a idArguments
	if err := arguments(c, &a); err != nil {
		return nil, err
	}
	return s.orders.Order(ctx, c.Bot, a.ID)
}
