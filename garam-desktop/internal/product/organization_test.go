package product_test

import (
	"encoding/base64"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/product"
	"github.com/garamsh/garam/garam-desktop/internal/product/sqlite"
)

func TestProducts_BelongToTheCurrentOrganizationAndNoneToThisPCOnly(t *testing.T) {
	h := newHub(t)
	ctx := t.Context()
	acme := h.product(participant.OwnerID)
	assert.Equal(t, "acme", acme.Organization)

	h.orgs.join("beta")
	beta := h.product("mira")
	assert.Equal(t, "beta", beta.Organization)
	all, err := h.Products(ctx)
	require.NoError(t, err)
	assert.Equal(t, []product.Product{beta}, all, "the list is the current organization's alone")
	got, _, err := h.Product(ctx, acme.ID)
	require.NoError(t, err, "a product of another joined organization is still opened by its identifier")
	assert.Equal(t, acme, got)

	h.orgs.current = ""
	all, err = h.Products(ctx)
	require.NoError(t, err)
	assert.Empty(t, all, "this PC only has no products")
	assert.NotNil(t, all)
	_, err = h.CreateProduct(ctx, participant.OwnerID, product.ProductDraft{Name: "Loose", Manager: "mira"})
	require.ErrorIs(t, err, product.ErrNoOrganization)
}

func TestProducts_OfAnOrganizationThePCLeftAreKeptAndNotShown(t *testing.T) {
	h := newHub(t)
	ctx := t.Context()
	p := h.product(participant.OwnerID)
	review := h.process(p, "Review", "noor")
	item := h.item(review, "Check")

	h.orgs.joined, h.orgs.current = []string{}, ""
	_, _, err := h.Product(ctx, p.ID)
	require.ErrorIs(t, err, product.ErrUnknownProduct)
	_, _, err = h.Item(ctx, item.ID)
	require.ErrorIs(t, err, product.ErrUnknownItem)
	items, err := h.Items(ctx, product.Filter{})
	require.NoError(t, err)
	assert.Empty(t, items)
	items, err = h.Items(ctx, product.Filter{Product: p.ID})
	require.NoError(t, err)
	assert.Empty(t, items, "naming the product does not reach it")
	_, err = h.CreateItem(ctx, participant.OwnerID, "", product.ItemDraft{Process: review.ID, Title: "More"})
	require.ErrorIs(t, err, product.ErrUnknownProduct)
	_, err = h.AddProcess(ctx, participant.OwnerID, p.ID, product.ProcessDraft{Name: "More", Owner: "noor"})
	require.ErrorIs(t, err, product.ErrUnknownProduct)
	_, err = h.SetPromotion(ctx, participant.OwnerID, p.ID, product.Promotion{Title: "Hi"})
	require.ErrorIs(t, err, product.ErrUnknownProduct)
	_, err = h.Publish(ctx, participant.OwnerID, p.ID)
	require.ErrorIs(t, err, product.ErrUnknownProduct)
	require.ErrorIs(t, h.RemoveProduct(ctx, participant.OwnerID, p.ID), product.ErrUnknownProduct)

	h.orgs.joined, h.orgs.current = []string{"acme"}, "acme"
	got, _, err := h.Product(ctx, p.ID)
	require.NoError(t, err, "joining it again shows what was kept")
	assert.Equal(t, p.ID, got.ID)
	_, _, err = h.Item(ctx, item.ID)
	require.NoError(t, err)
}

func TestProducts_KeptBeforeTheyHadAnOrganizationWaitForTheFirstOneChosen(t *testing.T) {
	h := newHub(t)
	ctx := t.Context()
	require.NoError(t, sqlite.New(h.db).AddProduct(ctx, product.Product{ID: "old", Name: "Old", Manager: "mira"}))

	h.orgs.joined, h.orgs.current = []string{}, ""
	all, err := h.Products(ctx)
	require.NoError(t, err)
	assert.Empty(t, all)
	_, _, err = h.Product(ctx, "old")
	require.ErrorIs(t, err, product.ErrUnknownProduct)

	h.orgs.join("beta")
	all, err = h.Products(ctx)
	require.NoError(t, err)
	require.Len(t, all, 1)
	assert.Equal(t, "beta", all[0].Organization)
}

