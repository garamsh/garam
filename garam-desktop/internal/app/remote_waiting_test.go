package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	cardask "github.com/garamsh/garam/garam-desktop/internal/ask"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/page"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/remote"
	"github.com/garamsh/garam/lib/card"
	"github.com/garamsh/garam/lib/cowork"
	format "github.com/garamsh/garam/lib/remote"
)

type waitingCards []cardask.Card

func (c waitingCards) OpenCards(context.Context) ([]cardask.Card, error)     { return c, nil }
func (c waitingCards) Cards(context.Context, string) ([]cardask.Card, error) { return c, nil }
func (waitingCards) AnswerAway(context.Context, string, string, card.Answer, string, cardask.Away) (cardask.Card, error) {
	return cardask.Card{}, cardask.ErrUnknown
}

type waitingInbox struct {
	messages []message.Message
	tasks    []bottool.HeldTask
	comments []bottool.HeldComment
	grants   []message.Request
	asks     []message.Ask
}

func (i waitingInbox) HeldMessages(context.Context) ([]message.Message, error) {
	return i.messages, nil
}
func (i waitingInbox) HeldTasks(context.Context) ([]bottool.HeldTask, error) { return i.tasks, nil }
func (i waitingInbox) HeldComments(context.Context) ([]bottool.HeldComment, error) {
	return i.comments, nil
}
func (i waitingInbox) GrantRequests(context.Context) ([]message.Request, error) { return i.grants, nil }
func (i waitingInbox) OwnerAsks(context.Context) ([]message.Ask, error)         { return i.asks, nil }

type allHeld []message.Message

func (h allHeld) Held(context.Context) ([]message.Message, error) { return h, nil }

type personalTasks struct {
	all []document.Task
	err error
}

func (p personalTasks) Tasks(context.Context, string) (document.TaskList, error) {
	return document.TaskList{Tasks: p.all}, p.err
}

func asked(id, bot string, kind card.Kind, ref cardask.Ref, unread bool) cardask.Card {
	return cardask.Card{
		Card: card.Card{ID: id, Kind: kind, Message: "asks " + id}, Bot: bot, RefKind: ref, Ref: "R", Unread: unread,
	}
}

func byKey(t *testing.T, h remoteHub) map[string]remote.Waiting {
	t.Helper()
	all, err := h.Waiting(t.Context())
	require.NoError(t, err)
	keyed := map[string]remote.Waiting{}
	for _, one := range all {
		keyed[one.Key] = one
	}
	require.Len(t, keyed, len(all))
	return keyed
}

func TestRemoteHub_TellsNothingWaitsBeforeItIsGivenWhatDoes(t *testing.T) {
	all, err := newRemoteHub(t).Waiting(t.Context())
	require.NoError(t, err)
	assert.Empty(t, all)
}

func TestRemoteHub_ShowsBotsInThePersonalSpace(t *testing.T) {
	bots, err := newRemoteHub(t).Shown(t.Context())
	require.NoError(t, err)
	require.NotEmpty(t, bots.Bots)
	assert.Equal(t, &format.Space{Kind: format.SpacePersonal}, bots.Bots[0].Space)
}

func TestRemoteHub_ListsACardOnceAndWhereTheInboxDoes(t *testing.T) {
	h := newRemoteHub(t)
	send := asked("send", "mira", card.KindSend, cardask.RefHeldMessage, false)
	send.Facts = []card.Fact{
		{Name: cardask.FactText, Value: "the report"},
		{Name: cardask.FactTitle, Value: "July"},
		{Name: card.FactName, Value: "noah"},
	}
	send.Choices = []card.Choice{{Const: "allow_once", Title: "Allow"}}
	h.WithWaiting(app.Waits{
		Cards: waitingCards{
			send,
			asked("question", "mira", card.KindSend, cardask.RefQuestion, false),
			asked("unread", "mira", card.KindSend, cardask.RefHeldMessage, true),
		},
		Inbox:    waitingInbox{},
		Messages: allHeld{{ID: "R", Recipient: "noah"}},
	})

	all := byKey(t, h)

	require.Len(t, all, 1)
	assert.Equal(t, remote.Waiting{
		Key: "card:send", Kind: string(card.KindSend), Bot: "mira", Also: []string{"noah"}, InChat: true,
		Title: "July", Text: "the report",
		Buttons: []format.Button{{Const: "allow_once", Title: "Allow"}},
		Facts:   []format.Fact{{Name: card.FactName, Value: "noah"}},
	}, all["card:send"])
}

