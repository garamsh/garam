package app_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/product"
)

// waking answers each wake with woken and keeps what it was asked.
type waking struct {
	message.Service
	woken message.Woken
	asked []message.Wake
}

func (w *waking) Wake(_ context.Context, wake message.Wake) (message.Woken, error) {
	w.asked = append(w.asked, wake)
	return w.woken, nil
}

func TestWaker_AsksTheHubsMessagesAndAnswersWhatTheWakeCameTo(t *testing.T) {
	wake := product.Wake{
		ID: "move", Actor: "mira", Task: "task", From: "mira", To: "crew", Item: "draft", Text: "yours now",
	}
	for woken, want := range map[message.Woken]product.Woken{
		message.WokenTask:     product.WokenTask,
		message.WokenNotified: product.WokenNotified,
		message.WokenHeld:     product.WokenHeld,
		message.WokenDenied:   product.WokenDenied,
		message.WokenNobody:   product.WokenNobody,
	} {
		messages := &waking{woken: woken}

		got, err := app.Waker{Messages: messages}.Wake(t.Context(), wake)

		require.NoError(t, err)
		assert.Equal(t, want, got)
		assert.Equal(t, []message.Wake{{
			ID: "move", Actor: "mira", Task: "task", From: "mira", To: "crew", Item: "draft", Text: "yours now",
		}}, messages.asked)
	}
	_, err := app.Waker{Messages: &waking{woken: "lost"}}.Wake(t.Context(), wake)
	assert.Error(t, err, "an outcome the waker does not know")
}

// deciding is the hub's messages as the waker asks them of a move's
// task, a held wake and the items going.
type deciding struct {
	message.Service
	inHand    [2]string
	refused   []string
	outcome   message.Woken
	outcomeOf string
}

func (d *deciding) InHand(_ context.Context, who, task string) error {
	d.inHand = [2]string{who, task}
	return message.ErrNoTask
}

func (d *deciding) Outcome(_ context.Context, id string) (message.Woken, error) {
	d.outcomeOf = id
	return d.outcome, nil
}

func (d *deciding) RefuseHandOffs(_ context.Context, items []string) error {
	d.refused = items
	return nil
}

func TestWaker_ChecksTheTaskReadsAHeldWakeAndWithdrawsTheItemsWakes(t *testing.T) {
	messages := &deciding{outcome: message.WokenDenied}
	waker := app.Waker{Messages: messages}

	assert.ErrorIs(t, waker.Acts(t.Context(), "mira", "outside"), message.ErrNoTask)
	assert.Equal(t, [2]string{"mira", "outside"}, messages.inHand)
	got, err := waker.Outcome(t.Context(), "move")
	require.NoError(t, err)
	assert.Equal(t, product.WokenDenied, got)
	assert.Equal(t, "move", messages.outcomeOf)
	require.NoError(t, waker.Withdraw(t.Context(), []string{"draft", "sub"}))
	assert.Equal(t, []string{"draft", "sub"}, messages.refused)
}

// resuming counts the passes it was asked for.
type resuming struct {
	product.Service
	passes int
}

func (r *resuming) Resume(context.Context) error {
	r.passes++
	return errors.New("busy")
}

func TestResumerRun_AsksAgainAtStartAndAfterEveryWaitWhileTheAppRuns(t *testing.T) {
	products := &resuming{}
	var failed, waits int
	sleep := func(context.Context, time.Duration) error {
		assert.Equal(t, waits+1, products.passes, "a pass comes before each wait")
		if waits++; waits == 3 {
			return context.Canceled
		}
		return nil
	}

	app.NewResumer(products, sleep).Run(t.Context(), func(error) { failed++ })

	assert.Equal(t, 3, products.passes, "a wake that failed is asked again before the next start")
	assert.Equal(t, 3, failed)
}

// titled holds the item draft.
type titled struct{ product.Service }

func (titled) Item(_ context.Context, id string) (product.Item, []product.Move, error) {
	if id != "draft" {
		return product.Item{}, nil, product.ErrUnknownItem
	}
	return product.Item{ID: id, Title: "Launch post"}, nil, nil
}

func TestItemTitles_NameAnItemByItsTitle(t *testing.T) {
	title, err := app.ItemTitles(titled{})(t.Context(), "draft")
	require.NoError(t, err)
	assert.Equal(t, "Launch post", title)

	_, err = app.ItemTitles(titled{})(t.Context(), "gone")
	assert.ErrorIs(t, err, product.ErrUnknownItem)
}
