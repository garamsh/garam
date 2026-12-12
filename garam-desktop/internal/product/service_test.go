package product_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	participantsqlite "github.com/garamsh/garam/garam-desktop/internal/participant/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/product"
	"github.com/garamsh/garam/garam-desktop/internal/product/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

var start = time.Date(2026, time.December, 11, 10, 0, 0, 0, time.UTC)

type noDaemon struct{ participant.Bots }

// waker records each wake it is asked and answers with answer, which
// outcomes keeps as what the wake has come to. It lets an actor act
// from a task unless refuses names the task, and records the items
// whose wakes it was told to withdraw.
type waker struct {
	asked     []product.Wake
	answer    func(product.Wake) (product.Woken, error)
	refuses   string
	outcomes  map[string]product.Woken
	withdrawn []string
}

var errNoTask = errors.New("not a task the hub gave")

func (w *waker) Acts(_ context.Context, _, task string) error {
	if task != "" && task == w.refuses {
		return errNoTask
	}
	return nil
}

func (w *waker) Wake(_ context.Context, wake product.Wake) (product.Woken, error) {
	w.asked = append(w.asked, wake)
	woken, err := product.WokenTask, error(nil)
	if w.answer != nil {
		woken, err = w.answer(wake)
	}
	if err == nil {
		if w.outcomes == nil {
			w.outcomes = map[string]product.Woken{}
		}
		w.outcomes[wake.ID] = woken
	}
	return woken, err
}

func (w *waker) Outcome(_ context.Context, id string) (product.Woken, error) {
	woken, ok := w.outcomes[id]
	if !ok {
		return "", fmt.Errorf("no wake %q", id)
	}
	return woken, nil
}

func (w *waker) Withdraw(_ context.Context, items []string) error {
	w.withdrawn = append(w.withdrawn, items...)
	return nil
}

// orgs is the organizations the PC joined and the one the app works in.
type orgs struct {
	current string
	joined  []string
}

func (o *orgs) Current(context.Context) (string, error) { return o.current, nil }

func (o *orgs) Joined(context.Context) ([]string, error) { return o.joined, nil }

// join joins id and makes it current.
func (o *orgs) join(id string) {
	o.joined = append(o.joined, id)
	o.current = id
}

// hub is products over a hub.db that outlives a run of the app, with
// the owner, the bots mira, noor and kai, and the group crew, which
// mira leads and noor is in.
type hub struct {
	t     *testing.T
	path  string
	db    *sql.DB
	now   time.Time
	waker *waker
	orgs  *orgs
	product.Service
}

func newHub(t *testing.T) *hub {
	t.Helper()
	h := &hub{t: t, path: filepath.Join(t.TempDir(), "hub.db"), now: start, waker: &waker{}, orgs: &orgs{current: "acme", joined: []string{"acme"}}}
	h.open()
	ctx := context.Background()
	participants := participant.NewService(participantsqlite.New(h.db), noDaemon{})
	require.NoError(t, participants.EnsureOwner(ctx, "Noor"))
	for _, bot := range []string{"mira", "noor", "kai"} {
		require.NoError(t, participantsqlite.New(h.db).Add(ctx, participant.Participant{
			ID: bot, Kind: participant.KindBot, Name: bot,
		}))
	}
	_, err := participants.CreateGroup(ctx, participant.NewGroup{Name: "crew", Lead: "mira", Members: []string{"noor"}})
	require.NoError(t, err)
	return h
}

// open starts the app over the hub's database, closing the last run.
func (h *hub) open() {
	h.t.Helper()
	if h.db != nil {
		require.NoError(h.t, h.db.Close())
	}
	db, err := store.Open(context.Background(), h.path)
	require.NoError(h.t, err)
	h.t.Cleanup(func() { _ = db.Close() })
	h.db = db
	h.Service = product.NewService(sqlite.New(db),
		participant.NewService(participantsqlite.New(db), noDaemon{}), h.orgs, h.waker,
		func() time.Time { return h.now })
}

// product creates a product managed by manager, as the owner.
func (h *hub) product(manager string) product.Product {
	h.t.Helper()
	p, err := h.CreateProduct(h.t.Context(), participant.OwnerID, product.ProductDraft{Name: "Launch", Manager: manager})
	require.NoError(h.t, err)
	return p
}

