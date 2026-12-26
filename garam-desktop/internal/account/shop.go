package account

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"time"

	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// StoreProduct is a product the Store shows (ADR-0267).
type StoreProduct struct {
	ID string `json:"id"`
	// Org is the maker organization's identifier, OrgName what it is called.
	Org     string `json:"org"`
	OrgName string `json:"orgName"`
	Name    string `json:"name"`
	Title   string `json:"title"`
	Summary string `json:"summary"`
	// Introduction is left empty by the listing.
	Introduction string `json:"introduction"`
	HasImage     bool   `json:"hasImage"`
	// Kind is code, docs, design, ops or other; DurationHours how long it
	// usually takes, 0 where its maker states none (ADR-0275).
	Kind          string `json:"kind"`
	DurationHours int    `json:"durationHours"`
	// Chain is how it is made, left out by the listing; Maker what the
	// Store says of the organization, absent from the listing as well.
	Chain     []ChainLink  `json:"chain"`
	Maker     *MakerCounts `json:"maker"`
	CreatedAt time.Time    `json:"createdAt"`
}

// ChainLink is a process of how a product is made, with those that may
// follow it.
type ChainLink struct {
	ID   string   `json:"id"`
	Name string   `json:"name"`
	Next []string `json:"next"`
}

// MakerCounts is what the Store says of the organization that makes a
// product.
type MakerCounts struct {
	Products int `json:"products"`
	People   int `json:"people"`
	Bots     int `json:"bots"`
}

// OrderFile is a document an orderer attached or a file the maker
// handed over; its bytes are read apart.
type OrderFile struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	MediaType string    `json:"mediaType"`
	Size      int       `json:"size"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"createdAt"`
}

// FileUpload is a file the person chose: its name and its bytes.
type FileUpload struct {
	Name string `json:"name"`
	Data []byte `json:"data"`
}

// FileContent is a file read: its media type and its bytes.
type FileContent struct {
	MediaType string `json:"mediaType"`
	Data      []byte `json:"data"`
}

// Order is an order of a product, as the orderer and the maker both
// read it.
type Order struct {
	ID string `json:"id"`
	// Product is the product ordered, empty once its maker removed it.
	Product     string `json:"product"`
	ProductName string `json:"productName"`
	// Maker is the maker organization's identifier.
	Maker    string `json:"maker"`
	PlacedBy string `json:"placedBy"`
	// For is me, organization or bot; ForSubject the GRN it is placed in
	// the name of.
	For        string `json:"for"`
	ForSubject string `json:"forSubject"`
	Title      string `json:"title"`
	Request    string `json:"request"`
	// State is open, delivered or withdrawn.
	State  string `json:"state"`
	Result string `json:"result"`
	// Turn is whose move it waits for: orderer, maker or none (ADR-0275).
	Turn        string     `json:"turn"`
	PlacedAt    time.Time  `json:"placedAt"`
	DeliveredAt *time.Time `json:"deliveredAt"`
}

// OrderStep is a process an order's work went through.
type OrderStep struct {
	Process string    `json:"process"`
	At      time.Time `json:"at"`
}

// OrderMessage is one message of an order's conversation.
type OrderMessage struct {
	ID     string `json:"id"`
	Author string `json:"author"`
	// Side is orderer or maker; Kind is message or change.
	Side string    `json:"side"`
	Kind string    `json:"kind"`
	Body string    `json:"body"`
	At   time.Time `json:"at"`
}

// OrderDetail is an order with its steps and its conversation.
type OrderDetail struct {
	Order    Order          `json:"order"`
	Steps    []OrderStep    `json:"steps"`
	Messages []OrderMessage `json:"messages"`
	Files    []OrderFile    `json:"files"`
}

// OrderDraft is what the orderer writes: a title, what is needed and
// in whose name (me, organization or bot, with the subject of the
// last two).
type OrderDraft struct {
	Title   string `json:"title"`
	Request string `json:"request"`
	For     string `json:"for"`
	Subject string `json:"subject"`
	// Files are the documents attached to the order.
	Files []FileUpload `json:"files"`
}

// OrderingName is a name an order may be placed in besides the
// person's own.
type OrderingName struct {
	// Kind is organization or bot.
	Kind string `json:"kind"`
	// Subject is the organization's identifier or the bot's GRN.
	Subject string `json:"subject"`
	Name    string `json:"name"`
}

