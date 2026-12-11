package product_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
	participantsqlite "github.com/garamsh/garam/garam-desktop/internal/participant/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/product"
	"github.com/garamsh/garam/garam-desktop/internal/product/sqlite"
)

// woken is each wake asked, without its text, which wakeText's test
// reads.
func woken(asked []product.Wake) []product.Wake {
	plain := make([]product.Wake, 0, len(asked))
	for _, w := range asked {
		w.Text = ""
		plain = append(plain, w)
	}
	return plain
}

func TestHandOn_MovesAnItemAlongAChainToDone(t *testing.T) {
	h := newHub(t)
	ctx := t.Context()
	p := h.product(participant.OwnerID)
	c := h.process(p, "C", "kai")
	b := h.process(p, "B", "noor", c.ID)
	a := h.process(p, "A", "crew", b.ID)

	i := h.item(a, "Plan")
	h.now = start.Add(time.Minute)
	moved, err := h.HandOn(ctx, "mira", "task-1", i.ID, []string{b.ID})
	require.NoError(t, err)
	assert.Equal(t, b.ID, moved.Process)
	assert.Equal(t, product.StateOpen, moved.State)
	h.open()
	h.now = start.Add(2 * time.Minute)
	_, err = h.HandOn(ctx, "noor", "task-2", i.ID, []string{c.ID})
	require.NoError(t, err)
	_, err = h.HandOn(ctx, "kai", "task-3", i.ID, []string{c.ID})
	require.ErrorIs(t, err, product.ErrNotNext, "C is final")
	_, err = h.Finish(ctx, "noor", "task-2", i.ID)
	require.ErrorIs(t, err, product.ErrNotAllowed, "it is no longer noor's")
	h.now = start.Add(3 * time.Minute)
	done, err := h.Finish(ctx, "kai", "task-3", i.ID)
	require.NoError(t, err)

	assert.Equal(t, product.Item{
		ID: i.ID, Product: p.ID, Process: c.ID, Title: "Plan", Content: "what to do",
		State: product.StateDone, SubItems: []string{}, ChangedAt: start.Add(3 * time.Minute),
	}, done)
	h.open()
	got, moves := h.get(i.ID)
	assert.Equal(t, done, got)
	ids := []string{moves[0].ID, moves[1].ID, moves[2].ID}
	assert.Equal(t, []product.Move{
		{ID: ids[0], Item: i.ID, From: "", To: []string{a.ID}, By: participant.OwnerID, At: start, Woken: product.WokenTask},
		{ID: ids[1], Item: i.ID, From: a.ID, To: []string{b.ID}, By: "mira", At: start.Add(time.Minute), Woken: product.WokenTask},
		{ID: ids[2], Item: i.ID, From: b.ID, To: []string{c.ID}, By: "noor", At: start.Add(2 * time.Minute), Woken: product.WokenTask},
	}, moves)
	assert.Equal(t, []product.Wake{
		{ID: ids[0], Actor: participant.OwnerID, Task: "", From: "", To: "crew", Item: i.ID},
		{ID: ids[1], Actor: "mira", Task: "task-1", From: "crew", To: "noor", Item: i.ID},
		{ID: ids[2], Actor: "noor", Task: "task-2", From: "noor", To: "kai", Item: i.ID},
	}, woken(h.waker.asked), "the owners as the processes keep them, a group unresolved")
}