// process adds a process of p owned by owner, before next, as the
// owner.
func (h *hub) process(p product.Product, name, owner string, next ...string) product.Process {
	h.t.Helper()
	process, err := h.AddProcess(h.t.Context(), participant.OwnerID, p.ID,
		product.ProcessDraft{Name: name, Owner: owner, Next: next})
	require.NoError(h.t, err)
	return process
}

// item creates an item in the process, as the owner.
func (h *hub) item(at product.Process, title string) product.Item {
	h.t.Helper()
	i, err := h.CreateItem(h.t.Context(), participant.OwnerID, "", product.ItemDraft{
		Process: at.ID, Title: title, Content: "what to do",
	})
	require.NoError(h.t, err)
	return i
}

// get reads the item id with its moves.
func (h *hub) get(id string) (product.Item, []product.Move) {
	h.t.Helper()
	i, moves, err := h.Item(h.t.Context(), id)
	require.NoError(h.t, err)
	return i, moves
}

func TestProduct_IsKeptChangedAndRemovedAcrossARestart(t *testing.T) {
	h := newHub(t)
	ctx := t.Context()

	p, err := h.CreateProduct(ctx, participant.OwnerID, product.ProductDraft{Name: "  Launch ", Manager: "crew"})
	require.NoError(t, err)
	assert.Equal(t, product.Product{ID: p.ID, Name: "Launch", Manager: "crew", Organization: "acme"}, p)
	other := h.product("kai")
	review := h.process(p, "Review", "noor")
	draft := h.process(p, "Draft", "crew", review.ID)

	h.open()
	all, err := h.Products(ctx)
	require.NoError(t, err)
	assert.Equal(t, []product.Product{p, other}, all)
	got, processes, err := h.Product(ctx, p.ID)
	require.NoError(t, err)
	assert.Equal(t, p, got)
	assert.Equal(t, []product.Process{
		{ID: review.ID, Product: p.ID, Name: "Review", Owner: "noor", Next: []string{}},
		{ID: draft.ID, Product: p.ID, Name: "Draft", Owner: "crew", Next: []string{review.ID}},
	}, processes)

	changed, err := h.ChangeProduct(ctx, "mira", p.ID, product.ProductDraft{Name: "Ship", Manager: "kai"})
	require.NoError(t, err)
	assert.Equal(t, product.Product{ID: p.ID, Name: "Ship", Manager: "kai", Organization: "acme"}, changed)
	changedProcess, err := h.ChangeProcess(ctx, "kai", review.ID,
		product.ProcessDraft{Name: "Check", Owner: "mira", Next: []string{draft.ID, draft.ID}})
	require.NoError(t, err)
	assert.Equal(t, []string{draft.ID}, changedProcess.Next, "a next process is named once")

	h.open()
	_, processes, err = h.Product(ctx, p.ID)
	require.NoError(t, err)
	assert.Equal(t, product.Process{ID: review.ID, Product: p.ID, Name: "Check", Owner: "mira", Next: []string{draft.ID}},
		processes[0])
	i := h.item(draft, "Plan")
	_, err = h.HandOn(ctx, participant.OwnerID, "", i.ID, []string{review.ID})
	require.NoError(t, err)

	require.NoError(t, h.RemoveProduct(ctx, "kai", p.ID))
	h.open()
	_, _, err = h.Product(ctx, p.ID)
	require.ErrorIs(t, err, product.ErrUnknownProduct)
	_, _, err = h.Item(ctx, i.ID)
	require.ErrorIs(t, err, product.ErrUnknownItem)
	all, err = h.Products(ctx)
	require.NoError(t, err)
	assert.Equal(t, []product.Product{other}, all)
	left, err := h.Items(ctx, product.Filter{})
	require.NoError(t, err)
	assert.Empty(t, left)
}

func TestProduct_NeedsAManagerThatResolves(t *testing.T) {
	h := newHub(t)
	ctx := t.Context()
	kept := h.product("mira")

	for name, c := range map[string]struct {
		draft product.ProductDraft
		want  error
	}{
		"no manager":            {product.ProductDraft{Name: "Launch"}, product.ErrManager},
		"no participant":        {product.ProductDraft{Name: "Launch", Manager: "nobody"}, product.ErrManager},
		"no name":               {product.ProductDraft{Name: " ", Manager: "mira"}, product.ErrName},
		"a name too long":       {product.ProductDraft{Name: strings.Repeat("가", product.MaxNameRunes+1), Manager: "mira"}, product.ErrName},
		"a control in the name": {product.ProductDraft{Name: "Launch\x1b", Manager: "mira"}, product.ErrEncoding},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := h.CreateProduct(ctx, participant.OwnerID, c.draft)
			require.ErrorIs(t, err, c.want)
			_, err = h.ChangeProduct(ctx, participant.OwnerID, kept.ID, c.draft)
			require.ErrorIs(t, err, c.want)
		})
	}
	for _, manager := range []string{participant.OwnerID, "kai", "crew"} {
		_, err := h.CreateProduct(ctx, participant.OwnerID, product.ProductDraft{Name: "Launch", Manager: manager})
		require.NoError(t, err, "a person, a bot or a group manages")
	}
	got, _, err := h.Product(ctx, kept.ID)
	require.NoError(t, err)
	assert.Equal(t, kept, got, "a refused change keeps nothing")
}