func order(o platformsdk.Order) Order {
	out := Order{
		ID: o.Id, ProductName: o.ProductName, Maker: o.Maker, PlacedBy: o.PlacedBy,
		For: string(o.For), ForSubject: o.ForSubject, Title: o.Title, Request: o.Request,
		State: string(o.State), Result: o.Result, Turn: string(o.Turn), PlacedAt: o.PlacedAt, DeliveredAt: o.DeliveredAt,
	}
	if o.Product != nil {
		out.Product = *o.Product
	}
	return out
}

func orders(list []platformsdk.Order) []Order {
	out := make([]Order, 0, len(list))
	for _, o := range list {
		out = append(out, order(o))
	}
	return out
}

func orderDetail(d platformsdk.OrderDetail) OrderDetail {
	out := OrderDetail{
		Order: order(d.Order), Steps: make([]OrderStep, 0, len(d.Steps)),
		Messages: make([]OrderMessage, 0, len(d.Messages)), Files: make([]OrderFile, 0, len(d.Files)),
	}
	for _, f := range d.Files {
		out.Files = append(out.Files, orderFile(f))
	}
	for _, s := range d.Steps {
		out.Steps = append(out.Steps, OrderStep{Process: s.Process, At: s.At})
	}
	for _, m := range d.Messages {
		out.Messages = append(out.Messages, OrderMessage{
			ID: m.Id, Author: m.Author, Side: string(m.Side), Kind: string(m.Kind), Body: m.Body, At: m.At,
		})
	}
	return out
}

func orderFile(f platformsdk.OrderFile) OrderFile {
	return OrderFile{
		ID: f.Id, Name: f.Name, MediaType: f.MediaType, Size: f.Size, Role: string(f.Role), CreatedAt: f.CreatedAt,
	}
}

func storeProduct(p platformsdk.StoreProduct) StoreProduct {
	out := StoreProduct{
		ID: p.Id, Org: p.Org, OrgName: p.OrgName, Name: p.Name, Title: p.Title, Summary: p.Summary,
		Introduction: p.Introduction, HasImage: p.HasImage, Kind: string(p.Kind), DurationHours: p.DurationHours,
		CreatedAt: p.CreatedAt,
	}
	if p.Chain != nil {
		for _, l := range *p.Chain {
			out.Chain = append(out.Chain, ChainLink{ID: l.Id, Name: l.Name, Next: l.Next})
		}
	}
	if p.Maker != nil {
		out.Maker = &MakerCounts{Products: p.Maker.Products, People: p.Maker.People, Bots: p.Maker.Bots}
	}
	return out
}

// StoreProducts lists the published products, the newest first,
// narrowed to those whose title, intro or organization holds the
// words of query and, where kind is not empty, to that kind.
func (c *Client) StoreProducts(ctx context.Context, query, kind string) ([]StoreProduct, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	params := &platformsdk.ListStoreProductsParams{}
	if query != "" {
		params.Q = &query
	}
	if kind != "" {
		k := platformsdk.ProductKind(kind)
		params.Kind = &k
	}
	resp, err := api.ListStoreProductsWithResponse(ctx, params)
	if err != nil {
		return nil, errorx.Wrap(err, "list the Store's products", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return nil, refusal(resp.HTTPResponse, resp.Body)
	}
	out := make([]StoreProduct, 0, len(resp.JSON200.Products))
	for _, p := range resp.JSON200.Products {
		out = append(out, storeProduct(p))
	}
	return out, nil
}

// StoreProduct reads one published product with its introduction.
func (c *Client) StoreProduct(ctx context.Context, id string) (StoreProduct, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return StoreProduct{}, err
	}
	resp, err := api.GetStoreProductWithResponse(ctx, id)
	if err != nil {
		return StoreProduct{}, errorx.Wrap(err, "read the Store's product", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return StoreProduct{}, refusal(resp.HTTPResponse, resp.Body)
	}
	return storeProduct(*resp.JSON200), nil
}

// StoreCover reads a product's cover as a data: URL, empty where the
// product has none.
func (c *Client) StoreCover(ctx context.Context, id string) (string, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return "", err
	}
	resp, err := api.GetStoreProductImageWithResponse(ctx, id)
	if err != nil {
		return "", errorx.Wrap(err, "read the product's cover", errorx.KindUnavailable)
	}
	if resp.HTTPResponse.StatusCode == http.StatusNotFound {
		return "", nil
	}
	if resp.HTTPResponse.StatusCode != http.StatusOK {
		return "", refusal(resp.HTTPResponse, resp.Body)
	}
	kind := resp.HTTPResponse.Header.Get("Content-Type")
	return "data:" + kind + ";base64," + base64.StdEncoding.EncodeToString(resp.Body), nil
}

