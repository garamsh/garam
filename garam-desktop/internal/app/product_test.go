package app_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/order"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/product"
)

// actors records who each change was made as, and in which task.
type actors struct {
	product.Service
	as []string
}

func (a *actors) act(actor string, task ...string) {
	a.as = append(a.as, actor+"/"+append(task, "")[0])
}

func (a *actors) CreateProduct(_ context.Context, actor string, _ product.ProductDraft) (product.Product, error) {
	a.act(actor)
	return product.Product{}, nil
}

func (a *actors) ChangeProduct(_ context.Context, actor, _ string, _ product.ProductDraft) (product.Product, error) {
	a.act(actor)
	return product.Product{}, nil
}

// settling records that orders were settled before a product went.
type settling struct {
	order.Service
	a *actors
}

func (s settling) Settle(_ context.Context, id string) error {
	s.a.as = append(s.a.as, "settled/"+id)
	return nil
}

func (a *actors) RemoveProduct(_ context.Context, actor, _ string) error {
	a.act(actor)
	return nil
}

func (a *actors) AddProcess(_ context.Context, actor, _ string, _ product.ProcessDraft) (product.Process, error) {
	a.act(actor)
	return product.Process{}, nil
}

func (a *actors) ChangeProcess(_ context.Context, actor, _ string, _ product.ProcessDraft) (product.Process, error) {
	a.act(actor)
	return product.Process{}, nil
}

func (a *actors) RemoveProcess(_ context.Context, actor, _ string) error {
	a.act(actor)
	return nil
}

func (a *actors) CreateItem(_ context.Context, actor, task string, _ product.ItemDraft) (product.Item, error) {
	a.act(actor, task)
	return product.Item{}, nil
}

func (a *actors) ChangeItem(_ context.Context, actor, _ string, _ product.ItemDraft) (product.Item, error) {
	a.act(actor)
	return product.Item{}, nil
}

func (a *actors) HandOn(_ context.Context, actor, task, _ string, _ []string) (product.Item, error) {
	a.act(actor, task)
	return product.Item{}, nil
}

func (a *actors) Finish(_ context.Context, actor, task, _ string) (product.Item, error) {
	a.act(actor, task)
	return product.Item{}, nil
}

func (a *actors) Product(_ context.Context, id string) (product.Product, []product.Process, error) {
	return product.Product{ID: id}, []product.Process{{ID: "a", Product: id}}, nil
}

func (a *actors) Item(_ context.Context, id string) (product.Item, []product.Move, error) {
	return product.Item{ID: id}, []product.Move{{ID: "m", Item: id}}, nil
}

func TestProductService_ActsAsTheOwnerWithNoTask(t *testing.T) {
	a := &actors{}
	s := app.NewProductService(a, settling{a: a})
	ctx := t.Context()

	_, err := s.CreateProduct(ctx, product.ProductDraft{})
	require.NoError(t, err)
	_, err = s.ChangeProduct(ctx, "p", product.ProductDraft{})
	require.NoError(t, err)
	require.NoError(t, s.RemoveProduct(ctx, "p"))
	_, err = s.AddProcess(ctx, "p", product.ProcessDraft{})
	require.NoError(t, err)
	_, err = s.ChangeProcess(ctx, "a", product.ProcessDraft{})
	require.NoError(t, err)
	require.NoError(t, s.RemoveProcess(ctx, "a"))
	_, err = s.CreateItem(ctx, product.ItemDraft{})
	require.NoError(t, err)
	_, err = s.ChangeItem(ctx, "i", product.ItemDraft{})
	require.NoError(t, err)
	_, err = s.HandOn(ctx, "i", []string{"b"})
	require.NoError(t, err)
	_, err = s.FinishItem(ctx, "i")
	require.NoError(t, err)

	owner := participant.OwnerID + "/"
	assert.Equal(t, []string{owner, owner, "settled/p", owner, owner, owner, owner, owner, owner, owner, owner}, a.as,
		"the orders of a product are settled before the product is removed")
}

func TestProductService_AnswersAProductWithItsProcessesAndAnItemWithItsMoves(t *testing.T) {
	s := app.NewProductService(&actors{}, nil)

	p, err := s.Product(t.Context(), "p")
	require.NoError(t, err)
	assert.Equal(t, app.ProductDetail{
		Product: product.Product{ID: "p"}, Processes: []product.Process{{ID: "a", Product: "p"}},
	}, p)
	i, err := s.Item(t.Context(), "i")
	require.NoError(t, err)
	assert.Equal(t, app.ItemDetail{Item: product.Item{ID: "i"}, Moves: []product.Move{{ID: "m", Item: "i"}}}, i)
}