func TestHandOn_ABranchSplitsAndTheLastSubItemDoneOpensTheParent(t *testing.T) {
	h := newHub(t)
	ctx := t.Context()
	p := h.product(participant.OwnerID)
	shipped := h.process(p, "Shipped", "kai")
	design := h.process(p, "Design", "noor")
	build := h.process(p, "Build", "kai")
	plan := h.process(p, "Plan", "mira", design.ID, build.ID, shipped.ID)
	i := h.item(plan, "Feature")
	h.waker.asked = nil

	h.now = start.Add(time.Minute)
	parent, err := h.HandOn(ctx, "mira", "task-1", i.ID, []string{design.ID, build.ID})
	require.NoError(t, err)

	require.Len(t, parent.SubItems, 2)
	assert.Equal(t, product.Item{
		ID: i.ID, Product: p.ID, Process: plan.ID, Title: "Feature", Content: "what to do",
		State: product.StateWaiting, SubItems: parent.SubItems, ChangedAt: start.Add(time.Minute),
	}, parent)
	first, firstMoves := h.get(parent.SubItems[0])
	second, secondMoves := h.get(parent.SubItems[1])
	assert.Equal(t, product.Item{
		ID: first.ID, Product: p.ID, Process: design.ID, Parent: i.ID, Title: "Feature", Content: "what to do",
		State: product.StateOpen, SubItems: []string{}, ChangedAt: start.Add(time.Minute),
	}, first)
	assert.Equal(t, build.ID, second.Process)
	assert.Equal(t, i.ID, second.Parent)
	_, parentMoves := h.get(i.ID)
	assert.Equal(t, product.Move{
		ID: parentMoves[1].ID, Item: i.ID, From: plan.ID, To: []string{design.ID, build.ID}, By: "mira",
		At: start.Add(time.Minute), Woken: product.WokenNobody,
	}, parentMoves[1], "the parent's move wakes nobody")
	assert.Equal(t, []product.Move{{
		ID: firstMoves[0].ID, Item: first.ID, From: plan.ID, To: []string{design.ID}, By: "mira",
		At: start.Add(time.Minute), Woken: product.WokenTask,
	}}, firstMoves)
	assert.Equal(t, []product.Wake{
		{ID: firstMoves[0].ID, Actor: "mira", Task: "task-1", From: "mira", To: "noor", Item: first.ID},
		{ID: secondMoves[0].ID, Actor: "mira", Task: "task-1", From: "mira", To: "kai", Item: second.ID},
	}, woken(h.waker.asked), "each sub-item's owner is woken once")
	_, err = h.HandOn(ctx, "mira", "task-1", i.ID, []string{shipped.ID})
	require.ErrorIs(t, err, product.ErrWaiting)

	h.waker.asked = nil
	_, err = h.Finish(ctx, "noor", "task-2", first.ID)
	require.NoError(t, err)
	parent, _ = h.get(i.ID)
	assert.Equal(t, product.StateWaiting, parent.State, "one sub-item is not done")
	assert.Empty(t, h.waker.asked)

	h.now = start.Add(2 * time.Minute)
	_, err = h.Finish(ctx, "kai", "task-3", second.ID)
	require.NoError(t, err)
	parent, parentMoves = h.get(i.ID)
	assert.Equal(t, product.StateOpen, parent.State, "the join")
	assert.Equal(t, plan.ID, parent.Process)
	join := parentMoves[len(parentMoves)-1]
	assert.Equal(t, product.Move{
		ID: join.ID, Item: i.ID, From: build.ID, To: []string{plan.ID}, By: "kai", At: start.Add(2 * time.Minute),
		Woken: product.WokenTask,
	}, join)
	assert.Equal(t, []product.Wake{
		{ID: join.ID, Actor: "kai", Task: "task-3", From: "kai", To: "mira", Item: i.ID},
	}, woken(h.waker.asked), "one wake, from the last sub-item's owner to the parent's")

	_, err = h.HandOn(ctx, "mira", "task-4", i.ID, []string{shipped.ID})
	require.NoError(t, err)
	done, err := h.Finish(ctx, "kai", "task-5", i.ID)
	require.NoError(t, err)
	assert.Equal(t, product.StateDone, done.State)
	assert.Equal(t, []string{first.ID, second.ID}, done.SubItems)
}

