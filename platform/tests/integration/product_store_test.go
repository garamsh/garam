package integration_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/platform/internal/product"
	productpg "github.com/garamsh/garam/platform/internal/product/postgres"
)

// TestProductStore_AnItemFlowsAndSplitsAgainstTheSchema holds ADR-0263
// against the schema: a product keeps its processes in order, an item
// moves along them and splits into sub-items that join, a process that
// holds an item or is named as next is kept, and removing the product
// takes everything of it.
func TestProductStore_AnItemFlowsAndSplitsAgainstTheSchema(t *testing.T) {
	ctx := context.Background()
	w := newRegistrationWorld(t, "prodflow")
	store := productpg.New(w.pool)
	owner := w.owner.String()

	ok, err := store.Resolves(ctx, w.org, owner)
	require.NoError(t, err)
	assert.True(t, ok)
	ok, err = store.Resolves(ctx, w.org, grnOf("user", "stranger").String())
	require.NoError(t, err)
	assert.False(t, ok, "a stranger is none of the organization's")

	p, err := store.Create(ctx, w.org, product.Draft{Name: "garam release", Manager: owner})
	require.NoError(t, err)
	_, err = store.Get(ctx, grnOf("org", "someone-else"), p.ID)
	assert.ErrorIs(t, err, product.ErrNotFound, "another organization reads none")
	_, err = store.Get(ctx, w.org, "not-an-id")
	assert.ErrorIs(t, err, product.ErrNotFound)

	_, err = store.Publish(ctx, w.org, p.ID, true)
	assert.ErrorIs(t, err, product.ErrNotPublishable)

	deliver, err := store.AddProcess(ctx, w.org, p.ID, product.ProcessDraft{Name: "Deliver", Owner: owner})
	require.NoError(t, err)
	_, err = store.AddProcess(ctx, w.org, p.ID, product.ProcessDraft{Name: "Bad", Owner: owner, Next: []string{grnOf("x", "y").String()}})
	assert.ErrorIs(t, err, product.ErrNext)
	build, err := store.AddProcess(ctx, w.org, p.ID, product.ProcessDraft{Name: "Build", Owner: owner, Next: []string{deliver.ID}})
	require.NoError(t, err)
	test, err := store.AddProcess(ctx, w.org, p.ID, product.ProcessDraft{Name: "Test", Owner: owner, Next: []string{deliver.ID}})
	require.NoError(t, err)
	plan, err := store.AddProcess(ctx, w.org, p.ID, product.ProcessDraft{Name: "Plan", Owner: owner, Next: []string{build.ID, test.ID}})
	require.NoError(t, err)
	_, err = store.ChangeProcess(ctx, w.org, plan.ID, product.ProcessDraft{Name: "Plan", Owner: owner, Next: []string{plan.ID}})
	assert.ErrorIs(t, err, product.ErrNext, "a process is not its own next")

	_, err = store.Promote(ctx, w.org, p.ID, product.Promotion{Title: "Release", Summary: "We ship it"})
	require.NoError(t, err)
	p, err = store.Publish(ctx, w.org, p.ID, true)
	require.NoError(t, err)
	assert.True(t, p.Published)
	assert.Equal(t, 4, p.Processes)

	item, err := store.AddItem(ctx, w.org, owner, product.ItemDraft{Process: plan.ID, Title: "0.1", Content: "scope"})
	require.NoError(t, err)
	_, err = store.Finish(ctx, w.org, owner, item.ID)
	assert.ErrorIs(t, err, product.ErrNotFinal)
	_, err = store.HandOn(ctx, w.org, owner, item.ID, []string{deliver.ID})
	assert.ErrorIs(t, err, product.ErrNotNext)
	parent, err := store.HandOn(ctx, w.org, owner, item.ID, []string{build.ID, test.ID})
	require.NoError(t, err)
	assert.Equal(t, product.StateWaiting, parent.State)
	_, err = store.HandOn(ctx, w.org, owner, item.ID, []string{build.ID})
	assert.ErrorIs(t, err, product.ErrWaiting)

	board, err := store.Board(ctx, w.org, p.ID)
	require.NoError(t, err)
	require.Len(t, board.Items, 3)
	var subs []product.Item
	for _, i := range board.Items {
		if i.Parent == item.ID {
			subs = append(subs, i)
		}
	}
	require.Len(t, subs, 2)
	assert.Len(t, board.Items[0].SubItems, 2)

	for _, s := range subs {
		_, err = store.HandOn(ctx, w.org, owner, s.ID, []string{deliver.ID})
		require.NoError(t, err)
	}
	for k, s := range subs {
		done, err := store.Finish(ctx, w.org, owner, s.ID)
		require.NoError(t, err)
		assert.Equal(t, product.StateDone, done.State)
		joined, err := store.Board(ctx, w.org, p.ID)
		require.NoError(t, err)
		want := product.StateWaiting
		if k == 1 {
			want = product.StateOpen
		}
		assert.Equal(t, want, joined.Items[0].State, "the parent opens again with the last sub-item")
	}

	assert.ErrorIs(t, store.RemoveProcess(ctx, w.org, deliver.ID), product.ErrInUse, "it is next of others and holds items")
	assert.ErrorIs(t, store.RemoveProcess(ctx, w.org, plan.ID), product.ErrInUse, "it holds the parent")

	require.NoError(t, store.Remove(ctx, w.org, p.ID))
	_, err = store.Board(ctx, w.org, p.ID)
	assert.ErrorIs(t, err, product.ErrNotFound)
	var n int
	require.NoError(t, w.pool.QueryRow(ctx, `SELECT count(*) FROM product_items WHERE product_id = $1::uuid`, p.ID).Scan(&n))
	assert.Zero(t, n, "its items went with it")
}

func TestProductStore_ACoverIsKeptAsItsBytes(t *testing.T) {
	ctx := context.Background()
	w := newRegistrationWorld(t, "prodcover")
	store := productpg.New(w.pool)
	p, err := store.Create(ctx, w.org, product.Draft{Name: "Weekly report", Manager: w.owner.String()})
	require.NoError(t, err)
	_, _, err = store.Image(ctx, w.org, p.ID)
	assert.ErrorIs(t, err, product.ErrNotFound)
	kind, data, err := product.ImageFromDataURL("data:image/png;base64,iVBORw0KGgo=")
	require.NoError(t, err)
	p, err = store.Promote(ctx, w.org, p.ID, product.Promotion{Title: "Report", Summary: "One page", ImageType: kind, Image: data})
	require.NoError(t, err)
	assert.True(t, p.Promotion.HasImage)
	gotKind, got, err := store.Image(ctx, w.org, p.ID)
	require.NoError(t, err)
	assert.Equal(t, "image/png", gotKind)
	assert.Equal(t, data, got)
	p, err = store.Promote(ctx, w.org, p.ID, product.Promotion{})
	require.NoError(t, err)
	assert.False(t, p.Promotion.HasImage)
}
