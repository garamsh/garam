package order_test

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/order"
	ordersqlite "github.com/garamsh/garam/garam-desktop/internal/order/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	participantsqlite "github.com/garamsh/garam/garam-desktop/internal/participant/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/product"
	productsqlite "github.com/garamsh/garam/garam-desktop/internal/product/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

var start = time.Date(2026, time.December, 12, 9, 0, 0, 0, time.UTC)

type noDaemon struct{ participant.Bots }

// waker wakes everyone as a task and records whom.
type waker struct{ asked []product.Wake }

func (w *waker) Acts(context.Context, string, string) error { return nil }

func (w *waker) Wake(_ context.Context, wake product.Wake) (product.Woken, error) {
	w.asked = append(w.asked, wake)
	return product.WokenTask, nil
}

func (w *waker) Outcome(context.Context, string) (product.Woken, error) {
	return product.WokenTask, nil
}

func (w *waker) Withdraw(context.Context, []string) error { return nil }

type orgs struct{}

func (orgs) Current(context.Context) (string, error)  { return "acme", nil }
func (orgs) Joined(context.Context) ([]string, error) { return []string{"acme"}, nil }

type hub struct {
	t        *testing.T
	db       *sql.DB
	now      time.Time
	waker    *waker
	products product.Service
	orders   order.Service
}

func newHub(t *testing.T) *hub {
	t.Helper()
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	h := &hub{t: t, db: db, now: start, waker: &waker{}}
	participants := participant.NewService(participantsqlite.New(db), noDaemon{})
	require.NoError(t, participants.EnsureOwner(t.Context(), "Noor"))
	for _, bot := range []string{"mira", "kai", "lena"} {
		require.NoError(t, participantsqlite.New(db).Add(t.Context(), participant.Participant{
			ID: bot, Kind: participant.KindBot, Name: bot,
		}))
	}
	now := func() time.Time { return h.now }
	h.products = product.NewService(productsqlite.New(db), participants, orgs{}, h.waker, now)
	h.orders = order.NewService(ordersqlite.New(db), h.products, participants, now)
	return h
}

// published is a product managed by mira with a Draft process owned by
// kai that hands on to a Review process owned by lena, published in the
// Store.
func (h *hub) published() (product.Product, []product.Process) {
	h.t.Helper()
	ctx := h.t.Context()
	p, err := h.products.CreateProduct(ctx, participant.OwnerID, product.ProductDraft{Name: "Launch", Manager: "mira"})
	require.NoError(h.t, err)
	review, err := h.products.AddProcess(ctx, participant.OwnerID, p.ID, product.ProcessDraft{Name: "Review", Owner: "lena"})
	require.NoError(h.t, err)
	draft, err := h.products.AddProcess(ctx, participant.OwnerID, p.ID,
		product.ProcessDraft{Name: "Draft", Owner: "kai", Next: []string{review.ID}})
	require.NoError(h.t, err)
	_, err = h.products.SetPromotion(ctx, participant.OwnerID, p.ID, product.Promotion{Title: "Launch kit", Summary: "A kit for a launch"})
	require.NoError(h.t, err)
	p, err = h.products.Publish(ctx, participant.OwnerID, p.ID)
	require.NoError(h.t, err)
	return p, []product.Process{draft, review}
}