func TestHandOn_SplitsSubItemsInTurn(t *testing.T) {
	h := newHub(t)
	ctx := t.Context()
	p := h.product(participant.OwnerID)
	end := h.process(p, "End", "kai")
	d := h.process(p, "D", "kai")
	e := h.process(p, "E", "noor")
	y := h.process(p, "Y", "noor")
	b := h.process(p, "B", "mira", d.ID, e.ID, y.ID)
	c := h.process(p, "C", "kai")
	a := h.process(p, "A", participant.OwnerID, b.ID, c.ID, end.ID)
	i := h.item(a, "Feature")
	act := func(do func() (product.Item, error)) product.Item {
		t.Helper()
		got, err := do()
		require.NoError(t, err)
		return got
	}

	parent := act(func() (product.Item, error) {
		return h.HandOn(ctx, participant.OwnerID, "", i.ID, []string{b.ID, c.ID})
	})
	bSub, cSub := parent.SubItems[0], parent.SubItems[1]
	middle := act(func() (product.Item, error) { return h.HandOn(ctx, "mira", "", bSub, []string{d.ID, e.ID}) })
	assert.Equal(t, product.StateWaiting, middle.State)
	act(func() (product.Item, error) { return h.Finish(ctx, "kai", "", middle.SubItems[0]) })
	middle, _ = h.get(bSub)
	assert.Equal(t, product.StateWaiting, middle.State)
	act(func() (product.Item, error) { return h.Finish(ctx, "noor", "", middle.SubItems[1]) })
	middle, _ = h.get(bSub)
	assert.Equal(t, product.StateOpen, middle.State, "the sub-item's own join")
	assert.Equal(t, b.ID, middle.Process)
	parent, _ = h.get(i.ID)
	assert.Equal(t, product.StateWaiting, parent.State, "the parent still waits on both")

	_, err := h.Finish(ctx, "mira", "", bSub)
	require.ErrorIs(t, err, product.ErrNotFinal)
	act(func() (product.Item, error) { return h.HandOn(ctx, "mira", "", bSub, []string{y.ID}) })
	act(func() (product.Item, error) { return h.Finish(ctx, "noor", "", bSub) })
	parent, _ = h.get(i.ID)
	assert.Equal(t, product.StateWaiting, parent.State)
	act(func() (product.Item, error) { return h.Finish(ctx, "kai", "", cSub) })
	parent, _ = h.get(i.ID)
	assert.Equal(t, product.StateOpen, parent.State)

	act(func() (product.Item, error) { return h.HandOn(ctx, participant.OwnerID, "", i.ID, []string{end.ID}) })
	done := act(func() (product.Item, error) { return h.Finish(ctx, "kai", "", i.ID) })
	assert.Equal(t, product.StateDone, done.State)

	require.NoError(t, h.RemoveProduct(ctx, participant.OwnerID, p.ID), "sub-items and their moves go too")
	left, err := h.Items(ctx, product.Filter{})
	require.NoError(t, err)
	assert.Empty(t, left)
}

func TestItem_DoneRefusesChangeAndHandOn(t *testing.T) {
	h := newHub(t)
	ctx := t.Context()
	p := h.product(participant.OwnerID)
	end := h.process(p, "End", "kai")
	i := h.item(end, "Plan")
	done, err := h.Finish(ctx, participant.OwnerID, "", i.ID)
	require.NoError(t, err)
	// A process added after it ended, so that a hand-on is otherwise
	// allowed.
	again := h.process(p, "Again", "kai")
	_, err = h.ChangeProcess(ctx, participant.OwnerID, end.ID, product.ProcessDraft{Name: "End", Owner: "kai", Next: []string{again.ID}})
	require.NoError(t, err)

	_, err = h.ChangeItem(ctx, participant.OwnerID, i.ID, product.ItemDraft{Title: "Plan v2"})
	require.ErrorIs(t, err, product.ErrDone)
	_, err = h.HandOn(ctx, participant.OwnerID, "", i.ID, []string{again.ID})
	require.ErrorIs(t, err, product.ErrDone)
	_, err = h.Finish(ctx, participant.OwnerID, "", i.ID)
	require.ErrorIs(t, err, product.ErrDone)
	got, _ := h.get(i.ID)
	assert.Equal(t, done, got)
}

func TestHandOn_OnlyToNextProcesses(t *testing.T) {
	h := newHub(t)
	ctx := t.Context()
	p := h.product(participant.OwnerID)
	b := h.process(p, "B", "kai")
	a := h.process(p, "A", "noor", b.ID)
	i := h.item(a, "Plan")

	for name, next := range map[string][]string{
		"none":               {},
		"the process itself": {a.ID},
		"a process not next": {h.process(p, "C", "kai").ID},
		"no process":         {"none"},
		"one next, one not":  {b.ID, "none"},
	} {
		_, err := h.HandOn(ctx, participant.OwnerID, "", i.ID, next)
		require.ErrorIs(t, err, product.ErrNotNext, name)
	}
	moved, err := h.HandOn(ctx, participant.OwnerID, "", i.ID, []string{b.ID, b.ID})
	require.NoError(t, err)
	assert.Equal(t, b.ID, moved.Process, "a next process named twice is one")
	assert.Empty(t, moved.SubItems)
	_, err = h.HandOn(ctx, participant.OwnerID, "", "none", []string{b.ID})
	require.ErrorIs(t, err, product.ErrUnknownItem)
}