// png is the smallest bytes that open as a PNG, as a data: URL.
func dataURL(kind string, data []byte) string {
	return "data:" + kind + ";base64," + base64.StdEncoding.EncodeToString(data)
}

var pngBytes = append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 16)...)

func TestSetPromotion_KeepsWhatTheStoreShows(t *testing.T) {
	h := newHub(t)
	ctx := t.Context()
	p := h.product("crew")
	in := product.Promotion{
		Title: "  Launch kit ", Summary: "Everything for a launch", Introduction: "Long text.\nTwo lines.",
		Image: dataURL("image/png", pngBytes),
	}

	got, err := h.SetPromotion(ctx, "mira", p.ID, in)
	require.NoError(t, err, "the manager's lead may")
	in.Title = "Launch kit"
	assert.Equal(t, in, got.Promotion)
	assert.False(t, got.Published)

	h.open()
	again, _, err := h.Product(ctx, p.ID)
	require.NoError(t, err)
	assert.Equal(t, in, again.Promotion, "it is kept across a restart")

	_, err = h.SetPromotion(ctx, participant.OwnerID, p.ID, product.Promotion{})
	require.NoError(t, err, "the owner may, and empty fields clear it")
}

func TestSetPromotion_RefusesWhoIsNoManagerAndWhatDoesNotFit(t *testing.T) {
	h := newHub(t)
	ctx := t.Context()
	p := h.product("crew")

	_, err := h.SetPromotion(ctx, "kai", p.ID, product.Promotion{Title: "Hi"})
	require.ErrorIs(t, err, product.ErrNotAllowed)
	_, err = h.SetPromotion(ctx, "crew", p.ID, product.Promotion{Title: "Hi"})
	require.ErrorIs(t, err, product.ErrActor)
	_, err = h.Publish(ctx, "kai", p.ID)
	require.ErrorIs(t, err, product.ErrNotAllowed)
	_, err = h.Unpublish(ctx, "kai", p.ID)
	require.ErrorIs(t, err, product.ErrNotAllowed)
	_, err = h.SetPromotion(ctx, participant.OwnerID, "nothing", product.Promotion{})
	require.ErrorIs(t, err, product.ErrUnknownProduct)

	big := append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, product.MaxImageBytes)...)
	for name, c := range map[string]struct {
		in   product.Promotion
		want error
	}{
		"a long title":        {product.Promotion{Title: strings.Repeat("a", product.MaxNameRunes+1)}, product.ErrPromotion},
		"a long short intro":  {product.Promotion{Summary: strings.Repeat("a", product.MaxSummaryRunes+1)}, product.ErrPromotion},
		"a long introduction": {product.Promotion{Introduction: strings.Repeat("a", product.MaxIntroductionBytes+1)}, product.ErrPromotion},
		"a control character": {product.Promotion{Title: "a\x00b"}, product.ErrEncoding},
		"not utf-8":           {product.Promotion{Summary: "\xff"}, product.ErrEncoding},
		"an svg":              {product.Promotion{Image: dataURL("image/svg+xml", []byte("<svg/>"))}, product.ErrImage},
		"a url":               {product.Promotion{Image: "https://example.com/a.png"}, product.ErrImage},
		"not base64":          {product.Promotion{Image: "data:image/png;base64,!!"}, product.ErrImage},
		"no base64 marker":    {product.Promotion{Image: "data:image/png,abc"}, product.ErrImage},
		"a png that is not":   {product.Promotion{Image: dataURL("image/png", []byte("hello"))}, product.ErrImage},
		"a gif called a png":  {product.Promotion{Image: dataURL("image/png", []byte("GIF89a...."))}, product.ErrImage},
		"a webp that is not":  {product.Promotion{Image: dataURL("image/webp", []byte("RIFF....AVI "))}, product.ErrImage},
		"an empty image":      {product.Promotion{Image: dataURL("image/png", nil)}, product.ErrImage},
		"an image too large":  {product.Promotion{Image: dataURL("image/png", big)}, product.ErrImage},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := h.SetPromotion(ctx, participant.OwnerID, p.ID, c.in)
			require.ErrorIs(t, err, c.want)
		})
	}
	got, _, err := h.Product(ctx, p.ID)
	require.NoError(t, err)
	assert.Equal(t, product.Promotion{}, got.Promotion, "a refusal keeps nothing")

	for kind, data := range map[string][]byte{
		"image/jpeg": {0xff, 0xd8, 0xff, 0xe0}, "image/gif": []byte("GIF89a...."),
		"image/webp": []byte("RIFF\x00\x00\x00\x00WEBPVP8 "),
	} {
		_, err := h.SetPromotion(ctx, participant.OwnerID, p.ID, product.Promotion{Image: dataURL(kind, data)})
		require.NoError(t, err, kind)
	}
}

