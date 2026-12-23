package account

import (
	"bytes"
	"context"
	"net/http"
	"time"

	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// Promotion is what the Store shows of a product: its title, short
// intro and introduction. The cover is left as it is.
type Promotion struct {
	Title        string `json:"title"`
	Summary      string `json:"summary"`
	Introduction string `json:"introduction"`
	HasImage     bool   `json:"hasImage"`
	// Kind is code, docs, design, ops or other; DurationHours how long it
	// usually takes, 0 for none stated (ADR-0275).
	Kind          string `json:"kind"`
	DurationHours int    `json:"durationHours"`
}

// MakerProduct is a product of an organization (ADR-0266).
type MakerProduct struct {
	ID string `json:"id"`
	// Org is the organization's identifier.
	Org       string    `json:"org"`
	Name      string    `json:"name"`
	Manager   string    `json:"manager"`
	Promotion Promotion `json:"promotion"`
	// Published is whether the Store shows it.
	Published bool      `json:"published"`
	Processes int       `json:"processes"`
	OpenItems int       `json:"openItems"`
	CreatedAt time.Time `json:"createdAt"`
}

// Process is a step of a product's work, with the processes that may
// follow it.
type Process struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	Owner string   `json:"owner"`
	Next  []string `json:"next"`
}

// Item is a piece of a product's work, at one process.
type Item struct {
	ID      string `json:"id"`
	Process string `json:"process"`
	Title   string `json:"title"`
	Content string `json:"content"`
	// State is open, waiting or done.
	State     string    `json:"state"`
	ChangedAt time.Time `json:"changedAt"`
}

// Board is a product with its processes and its items.
type Board struct {
	Product   MakerProduct `json:"product"`
	Processes []Process    `json:"processes"`
	Items     []Item       `json:"items"`
}

func makerProduct(p platformsdk.Product) MakerProduct {
	return MakerProduct{
		ID: p.Id, Org: p.Org, Name: p.Name, Manager: p.Manager, Published: p.Published,
		Processes: p.Processes, OpenItems: p.OpenItems, CreatedAt: p.CreatedAt,
		Promotion: Promotion{
			Title: p.Promotion.Title, Summary: p.Promotion.Summary,
			Introduction: p.Promotion.Introduction, HasImage: p.Promotion.HasImage,
			Kind: string(p.Promotion.Kind), DurationHours: p.Promotion.DurationHours,
		},
	}
}

