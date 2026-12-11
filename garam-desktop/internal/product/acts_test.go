package product_test

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
	participantsqlite "github.com/garamsh/garam/garam-desktop/internal/participant/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/product"
)

// stage is a product crew manages, where pair, which kai leads and zed
// is in, owns the process A, before B, and the final process F, and an
// item waits in each. noor is in crew and leads nothing; lee is in no
// group.
type stage struct {
	h            *hub
	p            product.Product
	a, b, f      product.Process
	spare        product.Process
	atA, atFinal product.Item
}

func newStage(t *testing.T) stage {
	t.Helper()
	h := newHub(t)
	ctx := t.Context()
	for _, bot := range []string{"zed", "lee"} {
		require.NoError(t, participantsqlite.New(h.db).Add(ctx, participant.Participant{
			ID: bot, Kind: participant.KindBot, Name: bot,
		}))
	}
	_, err := participant.NewService(participantsqlite.New(h.db), noDaemon{}).
		CreateGroup(ctx, participant.NewGroup{Name: "pair", Lead: "kai", Members: []string{"zed"}})
	require.NoError(t, err)
	s := stage{h: h, p: h.product("crew")}
	s.b = h.process(s.p, "B", "noor")
	s.a = h.process(s.p, "A", "pair", s.b.ID)
	s.f = h.process(s.p, "F", "pair")
	s.spare = h.process(s.p, "Spare", "noor")
	s.atA = h.item(s.a, "At A")
	s.atFinal = h.item(s.f, "At F")
	return s
}

func TestWhoActs(t *testing.T) {
	manager := []string{participant.OwnerID, "mira"}
	itemsAtA := []string{participant.OwnerID, "mira", "kai"}
	ops := map[string]struct {
		allowed []string
		do      func(s stage, actor string) error
	}{
		"change the product": {manager, func(s stage, actor string) error {
			_, err := s.h.ChangeProduct(s.h.t.Context(), actor, s.p.ID, product.ProductDraft{Name: "Ship", Manager: "crew"})
			return err
		}},
		"remove the product": {manager, func(s stage, actor string) error {
			return s.h.RemoveProduct(s.h.t.Context(), actor, s.p.ID)
		}},
		"add a process": {manager, func(s stage, actor string) error {
			_, err := s.h.AddProcess(s.h.t.Context(), actor, s.p.ID, product.ProcessDraft{Name: "C", Owner: "lee"})
			return err
		}},
		"change a process": {manager, func(s stage, actor string) error {
			_, err := s.h.ChangeProcess(s.h.t.Context(), actor, s.a.ID, product.ProcessDraft{Name: "A2", Owner: "lee"})
			return err
		}},
		"remove a process": {manager, func(s stage, actor string) error {
			return s.h.RemoveProcess(s.h.t.Context(), actor, s.spare.ID)
		}},
		"create an item": {itemsAtA, func(s stage, actor string) error {
			_, err := s.h.CreateItem(s.h.t.Context(), actor, "", product.ItemDraft{Process: s.a.ID, Title: "New"})
			return err
		}},
		"change an item": {itemsAtA, func(s stage, actor string) error {
			_, err := s.h.ChangeItem(s.h.t.Context(), actor, s.atA.ID, product.ItemDraft{Title: "Changed"})
			return err
		}},
		"hand an item on": {itemsAtA, func(s stage, actor string) error {
			_, err := s.h.HandOn(s.h.t.Context(), actor, "", s.atA.ID, []string{s.b.ID})
			return err
		}},
		"finish an item": {itemsAtA, func(s stage, actor string) error {
			_, err := s.h.Finish(s.h.t.Context(), actor, "", s.atFinal.ID)
			return err
		}},
	}
	actors := []string{participant.OwnerID, "mira", "kai", "noor", "zed", "lee", "crew", "nobody"}
	for name, op := range ops {
		for _, actor := range actors {
			t.Run(name+" as "+actor, func(t *testing.T) {
				s := newStage(t)

				err := op.do(s, actor)

				switch {
				case slices.Contains(op.allowed, actor):
					require.NoError(t, err)
				case actor == "crew" || actor == "nobody":
					require.ErrorIs(t, err, product.ErrActor, "a group acts only through its lead")
				default:
					require.ErrorIs(t, err, product.ErrNotAllowed)
				}
			})
		}
	}
}

func TestCreateProduct_IsTheOwners(t *testing.T) {
	h := newHub(t)
	draft := product.ProductDraft{Name: "Launch", Manager: "mira"}

	_, err := h.CreateProduct(t.Context(), participant.OwnerID, draft)
	require.NoError(t, err)
	_, err = h.CreateProduct(t.Context(), "mira", draft)
	require.ErrorIs(t, err, product.ErrNotAllowed)
	_, err = h.CreateProduct(t.Context(), "crew", draft)
	require.ErrorIs(t, err, product.ErrActor)
}
