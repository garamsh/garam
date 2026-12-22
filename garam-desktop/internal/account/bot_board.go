package account

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// Acting answers the organization a bot acts in and its slug there.
// registeredbot.Service is it.
type Acting interface {
	Acting(ctx context.Context, bot string) (registeredbot.Acting, error)
}

// BotBoard is the bottool.Board over the platform: each call presents
// the registered bot's delegated token for the action its route needs,
// so the platform decides what that bot may do, under the organization's
// policy (ADR-0275, garam-server ADR-0374).
type BotBoard struct {
	Client *Client
	Acting Acting
}

var _ bottool.Board = BotBoard{}

// as answers the platform as bot, with the organization it acts in and
// the GRN it holds there.
func (b BotBoard) as(ctx context.Context, bot string, scope ...string) (*platformsdk.ClientWithResponses, registeredbot.Acting, string, error) {
	a, err := b.Acting.Acting(ctx, bot)
	if err != nil {
		return nil, a, "", err
	}
	api, err := RegisteredBots{Client: b.Client}.bot(ctx, a.Organization, a.Slug, scope...)
	if err != nil {
		return nil, a, "", err
	}
	return api, a, RegisteredBotGRN(a.Organization, a.Slug), nil
}

func boardProduct(p platformsdk.Product) bottool.Product {
	return bottool.Product{ID: p.Id, Name: p.Name, Manager: p.Manager, Organization: p.Org, Published: p.Published}
}

func boardItem(i platformsdk.ProductItem) bottool.Item {
	out := bottool.Item{
		ID: i.Id, Product: i.Product, Process: i.Process, Title: i.Title, Content: i.Content,
		State: string(i.State), SubItems: i.SubItems, ChangedAt: i.ChangedAt,
	}
	if i.Parent != nil {
		out.Parent = *i.Parent
	}
	return out
}

func boardOrder(o platformsdk.Order) bottool.Order {
	out := bottool.Order{
		ID: o.Id, ProductName: o.ProductName, Maker: o.Maker, Title: o.Title, Request: o.Request, State: string(o.State),
		Turn: string(o.Turn), Result: o.Result, PlacedAt: o.PlacedAt,
	}
	if o.Product != nil {
		out.Product = *o.Product
	}
	return out
}