// PlaceOrder places an order for the product in the name the draft
// gives; the platform refuses a name the person may not order in. Each
// document has its own time to go up, and one that went up for an order
// that was then not placed is attached to the next try rather than sent
// again.
func (c *Client) PlaceOrder(ctx context.Context, product string, draft OrderDraft) (Order, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return Order{}, err
	}
	body := platformsdk.OrderDraft{Title: draft.Title, For: platformsdk.OrderDraftFor(draft.For)}
	if draft.Request != "" {
		body.Request = &draft.Request
	}
	if draft.For != "me" && draft.Subject != "" {
		body.Subject = &draft.Subject
	}
	var kept []keptDocument
	if len(draft.Files) > 0 {
		ids := make([]string, 0, len(draft.Files))
		for _, f := range draft.Files {
			one, err := c.document(ctx, api, f)
			if err != nil {
				c.unplaced.put(kept)
				return Order{}, err
			}
			kept = append(kept, one)
			ids = append(ids, one.id)
		}
		body.Files = &ids
	}
	ctx, cancel := c.bounded(ctx)
	defer cancel()
	resp, err := api.PlaceOrderWithResponse(ctx, product, body)
	if err != nil {
		c.unplaced.put(kept)
		return Order{}, errorx.Wrap(err, "place the order", errorx.KindUnavailable)
	}
	if resp.JSON201 == nil {
		// A refusal may be of a document the platform no longer holds, so
		// the next try uploads afresh.
		if resp.StatusCode() >= http.StatusInternalServerError {
			c.unplaced.put(kept)
		}
		return Order{}, refusal(resp.HTTPResponse, resp.Body)
	}
	return order(*resp.JSON201), nil
}

// document is the platform's copy of a document the person chose: the
// one an earlier try left unplaced, or one uploaded now.
func (c *Client) document(ctx context.Context, api *platformsdk.ClientWithResponses, f FileUpload) (keptDocument, error) {
	key := documentKey{name: f.Name, sum: sha256.Sum256(f.Data)}
	if id, ok := c.unplaced.take(key); ok {
		return keptDocument{key, id}, nil
	}
	ctx, cancel := c.uploading(ctx)
	defer cancel()
	up, err := c.uploadDocument(ctx, api, f)
	return keptDocument{key, up.ID}, err
}

// uploadDocument keeps one document the person chose for an order, to
// attach it when the order is placed.
func (c *Client) uploadDocument(ctx context.Context, api *platformsdk.ClientWithResponses, f FileUpload) (OrderFile, error) {
	resp, err := api.UploadOrderFileWithBodyWithResponse(ctx, &platformsdk.UploadOrderFileParams{Name: f.Name},
		"application/octet-stream", bytes.NewReader(f.Data))
	if err != nil {
		return OrderFile{}, errorx.Wrap(err, "upload the document", errorx.KindUnavailable)
	}
	if resp.JSON201 == nil {
		return OrderFile{}, refusal(resp.HTTPResponse, resp.Body)
	}
	return orderFile(*resp.JSON201), nil
}

// MyOrderFile reads a file of one of the person's orders: a document
// they attached or a file the maker handed over.
func (c *Client) MyOrderFile(ctx context.Context, order, file string) (FileContent, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return FileContent{}, err
	}
	resp, err := api.GetMyOrderFileWithResponse(ctx, order, file)
	if err != nil {
		return FileContent{}, errorx.Wrap(err, "read the order's file", errorx.KindUnavailable)
	}
	return content(resp.HTTPResponse, resp.Body)
}

// content is what a file route answered, or its refusal.
func content(resp *http.Response, body []byte) (FileContent, error) {
	if resp.StatusCode != http.StatusOK {
		return FileContent{}, refusal(resp, body)
	}
	return FileContent{MediaType: resp.Header.Get("Content-Type"), Data: body}, nil
}