func TestPublish_NeedsAPromotionAndAProcessAndUnpublishStops(t *testing.T) {
	h := newHub(t)
	ctx := t.Context()
	p := h.product("crew")

	_, err := h.Publish(ctx, participant.OwnerID, p.ID)
	require.ErrorIs(t, err, product.ErrNotPublishable, "no promotion")
	_, err = h.SetPromotion(ctx, participant.OwnerID, p.ID, product.Promotion{Title: "Launch kit", Summary: "Hi"})
	require.NoError(t, err)
	_, err = h.Publish(ctx, participant.OwnerID, p.ID)
	require.ErrorIs(t, err, product.ErrNotPublishable, "no process")
	_, err = h.SetPromotion(ctx, participant.OwnerID, p.ID, product.Promotion{Title: "Launch kit"})
	require.NoError(t, err)
	review := h.process(p, "Review", "noor")
	_, err = h.Publish(ctx, participant.OwnerID, p.ID)
	require.ErrorIs(t, err, product.ErrNotPublishable, "no short intro")
	_, err = h.SetPromotion(ctx, participant.OwnerID, p.ID, product.Promotion{Title: "Launch kit", Summary: "Hi"})
	require.NoError(t, err)

	got, err := h.Publish(ctx, "mira", p.ID)
	require.NoError(t, err)
	assert.True(t, got.Published)
	h.open()
	kept, _, err := h.Product(ctx, p.ID)
	require.NoError(t, err)
	assert.True(t, kept.Published, "it is kept across a restart")

	_, err = h.SetPromotion(ctx, participant.OwnerID, p.ID, product.Promotion{Title: "Launch kit"})
	require.ErrorIs(t, err, product.ErrNotPublishable, "a published card keeps its title and short intro")
	require.ErrorIs(t, h.RemoveProcess(ctx, participant.OwnerID, review.ID), product.ErrPublished)

	got, err = h.Unpublish(ctx, participant.OwnerID, p.ID)
	require.NoError(t, err)
	assert.False(t, got.Published)
	require.NoError(t, h.RemoveProcess(ctx, participant.OwnerID, review.ID))
}

func TestChangeProduct_KeepsOrganizationPromotionAndPublication(t *testing.T) {
	h := newHub(t)
	ctx := t.Context()
	p := h.product("crew")
	h.process(p, "Review", "noor")
	_, err := h.SetPromotion(ctx, participant.OwnerID, p.ID, product.Promotion{Title: "T", Summary: "S"})
	require.NoError(t, err)
	_, err = h.Publish(ctx, participant.OwnerID, p.ID)
	require.NoError(t, err)

	h.orgs.join("beta")
	got, err := h.ChangeProduct(ctx, participant.OwnerID, p.ID, product.ProductDraft{Name: "Renamed", Manager: "mira"})
	require.NoError(t, err)
	assert.Equal(t, "acme", got.Organization, "a product never moves to another organization")
	assert.Equal(t, "T", got.Promotion.Title)
	assert.True(t, got.Published)
	kept, _, err := h.Product(ctx, p.ID)
	require.NoError(t, err)
	assert.Equal(t, got, kept)
}
