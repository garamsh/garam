package app

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	cardask "github.com/garamsh/garam/garam-desktop/internal/ask"
	"github.com/garamsh/garam/garam-desktop/internal/botaccess"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/lib/card"
)

// twoChats is the messages of a bot reg with a further chat, which keeps
// what it was asked about a chat and the drafts it was asked to send.
type twoChats struct {
	message.Service
	asked   []string
	drafts  []message.Draft
	askedAt time.Time
}

const further = "reg-trip"

func (t *twoChats) Chat(_ context.Context, id string) (message.Chat, error) {
	if id == further {
		return message.Chat{ID: further, Bot: "reg"}, nil
	}
	return message.Chat{}, message.ErrUnknownChat
}

func (t *twoChats) Conversation(_ context.Context, _, chat string) ([]message.Entry, error) {
	t.asked = append(t.asked, "read "+chat)
	return nil, nil
}

func (t *twoChats) Events(_ context.Context, _, chat string) ([]message.Event, error) {
	t.asked = append(t.asked, "events "+chat)
	return nil, nil
}

func (t *twoChats) SetChat(_ context.Context, chat string, _ message.ChatChange) error {
	t.asked = append(t.asked, "set "+chat)
	return nil
}

func (t *twoChats) DeleteChat(_ context.Context, chat string) (message.Deletion, error) {
	t.asked = append(t.asked, "delete "+chat)
	return message.Deletion{AskedAt: t.askedAt}, nil
}

func (t *twoChats) EndDeletion(_ context.Context, chat string) error {
	t.asked = append(t.asked, "end "+chat)
	return nil
}

func (t *twoChats) Send(_ context.Context, draft message.Draft) (message.Message, error) {
	t.drafts = append(t.drafts, draft)
	return message.Message{}, nil
}

// [safety] What is done to a further chat is an open of its bot's chat,
// which the table of who may open which bot is asked about.
func TestMessageService_AFurtherChatIsOpenedAsItsBots(t *testing.T) {
	ctx := t.Context()
	for name, do := range map[string]func(*MessageService) error{
		"read":   func(s *MessageService) error { _, err := s.Conversation(ctx, further); return err },
		"events": func(s *MessageService) error { _, err := s.ConversationEvents(ctx, further); return err },
		"set":    func(s *MessageService) error { return s.SetChat(ctx, further, message.ChatChange{}) },
		"delete": func(s *MessageService) error { _, err := s.DeleteChat(ctx, further); return err },
	} {
		t.Run(name, func(t *testing.T) {
			messages, access := &twoChats{}, &opened{}
			s := NewAccessedMessageService(messages, Opens{Access: access, Participants: known{}})

			require.NoError(t, do(s))

			assert.Equal(t, []botaccess.Request{
				{Actor: participant.OwnerID, Bot: "reg", Target: botaccess.TargetChat},
			}, access.requests)
			want := []string{name + " " + further}
			if name == "delete" {
				want = append(want, "end "+further)
			}
			assert.Equal(t, want, messages.asked)
		})
	}
}

func TestMessageService_SendsIntoAChatAndBeginsOne(t *testing.T) {
	ctx := t.Context()
	messages := &twoChats{}
	s := NewMessageService(messages)

	_, err := s.SendInChat(ctx, "reg", further, "hi", "", nil)
	require.NoError(t, err)
	_, err = s.BeginChat(ctx, "reg", "plan a trip", nil)
	require.NoError(t, err)

	require.Len(t, messages.drafts, 2)
	assert.Equal(t, further, messages.drafts[0].Chat)
	assert.False(t, messages.drafts[0].NewChat)
	assert.True(t, messages.drafts[1].NewChat)
	for _, d := range messages.drafts {
		assert.Equal(t, message.KindChat, d.Kind)
		assert.True(t, d.Here)
	}
}