// MyOrders lists the orders the person placed, in any name, the
// newest first.
func (c *Client) MyOrders(ctx context.Context) ([]Order, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	resp, err := api.ListMyOrdersWithResponse(ctx)
	if err != nil {
		return nil, errorx.Wrap(err, "list the person's orders", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return nil, refusal(resp.HTTPResponse, resp.Body)
	}
	return orders(resp.JSON200.Orders), nil
}

// MyOrder reads one of the person's orders with its steps and its
// conversation.
func (c *Client) MyOrder(ctx context.Context, id string) (OrderDetail, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return OrderDetail{}, err
	}
	resp, err := api.GetMyOrderWithResponse(ctx, id)
	if err != nil {
		return OrderDetail{}, errorx.Wrap(err, "read the order", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return OrderDetail{}, refusal(resp.HTTPResponse, resp.Body)
	}
	return orderDetail(*resp.JSON200), nil
}

// SayToMaker writes to the maker of one of the person's orders.
func (c *Client) SayToMaker(ctx context.Context, id, body string) error {
	ctx, cancel := c.bounded(ctx)
	defer cancel()
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.SayToMakerWithResponse(ctx, id, platformsdk.OrderMessageDraft{Body: body})
	if err != nil {
		return errorx.Wrap(err, "write to the maker", errorx.KindUnavailable)
	}
	if resp.JSON201 == nil {
		return refusal(resp.HTTPResponse, resp.Body)
	}
	return nil
}

// AskChanges asks the maker of a delivered order to change what was
// delivered.
func (c *Client) AskChanges(ctx context.Context, id, body string) error {
	ctx, cancel := c.bounded(ctx)
	defer cancel()
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.AskOrderChangesWithResponse(ctx, id, platformsdk.OrderMessageDraft{Body: body})
	if err != nil {
		return errorx.Wrap(err, "ask for changes", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return refusal(resp.HTTPResponse, resp.Body)
	}
	return nil
}

// Withdraw withdraws one of the person's open orders.
func (c *Client) Withdraw(ctx context.Context, id string) error {
	ctx, cancel := c.bounded(ctx)
	defer cancel()
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.WithdrawOrderWithResponse(ctx, id)
	if err != nil {
		return errorx.Wrap(err, "withdraw the order", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return refusal(resp.HTTPResponse, resp.Body)
	}
	return nil
}

// OrderingNames lists the names the person may order in besides their
// own: each organization the platform lets them order for, and each of
// their active registered bots. An organization whose answer is a
// denial, or that no longer exists, is left out, since the person may
// not act for it; a read that fails any other way is the call's error,
// so the form says so rather than offering fewer names in silence. The
// order is checked again where it is placed.
func (c *Client) OrderingNames(ctx context.Context) ([]OrderingName, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	me, err := api.MeWithResponse(ctx)
	if err != nil {
		return nil, errorx.Wrap(err, "read who is signed in", errorx.KindUnavailable)
	}
	if me.JSON200 == nil {
		return nil, refusal(me.HTTPResponse, me.Body)
	}
	orgs, err := listOrgs(ctx, api)
	if err != nil {
		return nil, err
	}
	var names []OrderingName
	for _, org := range orgs {
		decisions, err := c.CheckPermissions(ctx, org.ID, []Check{{Action: "iam:product.order"}})
		if err != nil && !leftOut(err) {
			return nil, err
		}
		if err == nil && len(decisions) == 1 && decisions[0].Decision == "allow" {
			names = append(names, OrderingName{Kind: "organization", Subject: org.ID, Name: org.Name})
		}
		bots, err := api.ListRegisteredBotsWithResponse(ctx, org.ID)
		if err != nil {
			return nil, errorx.Wrap(err, "read the registered bots", errorx.KindUnavailable)
		}
		if bots.JSON200 == nil {
			if err := refusal(bots.HTTPResponse, bots.Body); !leftOut(err) {
				return nil, err
			}
			continue
		}
		for _, b := range bots.JSON200.Bots {
			if b.State == platformsdk.RegisteredBotStateActive && b.Owner.Grn == me.JSON200.Grn {
				names = append(names, OrderingName{Kind: "bot", Subject: b.Grn, Name: b.Name + " (" + org.Name + ")"})
			}
		}
	}
	return names, nil
}

// leftOut says whether a refused read only means the person may not act
// there: the platform denied it or the organization is gone.
func leftOut(err error) bool {
	return errorx.IsKind(err, errorx.KindPermissionDenied) || errorx.IsKind(err, errorx.KindNotFound)
}