// OrgProducts lists the organization's products.
func (c *Client) OrgProducts(ctx context.Context, org string) ([]MakerProduct, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	resp, err := api.ListProductsWithResponse(ctx, org)
	if err != nil {
		return nil, errorx.Wrap(err, "list the organization's products", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return nil, refusal(resp.HTTPResponse, resp.Body)
	}
	out := make([]MakerProduct, 0, len(resp.JSON200.Products))
	for _, p := range resp.JSON200.Products {
		out = append(out, makerProduct(p))
	}
	return out, nil
}

// ProductBoard reads one product with its processes and items.
func (c *Client) ProductBoard(ctx context.Context, org, product string) (Board, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return Board{}, err
	}
	resp, err := api.GetProductBoardWithResponse(ctx, org, product)
	if err != nil {
		return Board{}, errorx.Wrap(err, "read the product's board", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return Board{}, refusal(resp.HTTPResponse, resp.Body)
	}
	board := Board{
		Product:   makerProduct(resp.JSON200.Product),
		Processes: make([]Process, 0, len(resp.JSON200.Processes)),
		Items:     make([]Item, 0, len(resp.JSON200.Items)),
	}
	for _, p := range resp.JSON200.Processes {
		board.Processes = append(board.Processes, Process{ID: p.Id, Name: p.Name, Owner: p.Owner, Next: append([]string{}, p.Next...)})
	}
	for _, i := range resp.JSON200.Items {
		board.Items = append(board.Items, Item{
			ID: i.Id, Process: i.Process, Title: i.Title, Content: i.Content, State: string(i.State), ChangedAt: i.ChangedAt,
		})
	}
	return board, nil
}

// ReceivedOrders lists the orders placed on one product of the
// organization, the newest first.
func (c *Client) ReceivedOrders(ctx context.Context, org, product string) ([]Order, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	resp, err := api.ListReceivedOrdersWithResponse(ctx, org, product)
	if err != nil {
		return nil, errorx.Wrap(err, "list the orders the product received", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return nil, refusal(resp.HTTPResponse, resp.Body)
	}
	return orders(resp.JSON200.Orders), nil
}

// ReceivedOrder reads one order the organization received with its
// steps and its conversation.
func (c *Client) ReceivedOrder(ctx context.Context, org, id string) (OrderDetail, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return OrderDetail{}, err
	}
	resp, err := api.GetReceivedOrderWithResponse(ctx, org, id)
	if err != nil {
		return OrderDetail{}, errorx.Wrap(err, "read the received order", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return OrderDetail{}, refusal(resp.HTTPResponse, resp.Body)
	}
	return orderDetail(*resp.JSON200), nil
}

// SayToOrderer writes to the orderer of an order the organization
// received.
func (c *Client) SayToOrderer(ctx context.Context, org, id, body string) error {
	ctx, cancel := c.bounded(ctx)
	defer cancel()
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.SayToOrdererWithResponse(ctx, org, id, platformsdk.OrderMessageDraft{Body: body})
	if err != nil {
		return errorx.Wrap(err, "write to the orderer", errorx.KindUnavailable)
	}
	if resp.JSON201 == nil {
		return refusal(resp.HTTPResponse, resp.Body)
	}
	return nil
}

// FinishItem finishes an item of a product's board.
func (c *Client) FinishItem(ctx context.Context, org, item string) error {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.FinishProductItemWithResponse(ctx, org, item)
	if err != nil {
		return errorx.Wrap(err, "finish the item", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return refusal(resp.HTTPResponse, resp.Body)
	}
	return nil
}

// Promote changes what the Store shows of a product; the cover stays
// as it is.
func (c *Client) Promote(ctx context.Context, org, product string, p Promotion) (MakerProduct, error) {
	ctx, cancel := c.bounded(ctx)
	defer cancel()
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return MakerProduct{}, err
	}
	body := platformsdk.ProductPromotion{
		Title: p.Title, Summary: p.Summary, Introduction: p.Introduction, DurationHours: &p.DurationHours,
	}
	if p.Kind != "" {
		kind := platformsdk.ProductKind(p.Kind)
		body.Kind = &kind
	}
	resp, err := api.PromoteProductWithResponse(ctx, org, product, body)
	if err != nil {
		return MakerProduct{}, errorx.Wrap(err, "change what the Store shows", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return MakerProduct{}, refusal(resp.HTTPResponse, resp.Body)
	}
	return makerProduct(*resp.JSON200), nil
}

// Publish shows the product in the Store, or takes it out.
func (c *Client) Publish(ctx context.Context, org, product string, shown bool) (MakerProduct, error) {
	ctx, cancel := c.bounded(ctx)
	defer cancel()
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return MakerProduct{}, err
	}
	resp, err := api.PublishProductWithResponse(ctx, org, product, platformsdk.ProductPublication{Published: shown})
	if err != nil {
		return MakerProduct{}, errorx.Wrap(err, "show the product in the Store", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return MakerProduct{}, refusal(resp.HTTPResponse, resp.Body)
	}
	return makerProduct(*resp.JSON200), nil
}

// ReceivedOrderFile reads a file of an order the organization
// received: a document the orderer attached or a result it handed over.
func (c *Client) ReceivedOrderFile(ctx context.Context, org, order, file string) (FileContent, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return FileContent{}, err
	}
	resp, err := api.GetReceivedOrderFileWithResponse(ctx, org, order, file)
	if err != nil {
		return FileContent{}, errorx.Wrap(err, "read the received order's file", errorx.KindUnavailable)
	}
	return content(resp.HTTPResponse, resp.Body)
}

// AddOrderResult hands a file over with the result of an order the
// organization received.
func (c *Client) AddOrderResult(ctx context.Context, org, order string, f FileUpload) (OrderFile, error) {
	ctx, cancel := c.uploading(ctx)
	defer cancel()
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return OrderFile{}, err
	}
	resp, err := api.AddOrderResultWithBodyWithResponse(ctx, org, order, &platformsdk.AddOrderResultParams{Name: f.Name},
		"application/octet-stream", bytes.NewReader(f.Data))
	if err != nil {
		return OrderFile{}, errorx.Wrap(err, "hand the file over", errorx.KindUnavailable)
	}
	if resp.JSON201 == nil {
		return OrderFile{}, refusal(resp.HTTPResponse, resp.Body)
	}
	return orderFile(*resp.JSON201), nil
}

// RemoveOrderResult takes a result file back from an order.
func (c *Client) RemoveOrderResult(ctx context.Context, org, order, file string) error {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.RemoveOrderResultWithResponse(ctx, org, order, file)
	if err != nil {
		return errorx.Wrap(err, "take the file back", errorx.KindUnavailable)
	}
	if resp.StatusCode() != http.StatusNoContent {
		return refusal(resp.HTTPResponse, resp.Body)
	}
	return nil
}
