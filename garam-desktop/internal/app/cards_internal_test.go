package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/hubtool"
	cardask "github.com/garamsh/garam/garam-desktop/internal/ask"
	"github.com/garamsh/garam/garam-desktop/internal/botrun"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/lib/card"
)

// lookedUp is an organization that names whom it is asked for, but for
// "gone".
type lookedUp struct{ bottool.Contacts }

func (lookedUp) Lookup(_ context.Context, _ string, ids []string) (map[string]hubtool.Contact, error) {
	out := map[string]hubtool.Contact{}
	for _, id := range ids {
		if id != "gone" {
			out[id] = hubtool.Contact{Name: id + " to the bot"}
		}
	}
	return out, nil
}

// namesOf is the organization as the owner is shown it, which names whom
// it is asked for, but for "gone".
type namesOf struct{ bottool.OwnersView }

func (namesOf) Names(_ context.Context, _ string, ids []string) (map[string]string, error) {
	out := map[string]string{}
	for _, id := range ids {
		if id != "gone" {
			out[id] = "Name of " + id
		}
	}
	return out, nil
}

// TestCardWorld_ACardNamesContactsAsItsReaderFindsThem holds that the
// bot's own contacts are asked for in its turn alone, where the run it is
// at is named.
func TestCardWorld_ACardNamesContactsAsItsReaderFindsThem(t *testing.T) {
	w := cardWorld{
		contacts: lookedUp{}, shown: namesOf{},
		restricted: func(context.Context, string) (bool, error) { return true, nil },
	}

	shown, err := w.Contacts(t.Context(), "mira", []string{"a", "gone"})
	require.NoError(t, err)
	inTurn, err := w.Contacts(botrun.WithID(t.Context(), "r1"), "mira", []string{"a", "gone"})
	require.NoError(t, err)

	assert.Equal(t, map[string]string{"a": "Name of a"}, shown)
	assert.Equal(t, map[string]string{"a": "a to the bot"}, inTurn)
}

func TestCardWorld_NamesAllWhomAHeldSendIsForOrNone(t *testing.T) {
	w := cardWorld{shown: namesOf{}}

	assert.Equal(t, "Name of a, Name of b", w.names(t.Context(), "mira", true, []string{"a", "b"}))
	assert.Empty(t, w.names(t.Context(), "mira", true, []string{"a", "gone"}))
}

func TestCardWorld_SaysHowFarAHeldSendsScopeReaches(t *testing.T) {
	w := cardWorld{organization: func(context.Context, string) (string, error) { return "Acme", nil }}

	scope, name := w.scope(t.Context(), "mira", bottool.ScopeOrganization)
	assert.Equal(t, cardask.ScopeOrganization, scope)
	assert.Equal(t, "Acme", name)
	scope, _ = w.scope(t.Context(), "mira", bottool.ScopeRecipient)
	assert.Equal(t, cardask.ScopeRecipient, scope)
	scope, _ = w.scope(t.Context(), "mira", "something newer")
	assert.Empty(t, scope)
}

// heldHere keeps what is held in memory.
type heldHere struct{ kept []byte }

func (h *heldHere) HeldTasks(context.Context) ([]byte, error)             { return h.kept, nil }
func (h *heldHere) KeepHeldTasks(_ context.Context, data []byte) error    { h.kept = data; return nil }
func (h *heldHere) OnPurge(func(ctx context.Context, ids []string) error) {}

// markedItems notes what is marked, and fails where it is told to.
type markedItems struct {
	message.Repository
	fails error
	items []string
}

func (m *markedItems) MarkItems(_ context.Context, items []string, marks message.Marks) error {
	if marks == message.MarkAway {
		m.items = append(m.items, items...)
	}
	return m.fails
}

// What another device lets go marks the page before it is written.
func TestCardWorld_MarksWhatIsLetGoAway(t *testing.T) {
	full := errors.New("full")
	for name, tc := range map[string]struct {
		ref    cardask.Ref
		d      cardask.Decision
		fails  error
		marked []string
	}{
		"new task":         {cardask.RefHeldTask, cardask.Decision{Allow: true, Away: true}, nil, []string{"T"}},
		"comment":          {cardask.RefHeldComment, cardask.Decision{Allow: true, Away: true}, nil, []string{"P"}},
		"refused":          {cardask.RefHeldTask, cardask.Decision{Away: true}, nil, nil},
		"let go here":      {cardask.RefHeldTask, cardask.Decision{Allow: true}, nil, nil},
		"cannot be marked": {cardask.RefHeldTask, cardask.Decision{Allow: true, Away: true}, full, []string{"T"}},
	} {
		t.Run(name, func(t *testing.T) {
			store := &heldHere{kept: []byte(`[{"id":"T","bot":"mira","state":"held"},{"id":"C","bot":"mira","page":"P","state":"held","comment":{}}]`)}
			marks := &markedItems{fails: tc.fails}
			w := cardWorld{messages: marks, held: bottool.NewHeldTasks(store, bottool.Coworks{},
				func(context.Context, string) (bool, error) { return false, nil }, nil, time.Now)}
			id := "T"
			if tc.ref == cardask.RefHeldComment {
				id = "C"
			}
			err := w.Decide(t.Context(), tc.ref, id, tc.d)
			assert.Equal(t, tc.marked, marks.items)
			if tc.fails != nil {
				assert.ErrorIs(t, err, full)
				assert.Contains(t, string(store.kept), `"id":"T"`, "it still waits")
			}
		})
	}
}