func TestRemoteHub_TellsWhomWhatWaitsIsTo(t *testing.T) {
	h := newRemoteHub(t)
	h.WithWaiting(app.Waits{
		Cards: waitingCards{},
		Inbox: waitingInbox{
			messages: []message.Message{{ID: "M", Sender: "mira", Recipient: "noah", Body: "hi"}},
			tasks: []bottool.HeldTask{
				{ID: "T", Bot: "mira", To: "noah", State: bottool.TaskHeld},
				{ID: "done", Bot: "mira", To: "noah"},
			},
			comments: []bottool.HeldComment{
				{ID: "C", Bot: "mira", Mentions: []string{"noah", "nobody"}, State: bottool.TaskHeld},
				{ID: "done", Bot: "mira"},
			},
			grants: []message.Request{{ID: "G", Principal: "mira", Resource: "noah", State: message.RequestOpen}},
			asks: []message.Ask{
				{ID: "A", Bot: "mira", Question: "which?", Offer: &message.Offer{Bot: "noah"}, State: message.AskOpen},
			},
		},
		Messages: allHeld{},
	})

	all := byKey(t, h)

	require.Len(t, all, 5)
	for key, one := range all {
		assert.Contains(t, one.Also, "noah", key)
		assert.False(t, one.InChat, key)
	}
	assert.Equal(t, []format.Fact{{Name: card.FactName, Value: "noah"}}, all["message:M"].Facts)
	assert.Empty(t, all["held-comment:C"].Facts, "one without a name here is not named in part")
}

func TestRemoteHub_TellsAPersonalTaskUnderTheBotThatHadAHandInIt(t *testing.T) {
	h := newRemoteHub(t)
	mira := document.TaskPerson{ID: "mira", Bot: true}
	owner := document.TaskPerson{ID: participant.OwnerID}
	task := func(id string, stage cowork.Stage, last, requested document.TaskPerson) document.Task {
		return document.Task{Page: id, Stage: stage, RequestedBy: requested, CreatedAt: time.UnixMilli(1000), Last: document.TaskMove{By: last, At: time.UnixMilli(2000)}}
	}
	waits := app.Waits{
		Cards: waitingCards{}, Inbox: waitingInbox{}, Messages: allHeld{},
		Tasks: personalTasks{all: []document.Task{
			task("moved", cowork.StageYours, mira, owner),
			task("asked", cowork.StageYours, owner, mira),
			task("both", cowork.StageYours, mira, mira),
			task("none", cowork.StageYours, owner, owner),
			task("other", cowork.Stage("elsewhere"), mira, mira),
		}},
	}
	h.WithWaiting(waits)

	all := byKey(t, h)

	require.Len(t, all, 3)
	created, moved := remote.Made{Bot: "mira", At: time.UnixMilli(1000)}, remote.Made{Bot: "mira", At: time.UnixMilli(2000)}
	assert.Equal(t, []remote.Made{moved}, all["task:moved"].Made)
	assert.Equal(t, []remote.Made{created}, all["task:asked"].Made)
	assert.Equal(t, []remote.Made{created, moved}, all["task:both"].Made, "the title and the note")
	assert.Equal(t, "mira", all["task:moved"].Bot)
	assert.Equal(t, "mira", all["task:asked"].Bot)

	waits.Tasks = personalTasks{err: page.ErrLocked}
	h.WithWaiting(waits)
	assert.Empty(t, byKey(t, h), "a locked Cowork tells nothing and fails nothing")
}