func TestPlace_RunsTheProductFromItsFirstProcessToADeliveredResult(t *testing.T) {
	h := newHub(t)
	ctx := t.Context()
	p, processes := h.published()
	draft, review := processes[0], processes[1]

	placed, err := h.orders.Place(ctx, "mira", p.ID, order.Draft{Title: "Kit for May", Request: "Three pages."})
	require.NoError(t, err)
	assert.Equal(t, order.StateOpen, placed.State)
	assert.Equal(t, "acme", placed.Organization)
	assert.Equal(t, "mira", placed.Orderer)
	require.Len(t, h.waker.asked, 1, "the first process's owner is woken")
	assert.Equal(t, "kai", h.waker.asked[0].To)
	assert.Equal(t, participant.OwnerID, h.waker.asked[0].Actor)
	assert.Equal(t, placed.Item, h.waker.asked[0].Item)

	item, _, err := h.products.Item(ctx, placed.Item)
	require.NoError(t, err)
	assert.Equal(t, draft.ID, item.Process)
	assert.Contains(t, item.Content, "Three pages.")

	h.now = h.now.Add(time.Hour)
	_, err = h.products.HandOn(ctx, "kai", "", item.ID, []string{review.ID})
	require.NoError(t, err)
	got, err := h.orders.Order(ctx, "mira", placed.ID)
	require.NoError(t, err)
	assert.Equal(t, order.StateOpen, got.State)
	require.NotEmpty(t, got.Steps)
	assert.Equal(t, "Review", got.Steps[len(got.Steps)-1].Name, "the orderer sees the progress")
	assert.Empty(t, got.Result)

	h.now = h.now.Add(time.Hour)
	_, err = h.products.ChangeItem(ctx, "lena", item.ID, product.ItemDraft{Title: item.Title, Content: "The finished kit."})
	require.NoError(t, err)
	_, err = h.products.Finish(ctx, "lena", "", item.ID)
	require.NoError(t, err)

	done, err := h.orders.Order(ctx, "mira", placed.ID)
	require.NoError(t, err)
	assert.Equal(t, order.StateDelivered, done.State)
	assert.Equal(t, "The finished kit.", done.Result)
	assert.True(t, h.now.Equal(done.DeliveredAt), "delivered when it was first read done")

	h.now = h.now.Add(time.Hour)
	_, _ = h.products.ChangeItem(ctx, "lena", item.ID, product.ItemDraft{Title: item.Title, Content: "Edited later."})
	again, readErr := h.orders.Order(ctx, "mira", placed.ID)
	require.NoError(t, readErr)
	assert.Equal(t, "The finished kit.", again.Result, "a delivery is kept as it was delivered")
}

func TestPlace_RefusesWhatCannotBeOrdered(t *testing.T) {
	h := newHub(t)
	ctx := t.Context()
	p, _ := h.published()

	_, err := h.orders.Place(ctx, "nobody", p.ID, order.Draft{Title: "x", Request: "x"})
	assert.ErrorIs(t, err, order.ErrOrderer)

	_, err = h.products.Unpublish(ctx, participant.OwnerID, p.ID)
	require.NoError(t, err)
	_, err = h.orders.Place(ctx, "mira", p.ID, order.Draft{Title: "x", Request: "x"})
	assert.ErrorIs(t, err, order.ErrNotPublished)

	assert.Empty(t, h.waker.asked, "a refused order wakes nobody")
}

func TestOrder_IsReadByItsOrdererAloneAndByTheOwner(t *testing.T) {
	h := newHub(t)
	ctx := t.Context()
	p, _ := h.published()
	mine, err := h.orders.Place(ctx, "mira", p.ID, order.Draft{Title: "Mine", Request: "a"})
	require.NoError(t, err)
	h.now = h.now.Add(time.Minute)
	other, err := h.orders.Place(ctx, "kai", p.ID, order.Draft{Title: "Other", Request: "b"})
	require.NoError(t, err)

	_, err = h.orders.Order(ctx, "kai", mine.ID)
	assert.ErrorIs(t, err, order.ErrUnknown, "another orderer's order is none")
	_, err = h.orders.Order(ctx, "mira", "nothing")
	assert.ErrorIs(t, err, order.ErrUnknown)
	_, err = h.orders.Order(ctx, participant.OwnerID, mine.ID)
	assert.NoError(t, err, "the owner reads any")

	list, err := h.orders.Orders(ctx, "mira")
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.Equal(t, mine.ID, list[0].ID)

	received, err := h.orders.Received(ctx, "acme")
	require.NoError(t, err)
	require.Len(t, received, 2)
	assert.Equal(t, other.ID, received[0].ID, "the latest first")
	none, err := h.orders.Received(ctx, "")
	require.NoError(t, err)
	assert.Empty(t, none)
}

