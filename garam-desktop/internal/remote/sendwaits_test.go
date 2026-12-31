package remote_test

import (
	"slices"
	"testing"

	"github.com/garamsh/garam/garam-desktop/internal/remote"
	format "github.com/garamsh/garam/lib/remote"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// itemOf is the item of message in a page.
func itemOf(t *testing.T, page format.ChatPageData, message string) format.Item {
	t.Helper()
	at := slices.IndexFunc(page.Items, func(one format.Item) bool { return one.ID == message })
	require.GreaterOrEqual(t, at, 0, "the page has %s", message)
	return page.Items[at]
}

// sentAgain is the last item of message among the pages v was sent since.
func sentAgain(t *testing.T, v *viewer, message string) format.Item {
	t.Helper()
	var last *format.Item
	for _, w := range v.later() {
		if w.Name != format.SayChatPage {
			continue
		}
		for _, one := range read[format.ChatPageData](t, w).Items {
			if one.ID == message {
				last = &one
			}
		}
	}
	require.NotNil(t, last, "%s is sent again", message)
	return *last
}

// both has a question and a send of Mira's wait under one message, which
// it answers, with the chat.
func both(a *pc, v *viewer) (message, chat string) {
	a.hub.asks("mira", "two")
	a.hub.holds("mira", "one")
	a.hub.set(func() {
		message = a.hub.cards[0].Under
		a.hub.cards[1].Under, a.hub.cards[1].Turn = message, a.hub.cards[0].Turn
	})
	_, chat = v.of("Mira")
	return message, chat
}

// The two are cards[0], the question, and cards[1], the send.
const question, held = 0, 1

func ends(a *pc, at int) {
	a.hub.set(func() { a.hub.settle(at, remote.Press{Action: "accept", Pick: "1"}) })
}

func TestSendWaits_IsSaidBesideTheQuestionOfTheSameMessage(t *testing.T) {
	for name, tc := range map[string]struct {
		ends  int
		waits bool
		state string
	}{
		"the question is answered first": {question, true, remote.EntryAnswered},
		"the send ends first":            {held, false, remote.EntryOpen},
	} {
		t.Run(name, func(t *testing.T) {
			with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
				message, chat := both(a, v)
				opened := v.asks(format.SayChatOpen, format.ChatGetData{Chat: chat})
				require.Len(t, opened, 1)
				item := itemOf(t, read[format.ChatPageData](t, opened[0]), message)
				require.NotNil(t, item.Card)
				assert.Equal(t, "Which two?", item.Card.Text)
				assert.True(t, item.SendWaits)

				ends(a, tc.ends)

				for how, item := range map[string]format.Item{
					"in the chat that is open": sentAgain(t, v, message),
					"asked for anew":           itemOf(t, v.page(format.ChatGetData{Chat: chat}), message),
				} {
					require.NotNil(t, item.Card, how)
					assert.Equal(t, "choose", item.Card.Kind, how)
					assert.Equal(t, tc.state, item.Card.State, how)
					assert.Equal(t, tc.waits, item.SendWaits, how)
				}
			})
		})
	}
}

func TestSendWaits_StandsWithoutACardAndSaysNothingOfTheSend(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		a.hub.holds("mira", "one")
		a.hub.set(func() { a.hub.cards[0].Under = "turn of one" })
		_, chat := v.of("Mira")

		item := itemOf(t, v.page(format.ChatGetData{Chat: chat}), "turn of one")

		assert.True(t, item.SendWaits)
		assert.Nil(t, item.Card)
		assert.Len(t, v.views().Entries, 1, "it is approved from the list as before")
	})
}

func TestSendWaits_IsNotSaidOfAQuestion(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		a.hub.asks("mira", "two")
		var message string
		a.hub.set(func() { message = a.hub.cards[0].Under })
		_, chat := v.of("Mira")

		item := itemOf(t, v.page(format.ChatGetData{Chat: chat}), message)

		require.NotNil(t, item.Card)
		assert.False(t, item.SendWaits)
	})
}