func TestEnded_TellsWhatLeftNothingHeldFromWhatIsStillHeld(t *testing.T) {
	for err, sent := range map[error]bool{
		bottool.ErrHeldMoved: false, bottool.ErrHeldNobody: false, bottool.ErrHeldNoPage: false,
		bottool.ErrCommentMoved: false, bottool.ErrCommentNobody: false, bottool.ErrCommentNoPage: false,
		bottool.ErrHeldNotAllowed: true, bottool.ErrCommentNotAllowed: true,
	} {
		var got *cardask.Ended
		require.ErrorAs(t, ended(err), &got, err.Error())
		assert.Equal(t, sent, got.Sent, err.Error())
		assert.ErrorIs(t, ended(err), err)
	}
	var got *cardask.Ended
	assert.False(t, errors.As(ended(bottool.ErrHeldUnsure), &got))
	assert.NoError(t, ended(nil))
}

// deleting is the messages of a chat being deleted, whose delete fails
// where told to.
type deleting struct {
	message.Service
	fails error
}

func (d deleting) Chat(context.Context, string) (message.Chat, error) {
	return message.Chat{}, message.ErrUnknownChat
}

func (d deleting) DeleteChat(context.Context, string) (message.Deletion, error) {
	return message.Deletion{}, d.fails
}

func (d deleting) EndDeletion(context.Context, string) error { return nil }

// undecided is the cards' messages, in which no turn is found.
type undecided struct{ cardask.Messages }

func (undecided) Deciding(f func() error) error { return f() }

func (undecided) Turn(context.Context, string) (message.Message, error) {
	return message.Message{}, message.ErrUnknown
}

// oneCard is the cards' repository with one open card on a held task,
// which notes whether a bot's cards were read to be forgotten.
type oneCard struct {
	cardask.Repository
	read bool
}

func (o *oneCard) Of(context.Context, string) ([]cardask.Row, error) {
	o.read = true
	return nil, nil
}

func (o *oneCard) Delete(context.Context, string) error { return nil }

func (o *oneCard) DeleteChat(context.Context, string, time.Time) error { return nil }

func (o *oneCard) Deferred(context.Context) ([]cardask.Row, error) { return nil, nil }

func (o *oneCard) Open(context.Context) ([]cardask.Row, error) {
	return []cardask.Row{{
		Card: cardask.Card{
			Card: card.Card{ID: "c1", Kind: card.KindChoose, State: card.StateOpen},
			Ref:  "held", RefKind: cardask.RefHeldTask,
		},
		Effect: []byte("{}"),
	}}, nil
}

func cardsOver(o *oneCard) *cardask.Service {
	return cardask.NewService(o, undecided{}, nil, nil, time.Now)
}

func TestDeleteChat_ADeleteThatFailsRefusesNothing(t *testing.T) {
	kept, failed := &oneCard{}, errors.New("cannot")
	s := WithCards(NewMessageService(deleting{fails: failed}), cardsOver(kept))

	_, err := s.DeleteChat(t.Context(), "mira")

	require.ErrorIs(t, err, failed)
	assert.False(t, kept.read)
	s = WithCards(NewMessageService(deleting{}), cardsOver(kept))
	_, err = s.DeleteChat(t.Context(), "mira")
	require.NoError(t, err)
	assert.True(t, kept.read)
}

func TestCarded_ACardThatCannotBeReadLeavesWhatItPointsAtWaiting(t *testing.T) {
	s := WithCards(NewMessageService(nil), cardsOver(&oneCard{}))

	got, err := s.carded(t.Context(), cardask.RefHeldTask)

	require.NoError(t, err)
	assert.Empty(t, got)
}

func (o *oneCard) Purge(context.Context, time.Time) error { return nil }

func (o *oneCard) Change(context.Context, cardask.Row) error { return nil }