func TestProcess_NeedsAnOwnerAndNextOfItsProductButItself(t *testing.T) {
	h := newHub(t)
	ctx := t.Context()
	p := h.product("mira")
	a := h.process(p, "A", "noor")
	elsewhere := h.process(h.product("mira"), "Elsewhere", "noor")

	for name, c := range map[string]struct {
		draft product.ProcessDraft
		want  error
	}{
		"no owner":               {product.ProcessDraft{Name: "B"}, product.ErrOwner},
		"an owner that is none":  {product.ProcessDraft{Name: "B", Owner: "nobody"}, product.ErrOwner},
		"no name":                {product.ProcessDraft{Owner: "noor"}, product.ErrName},
		"a process of another":   {product.ProcessDraft{Name: "B", Owner: "noor", Next: []string{elsewhere.ID}}, product.ErrNext},
		"a process that is none": {product.ProcessDraft{Name: "B", Owner: "noor", Next: []string{"none"}}, product.ErrNext},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := h.AddProcess(ctx, participant.OwnerID, p.ID, c.draft)
			require.ErrorIs(t, err, c.want)
			_, err = h.ChangeProcess(ctx, participant.OwnerID, a.ID, c.draft)
			require.ErrorIs(t, err, c.want)
		})
	}
	_, err := h.ChangeProcess(ctx, participant.OwnerID, a.ID, product.ProcessDraft{Name: "A", Owner: "noor", Next: []string{a.ID}})
	require.ErrorIs(t, err, product.ErrNext, "a process is not its own next")
	_, err = h.AddProcess(ctx, participant.OwnerID, "none", product.ProcessDraft{Name: "B", Owner: "noor"})
	require.ErrorIs(t, err, product.ErrUnknownProduct)

	t.Run("a cycle through other processes is kept", func(t *testing.T) {
		b := h.process(p, "B", "kai", a.ID)
		_, err := h.ChangeProcess(ctx, participant.OwnerID, a.ID, product.ProcessDraft{Name: "A", Owner: "noor", Next: []string{b.ID}})
		require.NoError(t, err)
		_, processes, err := h.Product(ctx, p.ID)
		require.NoError(t, err)
		assert.Equal(t, []string{b.ID}, processes[0].Next)
		assert.Equal(t, []string{a.ID}, processes[1].Next)
	})
	_, processes, err := h.Product(ctx, p.ID)
	require.NoError(t, err)
	assert.Len(t, processes, 2, "a refused process is not kept")
}

func TestRemoveProcess_OnlyWhileItHoldsNoItemAndIsNoNext(t *testing.T) {
	h := newHub(t)
	ctx := t.Context()
	p := h.product("mira")
	b := h.process(p, "B", "kai")
	a := h.process(p, "A", "noor", b.ID)
	i := h.item(a, "Plan")

	require.ErrorIs(t, h.RemoveProcess(ctx, participant.OwnerID, b.ID), product.ErrInUse, "A names it next")
	require.ErrorIs(t, h.RemoveProcess(ctx, participant.OwnerID, a.ID), product.ErrInUse, "it holds an item")
	_, err := h.HandOn(ctx, participant.OwnerID, "", i.ID, []string{b.ID})
	require.NoError(t, err)

	require.NoError(t, h.RemoveProcess(ctx, participant.OwnerID, a.ID), "its item moved on")
	require.ErrorIs(t, h.RemoveProcess(ctx, participant.OwnerID, "none"), product.ErrUnknownProcess)
	_, processes, err := h.Product(ctx, p.ID)
	require.NoError(t, err)
	assert.Equal(t, []product.Process{b}, processes)
}

