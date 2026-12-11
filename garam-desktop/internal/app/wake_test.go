package app_test

import (
	"context"
	"testing"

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