func TestWake_HeldDeniedOrFailedStillMovesTheItem(t *testing.T) {
	down := errors.New("down")
	for name, c := range map[string]struct {
		answer product.Woken
		err    error
		want   product.Woken
	}{
		"held":            {answer: product.WokenHeld, want: product.WokenHeld},
		"denied":          {answer: product.WokenDenied, want: product.WokenDenied},
		"a person":        {answer: product.WokenNotified, want: product.WokenNotified},
		"nobody":          {answer: product.WokenNobody, want: product.WokenNobody},
		"a waker's error": {err: down, want: ""},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHub(t)
			p := h.product(participant.OwnerID)
			b := h.process(p, "B", "kai")
			a := h.process(p, "A", "noor", b.ID)
			i := h.item(a, "Plan")
			h.waker.answer = func(product.Wake) (product.Woken, error) { return c.answer, c.err }

			moved, err := h.HandOn(t.Context(), "noor", "task-1", i.ID, []string{b.ID})

			require.NoError(t, err)
			assert.Equal(t, b.ID, moved.Process)
			_, moves := h.get(i.ID)
			assert.Equal(t, c.want, moves[1].Woken)
		})
	}
}

// killed is a repository whose answers from the waker are lost, as an
// app killed between keeping a move and keeping its wake's outcome.
type killed struct {
	product.Repository
}

func (killed) Woke(context.Context, string, product.Woken) error { return errors.New("killed") }

func TestResume_AsksAgainOnceTheWakesNeverAnswered(t *testing.T) {
	h := newHub(t)
	ctx := t.Context()
	p := h.product(participant.OwnerID)
	b := h.process(p, "B", "kai")
	a := h.process(p, "A", "noor", b.ID)
	answered := h.item(a, "Answered")
	h.waker.answer = func(product.Wake) (product.Woken, error) { return "", errors.New("down") }
	lost := h.item(a, "Lost")
	_, firstMoves := h.get(lost.ID)
	h.waker.answer = nil
	h.Service = product.NewService(killed{sqlite.New(h.db)},
		participant.NewService(participantsqlite.New(h.db), noDaemon{}), h.orgs, h.waker,
		func() time.Time { return h.now })
	_, err := h.HandOn(ctx, "noor", "task-1", lost.ID, []string{b.ID})
	require.NoError(t, err)
	_, moves := h.get(lost.ID)
	assert.Equal(t, product.Woken(""), moves[1].Woken)
	h.waker.asked = nil

	h.open()
	require.NoError(t, h.Resume(ctx))

	assert.Equal(t, []product.Wake{
		{ID: firstMoves[0].ID, Actor: participant.OwnerID, To: "noor", Item: lost.ID},
		{ID: moves[1].ID, Actor: "noor", Task: "task-1", From: "noor", To: "kai", Item: lost.ID},
	}, woken(h.waker.asked), "under the same IDs, the first first")
	assert.NotEmpty(t, h.waker.asked[1].Text)
	_, moves = h.get(lost.ID)
	assert.Equal(t, []product.Woken{product.WokenTask, product.WokenTask}, []product.Woken{moves[0].Woken, moves[1].Woken})
	h.waker.asked = nil
	h.open()
	require.NoError(t, h.Resume(ctx))
	assert.Empty(t, h.waker.asked, "an answered wake is not asked again")
	_, answeredMoves := h.get(answered.ID)
	assert.Equal(t, product.WokenTask, answeredMoves[0].Woken)
}

func TestResume_ReportsAWakeItCouldNotAsk(t *testing.T) {
	h := newHub(t)
	p := h.product(participant.OwnerID)
	h.waker.answer = func(product.Wake) (product.Woken, error) { return "", errors.New("down") }
	i := h.item(h.process(p, "A", "noor"), "Plan")
	h.waker.asked = nil

	err := h.Resume(t.Context())

	require.ErrorContains(t, err, "down")
	require.Len(t, h.waker.asked, 1, "asked once at each pass")
	_, moves := h.get(i.ID)
	assert.Equal(t, product.Woken(""), moves[0].Woken)
}