// Products implements bottool.Board.
func (b BotBoard) Products(ctx context.Context, bot string) ([]bottool.Product, error) {
	api, a, _, err := b.as(ctx, bot, actionProductRead)
	if err != nil {
		return nil, err
	}
	resp, err := api.ListProductsWithResponse(ctx, a.Organization)
	if err != nil {
		return nil, errorx.Wrap(err, "list the organization's products", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return nil, refusal(resp.HTTPResponse, resp.Body)
	}
	out := make([]bottool.Product, 0, len(resp.JSON200.Products))
	for _, p := range resp.JSON200.Products {
		out = append(out, boardProduct(p))
	}
	return out, nil
}

// Product implements bottool.Board.
func (b BotBoard) Product(ctx context.Context, bot, id string) (bottool.ProductBoard, error) {
	api, a, self, err := b.as(ctx, bot, actionProductRead)
	if err != nil {
		return bottool.ProductBoard{}, err
	}
	resp, err := api.GetProductBoardWithResponse(ctx, a.Organization, id)
	if err != nil {
		return bottool.ProductBoard{}, errorx.Wrap(err, "read the product's board", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return bottool.ProductBoard{}, refusal(resp.HTTPResponse, resp.Body)
	}
	board := bottool.ProductBoard{Product: boardProduct(resp.JSON200.Product)}
	for _, p := range resp.JSON200.Processes {
		board.Processes = append(board.Processes, bottool.Process{
			ID: p.Id, Name: p.Name, Owner: p.Owner, Mine: p.Owner == self, Next: append([]string{}, p.Next...),
		})
	}
	for _, i := range resp.JSON200.Items {
		board.Items = append(board.Items, boardItem(i))
	}
	return board, nil
}

// reasonInsufficientScope is the reason garam answers a 403 with where
// the delegated token's scope lacks the action the route checks.
const reasonInsufficientScope = "insufficient_scope"

// work calls a route that works an item with a token for iam:product.work
// alone. Where the item is not one the bot is a party of, garam asks the
// token for iam:product.manage as well, which an organization's policy
// may give the bot: only when garam answers insufficient_scope is the
// call made again, once, with a token for both actions (garam-server
// ADR-0374 decision 8). call answers whether the answer was the one
// expected, and the response it read.
func (b BotBoard) work(ctx context.Context, bot string, call func(api *platformsdk.ClientWithResponses, org string) (ok bool, resp *http.Response, body []byte, err error)) error {
	for _, scope := range [][]string{{actionProductWork}, {actionProductWork, actionProductManage}} {
		api, a, _, err := b.as(ctx, bot, scope...)
		if err != nil {
			return err
		}
		ok, resp, body, err := call(api, a.Organization)
		switch {
		case err != nil:
			return err
		case ok:
			return nil
		case len(scope) == 1 && scopeTooShort(resp, body):
			continue
		}
		return refusal(resp, body)
	}
	return nil
}

// scopeTooShort says garam refused the call for the token's scope.
func scopeTooShort(resp *http.Response, body []byte) bool {
	var e platformsdk.Error
	return resp != nil && resp.StatusCode == http.StatusForbidden &&
		json.Unmarshal(body, &e) == nil && e.Reason != nil && *e.Reason == reasonInsufficientScope
}

// AddItem implements bottool.Board.
func (b BotBoard) AddItem(ctx context.Context, bot string, d bottool.ItemDraft) (bottool.Item, error) {
	var out bottool.Item
	err := b.work(ctx, bot, func(api *platformsdk.ClientWithResponses, org string) (bool, *http.Response, []byte, error) {
		resp, err := api.AddProductItemWithResponse(ctx, org,
			platformsdk.ProductItemDraft{Process: d.Process, Title: d.Title, Content: &d.Content})
		if err != nil {
			return false, nil, nil, errorx.Wrap(err, "add the item", errorx.KindUnavailable)
		}
		if resp.JSON201 != nil {
			out = boardItem(*resp.JSON201)
		}
		return resp.JSON201 != nil, resp.HTTPResponse, resp.Body, nil
	})
	return out, err
}

// ChangeItem implements bottool.Board.
func (b BotBoard) ChangeItem(ctx context.Context, bot, id, title, content string) (bottool.Item, error) {
	var out bottool.Item
	err := b.work(ctx, bot, func(api *platformsdk.ClientWithResponses, org string) (bool, *http.Response, []byte, error) {
		resp, err := api.ChangeProductItemWithResponse(ctx, org, id,
			platformsdk.ProductItemText{Title: title, Content: &content})
		if err != nil {
			return false, nil, nil, errorx.Wrap(err, "change the item", errorx.KindUnavailable)
		}
		if resp.JSON200 != nil {
			out = boardItem(*resp.JSON200)
		}
		return resp.JSON200 != nil, resp.HTTPResponse, resp.Body, nil
	})
	return out, err
}

// HandOn implements bottool.Board.
func (b BotBoard) HandOn(ctx context.Context, bot, id string, next []string) (bottool.Item, error) {
	var out bottool.Item
	err := b.work(ctx, bot, func(api *platformsdk.ClientWithResponses, org string) (bool, *http.Response, []byte, error) {
		resp, err := api.HandOnProductItemWithResponse(ctx, org, id, platformsdk.ProductHandOn{Next: next})
		if err != nil {
			return false, nil, nil, errorx.Wrap(err, "hand the item on", errorx.KindUnavailable)
		}
		if resp.JSON200 != nil {
			out = boardItem(*resp.JSON200)
		}
		return resp.JSON200 != nil, resp.HTTPResponse, resp.Body, nil
	})
	return out, err
}

// Finish implements bottool.Board.
func (b BotBoard) Finish(ctx context.Context, bot, id string) (bottool.Item, error) {
	var out bottool.Item
	err := b.work(ctx, bot, func(api *platformsdk.ClientWithResponses, org string) (bool, *http.Response, []byte, error) {
		resp, err := api.FinishProductItemWithResponse(ctx, org, id)
		if err != nil {
			return false, nil, nil, errorx.Wrap(err, "finish the item", errorx.KindUnavailable)
		}
		if resp.JSON200 != nil {
			out = boardItem(*resp.JSON200)
		}
		return resp.JSON200 != nil, resp.HTTPResponse, resp.Body, nil
	})
	return out, err
}

// Place implements bottool.Board.
func (b BotBoard) Place(ctx context.Context, bot, product string, d bottool.OrderDraft) (bottool.Order, error) {
	api, _, _, err := b.as(ctx, bot, actionProductOrder)
	if err != nil {
		return bottool.Order{}, err
	}
	resp, err := api.PlaceOrderWithResponse(ctx, product,
		platformsdk.OrderDraft{Title: d.Title, Request: &d.Request, For: platformsdk.OrderDraftFor("me")})
	if err != nil {
		return bottool.Order{}, errorx.Wrap(err, "place the order", errorx.KindUnavailable)
	}
	if resp.JSON201 == nil {
		return bottool.Order{}, refusal(resp.HTTPResponse, resp.Body)
	}
	return boardOrder(*resp.JSON201), nil
}

// Orders implements bottool.Board.
func (b BotBoard) Orders(ctx context.Context, bot string) ([]bottool.Order, error) {
	api, _, _, err := b.as(ctx, bot, actionProductOrder)
	if err != nil {
		return nil, err
	}
	resp, err := api.ListMyOrdersWithResponse(ctx)
	if err != nil {
		return nil, errorx.Wrap(err, "list the bot's orders", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return nil, refusal(resp.HTTPResponse, resp.Body)
	}
	out := make([]bottool.Order, 0, len(resp.JSON200.Orders))
	for _, o := range resp.JSON200.Orders {
		out = append(out, boardOrder(o))
	}
	return out, nil
}

// Order implements bottool.Board.
func (b BotBoard) Order(ctx context.Context, bot, id string) (bottool.OrderDetail, error) {
	api, _, _, err := b.as(ctx, bot, actionProductOrder)
	if err != nil {
		return bottool.OrderDetail{}, err
	}
	resp, err := api.GetMyOrderWithResponse(ctx, id)
	if err != nil {
		return bottool.OrderDetail{}, errorx.Wrap(err, "read the order", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return bottool.OrderDetail{}, refusal(resp.HTTPResponse, resp.Body)
	}
	out := bottool.OrderDetail{Order: boardOrder(resp.JSON200.Order)}
	for _, s := range resp.JSON200.Steps {
		out.Steps = append(out.Steps, bottool.OrderStep{Process: s.Process, At: s.At})
	}
	return out, nil
}

// Board is the bottool.Board of the bots that act through p's client,
// each as itself.
func (p RegisteredBots) Board(acting Acting) bottool.Board {
	return BotBoard{Client: p.Client, Acting: acting}
}