func TestOrder_IsWithdrawnWhenItsProductGoesUnlessDelivered(t *testing.T) {
	h := newHub(t)
	ctx := t.Context()
	p, _ := h.published()
	placed, err := h.orders.Place(ctx, "mira", p.ID, order.Draft{Title: "Kit", Request: "a"})
	require.NoError(t, err)

	require.NoError(t, h.products.RemoveProduct(ctx, participant.OwnerID, p.ID))
	got, err := h.orders.Order(ctx, "mira", placed.ID)
	require.NoError(t, err)
	assert.Equal(t, order.StateWithdrawn, got.State)
}

// bare is a Products of one published product that runs no process.
type bare struct{ order.Products }

func (bare) Product(context.Context, string) (product.Product, []product.Process, error) {
	return product.Product{ID: "p1", Published: true}, nil, nil
}

func TestPlace_RefusesAPublishedProductThatRunsNoProcess(t *testing.T) {
	h := newHub(t)
	participants := participant.NewService(participantsqlite.New(h.db), noDaemon{})
	orders := order.NewService(ordersqlite.New(h.db), bare{}, participants, func() time.Time { return h.now })

	_, err := orders.Place(t.Context(), "mira", "p1", order.Draft{Title: "x", Request: "x"})

	assert.ErrorIs(t, err, order.ErrNoProcess)
}

// TestOrder_DoneBeforeItsProductWentStillReadsDeliveredWithItsResult
// holds that the removal of a product keeps the result of an item that
// was done and not yet read: settling the product's orders first, as
// the page's removal does, keeps the delivery.
func TestOrder_DoneBeforeItsProductWentStillReadsDeliveredWithItsResult(t *testing.T) {
	h := newHub(t)
	ctx := t.Context()
	p, processes := h.published()
	placed, err := h.orders.Place(ctx, "mira", p.ID, order.Draft{Title: "Kit", Request: "a"})
	require.NoError(t, err)
	_, err = h.products.HandOn(ctx, "kai", "", placed.Item, []string{processes[1].ID})
	require.NoError(t, err)
	_, err = h.products.ChangeItem(ctx, "lena", placed.Item, product.ItemDraft{Title: "Kit", Content: "The kit."})
	require.NoError(t, err)
	_, err = h.products.Finish(ctx, "lena", "", placed.Item)
	require.NoError(t, err)

	require.NoError(t, h.orders.Settle(ctx, p.ID))
	require.NoError(t, h.products.RemoveProduct(ctx, participant.OwnerID, p.ID))

	got, err := h.orders.Order(ctx, "mira", placed.ID)
	require.NoError(t, err)
	assert.Equal(t, order.StateDelivered, got.State)
	assert.Equal(t, "The kit.", got.Result)
}

// failing is a Products whose item cannot be made.
type failing struct{ order.Products }

func (failing) CreateItem(context.Context, string, string, product.ItemDraft) (product.Item, error) {
	return product.Item{}, errors.New("the item cannot be kept")
}

// TestPlace_LeavesNoOrderWhenItsItemCannotBeMade holds that a write that
// fails after the order was kept forgets the order again, and that an
// order is kept before its item, under the identifier the item takes.
func TestPlace_LeavesNoOrderWhenItsItemCannotBeMade(t *testing.T) {
	h := newHub(t)
	p, _ := h.published()
	participants := participant.NewService(participantsqlite.New(h.db), noDaemon{})
	orders := order.NewService(ordersqlite.New(h.db), failing{h.products}, participants, func() time.Time { return h.now })

	_, err := orders.Place(t.Context(), "mira", p.ID, order.Draft{Title: "Kit", Request: "a"})

	require.Error(t, err)
	got, err := orders.Orders(t.Context(), "mira")
	require.NoError(t, err)
	assert.Empty(t, got)
}

func TestPlace_TakesTheIdentifierItsOrderWasKeptWith(t *testing.T) {
	h := newHub(t)
	p, _ := h.published()
	placed, err := h.orders.Place(t.Context(), "mira", p.ID, order.Draft{Title: "Kit", Request: "a"})
	require.NoError(t, err)
	records, err := ordersqlite.New(h.db).OfProduct(t.Context(), p.ID)
	require.NoError(t, err)
	require.Len(t, records, 1)
	assert.Equal(t, placed.Item, records[0].Item)
	_, _, err = h.products.Item(t.Context(), records[0].Item)
	assert.NoError(t, err, "the item exists under the identifier the order holds")
}