// A bot placed on a cluster has the one chat its platform keeps.
func TestMessageService_AClusterBotHasOneChat(t *testing.T) {
	messages := &twoChats{}
	s := NewMessageService(messages)
	bot := "grn:acme/iam/bot/reg"
	_, ok := clusterBot(bot)
	require.True(t, ok)

	_, err := s.BeginChat(t.Context(), bot, "hi", nil)
	require.ErrorIs(t, err, message.ErrNoNewChats)
	_, err = s.SendInChat(t.Context(), bot, further, "hi", "", nil)
	require.ErrorIs(t, err, message.ErrUnknownChat)
	assert.Empty(t, messages.drafts)
}

// chatCards is the cards' repository with an open card on a held task in
// each of a bot's two chats, which keeps what it is asked to end.
type chatCards struct {
	cardask.Repository
	refused []string
	dropped []string
	askedAt time.Time
	fails   error
}

func (c *chatCards) rows() []cardask.Row {
	all := make([]cardask.Row, 0, 2)
	for _, chat := range []string{"reg", further} {
		all = append(all, cardask.Row{
			Card: cardask.Card{
				Card: card.Card{ID: "card of " + chat, Kind: card.KindChoose, State: card.StateOpen, AskedAt: c.askedAt},
				Bot:  "reg", Chat: chat, Ref: chat, RefKind: cardask.RefHeldMessage,
			},
			Effect: []byte("{}"),
		})
	}
	return all
}

func (c *chatCards) Of(context.Context, string) ([]cardask.Row, error) { return c.rows(), nil }
func (c *chatCards) Open(context.Context) ([]cardask.Row, error)       { return c.rows(), nil }
func (c *chatCards) Deferred(context.Context) ([]cardask.Row, error)   { return nil, nil }
func (c *chatCards) DeleteChat(_ context.Context, chat string, _ time.Time) error {
	c.dropped = append(c.dropped, chat)
	return c.fails
}
func (c *chatCards) Commit(_ context.Context, w cardask.Writes) (bool, error) {
	c.refused = append(c.refused, w.Refuse)
	return true, nil
}

// [safety] Deleting one chat of a bot refuses and drops the cards of that
// chat alone: what another chat waits for stays.
func TestDeleteChat_EndsTheCardsOfTheDeletedChatAlone(t *testing.T) {
	kept := &chatCards{}
	s := WithCards(NewMessageService(&twoChats{}), cardask.NewService(kept, undecided{}, nil, nil, time.Now))

	_, err := s.DeleteChat(t.Context(), further)

	require.NoError(t, err)
	assert.Equal(t, []string{further}, kept.refused)
	assert.Equal(t, []string{further}, kept.dropped)
}

// [safety] A deleted chat takes the cards it held when it was asked for,
// and none asked since.
func TestDeleteChat_KeepsTheCardsAskedSinceItWasAskedFor(t *testing.T) {
	asked := time.Now()
	kept := &chatCards{askedAt: asked.Add(time.Second)}
	s := WithCards(NewMessageService(&twoChats{askedAt: asked}),
		cardask.NewService(kept, undecided{}, nil, nil, time.Now))

	_, err := s.DeleteChat(t.Context(), further)

	require.NoError(t, err)
	assert.Empty(t, kept.refused)
}

// [safety] A deletion is ended once its cards are dropped and no sooner,
// so that one whose cards stayed is finished later.
func TestDeleteChat_IsEndedOnceItsCardsAreDropped(t *testing.T) {
	for _, fails := range []error{nil, errors.New("cannot")} {
		messages := &twoChats{}
		s := WithCards(NewMessageService(messages),
			cardask.NewService(&chatCards{fails: fails}, undecided{}, nil, nil, time.Now))

		_, err := s.DeleteChat(t.Context(), further)

		require.ErrorIs(t, err, fails)
		assert.Equal(t, fails == nil, slices.Contains(messages.asked, "end "+further), "%v", messages.asked)
	}
}