func TestItem_RefusesWhatItCannotKeep(t *testing.T) {
	h := newHub(t)
	ctx := t.Context()
	p := h.product("mira")
	a := h.process(p, "A", "noor")
	kept := h.item(a, "Plan")

	for name, c := range map[string]struct {
		draft product.ItemDraft
		want  error
	}{
		"no title":               {product.ItemDraft{Title: " "}, product.ErrTitle},
		"a title too long":       {product.ItemDraft{Title: strings.Repeat("가", document.MaxTitleRunes+1)}, product.ErrTitle},
		"content over the limit": {product.ItemDraft{Title: "Plan", Content: strings.Repeat("x", document.MaxContentBytes+1)}, product.ErrTooLarge},
		"content not UTF-8":      {product.ItemDraft{Title: "Plan", Content: "\xff"}, product.ErrEncoding},
		"a control character":    {product.ItemDraft{Title: "Plan", Content: "a\x00b"}, product.ErrEncoding},
	} {
		t.Run(name, func(t *testing.T) {
			d := c.draft
			d.Process = a.ID
			_, err := h.CreateItem(ctx, participant.OwnerID, "", d)
			require.ErrorIs(t, err, c.want)
			_, err = h.ChangeItem(ctx, participant.OwnerID, kept.ID, d)
			require.ErrorIs(t, err, c.want)
		})
	}
	_, err := h.CreateItem(ctx, participant.OwnerID, "", product.ItemDraft{Process: "none", Title: "Plan"})
	require.ErrorIs(t, err, product.ErrUnknownProcess)
	_, err = h.CreateItem(ctx, participant.OwnerID, "", product.ItemDraft{
		Product: h.product("mira").ID, Process: a.ID, Title: "Plan",
	})
	require.ErrorIs(t, err, product.ErrUnknownProcess, "a process of another product")

	large, err := h.CreateItem(ctx, participant.OwnerID, "", product.ItemDraft{
		Product: p.ID, Process: a.ID, Title: "Large", Content: strings.Repeat("x\t\r\n", document.MaxContentBytes/4),
	})
	require.NoError(t, err)
	changed, err := h.ChangeItem(ctx, "noor", large.ID, product.ItemDraft{Process: "ignored", Title: " Small ", Content: "less"})
	require.NoError(t, err)
	assert.Equal(t, product.Item{
		ID: large.ID, Product: p.ID, Process: a.ID, Title: "Small", Content: "less",
		State: product.StateOpen, SubItems: []string{}, ChangedAt: start,
	}, changed)
	got, _ := h.get(kept.ID)
	assert.Equal(t, kept, got, "a refused change keeps nothing")
}

func TestItems_PicksByProductProcessStateAndOwner(t *testing.T) {
	h := newHub(t)
	ctx := t.Context()
	p := h.product(participant.OwnerID)
	done := h.process(p, "Done", "kai")
	byCrew := h.process(p, "Crew's", "crew", done.ID)
	byMira := h.process(p, "Mira's", "mira", done.ID)
	first := h.item(byCrew, "First")
	second := h.item(byMira, "Second")
	third := h.item(byMira, "Third")
	_, err := h.HandOn(ctx, participant.OwnerID, "", third.ID, []string{done.ID})
	require.NoError(t, err)
	third, err = h.Finish(ctx, participant.OwnerID, "", third.ID)
	require.NoError(t, err)
	elsewhere := h.item(h.process(h.product("kai"), "Elsewhere", "mira"), "Elsewhere")

	for name, c := range map[string]struct {
		filter product.Filter
		want   []product.Item
	}{
		"every item":           {product.Filter{}, []product.Item{first, second, third, elsewhere}},
		"a product":            {product.Filter{Product: p.ID}, []product.Item{first, second, third}},
		"a process":            {product.Filter{Process: byMira.ID}, []product.Item{second}},
		"open":                 {product.Filter{Product: p.ID, State: product.StateOpen}, []product.Item{first, second}},
		"done":                 {product.Filter{State: product.StateDone}, []product.Item{third}},
		"a lead's":             {product.Filter{Owner: "mira", State: product.StateOpen}, []product.Item{first, second, elsewhere}},
		"a group's":            {product.Filter{Owner: "crew"}, []product.Item{first}},
		"a member's, not lead": {product.Filter{Owner: "noor"}, []product.Item{}},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := h.Items(ctx, c.filter)
			require.NoError(t, err)
			assert.Equal(t, c.want, got)
		})
	}
	_, err = h.Items(ctx, product.Filter{State: "lost"})
	require.ErrorIs(t, err, product.ErrState)
}