func TestAct_FromATaskTheWakerRefusesKeepsNothingAndWakesNobody(t *testing.T) {
	h := newHub(t)
	ctx := t.Context()
	p := h.product(participant.OwnerID)
	end := h.process(p, "End", "noor")
	start := h.process(p, "Start", "noor", end.ID)
	plan := h.item(start, "Plan")
	notes := h.item(end, "Notes")
	h.waker.asked = nil
	h.waker.refuses = "outside"
	draft := product.ItemDraft{Process: start.ID, Title: "Extra", Content: "more"}

	_, err := h.CreateItem(ctx, "noor", "outside", draft)
	assert.ErrorIs(t, err, errNoTask)
	_, err = h.HandOn(ctx, "noor", "outside", plan.ID, []string{end.ID})
	assert.ErrorIs(t, err, errNoTask)
	_, err = h.Finish(ctx, "noor", "outside", notes.ID)
	assert.ErrorIs(t, err, errNoTask)

	all, err := h.Items(ctx, product.Filter{Product: p.ID})
	require.NoError(t, err)
	assert.Len(t, all, 2, "no item is created")
	kept, moves := h.get(plan.ID)
	assert.Equal(t, start.ID, kept.Process, "the item does not move")
	assert.Len(t, moves, 1)
	kept, _ = h.get(notes.ID)
	assert.Equal(t, product.StateOpen, kept.State, "the item is not finished")
	assert.Empty(t, h.waker.asked, "nobody is woken")

	_, err = h.CreateItem(ctx, "noor", "task-1", draft)
	require.NoError(t, err, "the control: from another task each goes")
	_, err = h.HandOn(ctx, "noor", "task-1", plan.ID, []string{end.ID})
	require.NoError(t, err)
	_, err = h.Finish(ctx, "noor", "task-1", notes.ID)
	require.NoError(t, err)
	assert.Len(t, h.waker.asked, 2, "the creation and the hand-on")
}

func TestItem_AHeldWakeReadsWhatTheOwnerMadeOfIt(t *testing.T) {
	for name, answer := range map[string]product.Woken{
		"approved": product.WokenTask,
		"refused":  product.WokenDenied,
	} {
		t.Run(name, func(t *testing.T) {
			h := newHub(t)
			p := h.product(participant.OwnerID)
			b := h.process(p, "B", "kai")
			a := h.process(p, "A", "noor", b.ID)
			i := h.item(a, "Plan")
			h.waker.answer = func(product.Wake) (product.Woken, error) { return product.WokenHeld, nil }
			_, err := h.HandOn(t.Context(), "noor", "task-1", i.ID, []string{b.ID})
			require.NoError(t, err)
			_, moves := h.get(i.ID)
			require.Equal(t, product.WokenHeld, moves[1].Woken, "held until the owner answers")

			h.waker.outcomes[moves[1].ID] = answer
			_, moves = h.get(i.ID)
			assert.Equal(t, []product.Woken{product.WokenTask, answer}, []product.Woken{moves[0].Woken, moves[1].Woken})

			delete(h.waker.outcomes, moves[1].ID)
			h.open()
			_, moves = h.get(i.ID)
			assert.Equal(t, answer, moves[1].Woken, "kept once read, so the waker is not asked again")
		})
	}
}

func TestRemoveProduct_WithdrawsTheWakesAboutEachOfItsItems(t *testing.T) {
	h := newHub(t)
	ctx := t.Context()
	p := h.product(participant.OwnerID)
	b := h.process(p, "B", "kai")
	c := h.process(p, "C", "kai")
	a := h.process(p, "A", "noor", b.ID, c.ID)
	plan := h.item(a, "Plan")
	split, err := h.HandOn(ctx, participant.OwnerID, "", plan.ID, []string{b.ID, c.ID})
	require.NoError(t, err)
	require.Len(t, split.SubItems, 2)
	other := h.product(participant.OwnerID)
	h.item(h.process(other, "D", "kai"), "Elsewhere")

	require.NoError(t, h.RemoveProduct(ctx, participant.OwnerID, p.ID))

	assert.ElementsMatch(t, append([]string{plan.ID}, split.SubItems...), h.waker.withdrawn,
		"its items and sub-items, and no other product's")
}

func TestWake_TextNamesTheItemAndTheTools(t *testing.T) {
	h := newHub(t)
	p := h.product(participant.OwnerID)
	end := h.process(p, "End", "kai")
	review := h.process(p, "Review", "noor", end.ID)
	i := h.item(review, "Plan")
	_, err := h.HandOn(t.Context(), "noor", "", i.ID, []string{end.ID})
	require.NoError(t, err)

	created, handed := h.waker.asked[0].Text, h.waker.asked[1].Text
	for _, want := range []string{`"Plan" (id ` + i.ID, `"Launch" (id ` + p.ID, `"Review" (id ` + review.ID,
		"read_item", "hand_on_item", `"End" (id ` + end.ID} {
		assert.Contains(t, created, want)
	}
	for _, want := range []string{`from the process "Review"`, `"End" (id ` + end.ID, "final", "finish_item"} {
		assert.Contains(t, handed, want)
	}
}
