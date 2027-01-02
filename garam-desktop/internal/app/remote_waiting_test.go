package app_test

import (
	"context"
	"errors"
	"slices"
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
	"github.com/garamsh/garam/garam-desktop/internal/personaltask"
	"github.com/garamsh/garam/garam-desktop/internal/remote"
	"github.com/garamsh/garam/lib/card"
	"github.com/garamsh/garam/lib/cowork"
	format "github.com/garamsh/garam/lib/remote"
)

type waitingCards []cardask.Card

func (c waitingCards) OpenCards(context.Context) ([]cardask.Card, error)     { return c, nil }
func (c waitingCards) Cards(context.Context, string) ([]cardask.Card, error) { return c, nil }

// answers is a card whose answer from another device ends in err.
type answers struct {
	waitingCards
	err error
}

func (a answers) AnswerAway(context.Context, string, string, card.Answer, string, cardask.Away) (cardask.Card, error) {
	return cardask.Card{}, a.err
}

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

// heldBeside are the held tasks and comments, with who began the
// conversation that a reply goes to.
type heldBeside struct {
	tasks    []bottool.HeldTask
	comments []bottool.HeldComment
	first    document.Comment
	err      error
}

func (h heldBeside) List(context.Context) ([]bottool.HeldTask, error)        { return h.tasks, nil }
func (h heldBeside) Comments(context.Context) ([]bottool.HeldComment, error) { return h.comments, nil }
func (h heldBeside) Thread(context.Context, bottool.HeldComment) (document.Comment, string, error) {
	return h.first, "", h.err
}

type personalTasks struct {
	all []document.Task
	err error
	// bots are those of each page that can be read.
	bots map[string]document.PageBots
}

func (p personalTasks) Bots(_ context.Context, page string) (document.PageBots, error) {
	bots, ok := p.bots[page]
	if !ok {
		return document.PageBots{}, document.ErrUnknownNode
	}
	return bots, nil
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
		Key: "card:send", Kind: string(card.KindSend), Bot: "mira", Also: []string{"noah"}, Chat: "mira",
		Title: "July", Text: "the report",
		Buttons: []format.Button{{Const: "allow_once", Title: "Allow"}},
		Facts:   []format.Fact{{Name: card.FactName, Value: "noah"}}, Made: []remote.Made{{Bot: "mira"}},
	}, all["card:send"])
}

func TestRemoteHub_TellsNoDeviceOfACall(t *testing.T) {
	h := newRemoteHub(t)
	h.WithWaiting(app.Waits{
		Cards: waitingCards{asked("call", "mira", card.KindCall, "", false)},
		Inbox: waitingInbox{}, Messages: allHeld{},
	})

	inChat, err := h.Cards(t.Context(), "mira")

	require.NoError(t, err)
	assert.Empty(t, inChat)
	assert.Empty(t, byKey(t, h))
}

func TestRemoteHub_TellsWhomWhatWaitsIsTo(t *testing.T) {
	h := newRemoteHub(t)
	tasks := []bottool.HeldTask{
		{ID: "T", Bot: "mira", To: "noah", State: bottool.TaskHeld},
		{ID: "done", Bot: "mira", To: "noah"},
	}
	comments := []bottool.HeldComment{
		{ID: "C", Bot: "mira", Page: "P", Mentions: []string{"noah", "nobody"}, State: bottool.TaskHeld},
		{ID: "done", Bot: "mira", Page: "P"},
	}
	h.WithWaiting(app.Waits{
		Cards: waitingCards{},
		Inbox: waitingInbox{
			messages: []message.Message{{ID: "M", Sender: "mira", Recipient: "noah", Body: "hi"}},
			tasks:    tasks, comments: comments,
			grants: []message.Request{{ID: "G", Principal: "mira", Resource: "noah", State: message.RequestOpen}},
			asks: []message.Ask{
				{ID: "A", Bot: "mira", Question: "which?", Offer: &message.Offer{Bot: "noah"}, State: message.AskOpen},
			},
		},
		Messages: allHeld{},
		Held:     heldBeside{tasks: tasks, comments: comments},
		Tasks:    personalTasks{bots: map[string]document.PageBots{"P": {}}},
	})

	all := byKey(t, h)

	require.Len(t, all, 5)
	for key, one := range all {
		assert.Contains(t, one.Also, "noah", key)
		assert.Empty(t, one.Chat, key)
	}
	assert.Equal(t, []format.Fact{{Name: card.FactName, Value: "noah"}}, all["message:M"].Facts)
	assert.Empty(t, all["held-comment:C"].Facts, "one without a name here is not named in part")
}

// A held task shows the page that it moves, and a held reply who began
// the conversation, so each tells of whoever wrote those. Where that is
// not known, it waits on this PC alone.
func TestRemoteHub_TellsWhoseWordsAHeldSendShows(t *testing.T) {
	at := time.UnixMilli(1000)
	task := bottool.HeldTask{ID: "R", Bot: "mira", To: "noah", Page: "P", State: bottool.TaskHeld, HeldAt: time.UnixMilli(3000)}
	under := task
	under.Page, under.Parent = "", "P"
	reply := bottool.HeldComment{ID: "R", Bot: "mira", Page: "P", Thread: "C1", State: bottool.TaskHeld, HeldAt: time.UnixMilli(3000)}
	withState := func(state bottool.TaskState) bottool.HeldTask { one := task; one.State = state; return one }
	shared, sharedReply := task, reply
	shared.Organization, sharedReply.Organization = true, true
	page := map[string]document.PageBots{"P": {Named: []string{"loa"}, Writes: []document.PageWrite{{By: "hana", At: at}}}}
	empty := map[string]document.PageBots{"P": {}}
	hana := document.Comment{Author: "hana", At: at}
	for name, tc := range map[string]struct {
		held  heldBeside
		pages map[string]document.PageBots
		also  []string
	}{
		"a page it moves":              {heldBeside{tasks: []bottool.HeldTask{task}}, page, []string{"noah", "loa", "hana"}},
		"a page it goes under":         {heldBeside{tasks: []bottool.HeldTask{under}}, page, []string{"noah", "loa", "hana"}},
		"a page that cannot be read":   {heldBeside{tasks: []bottool.HeldTask{task}}, nil, nil},
		"a task being sent":            {heldBeside{tasks: []bottool.HeldTask{withState(bottool.TaskRunning)}}, page, nil},
		"a task that may have gone":    {heldBeside{tasks: []bottool.HeldTask{withState(bottool.TaskUnknown)}}, page, nil},
		"an organization's task":       {heldBeside{tasks: []bottool.HeldTask{shared}}, page, nil},
		"nothing is held any more":     {heldBeside{}, page, nil},
		"the page of a reply":          {heldBeside{comments: []bottool.HeldComment{reply}, first: document.Comment{Author: participant.OwnerID}}, page, []string{"loa", "hana"}},
		"who began a reply's thread":   {heldBeside{comments: []bottool.HeldComment{reply}, first: hana}, empty, []string{"hana"}},
		"a thread that cannot be read": {heldBeside{comments: []bottool.HeldComment{reply}, first: hana, err: bottool.ErrNotHeld}, empty, nil},
		"a reply's page is not read":   {heldBeside{comments: []bottool.HeldComment{reply}, first: hana}, nil, nil},
		"an organization's reply":      {heldBeside{comments: []bottool.HeldComment{sharedReply}, first: hana}, page, nil},
	} {
		t.Run(name, func(t *testing.T) {
			ref, listed := cardask.RefHeldTask, "held-task:R"
			if len(tc.held.comments) > 0 {
				ref, listed = cardask.RefHeldComment, "held-comment:R"
			}
			h := newRemoteHub(t)
			h.WithWaiting(app.Waits{
				Cards: waitingCards{asked("send", "mira", card.KindSend, ref, false)},
				Inbox: waitingInbox{tasks: tc.held.tasks, comments: tc.held.comments}, Messages: allHeld{},
				Held: tc.held, Tasks: personalTasks{bots: tc.pages},
			})

			all := byKey(t, h)

			if tc.also == nil {
				assert.Empty(t, all)
				return
			}
			require.Len(t, all, 2)
			for key, own := range map[string]time.Time{"card:send": {}, listed: time.UnixMilli(3000)} {
				assert.ElementsMatch(t, tc.also, all[key].Also, key)
				assert.Equal(t, []remote.Made{{Bot: "mira", At: own}, {Bot: "hana", At: at}}, all[key].Made, key)
			}
		})
	}
}

// A device is told that a send went wherever it did, and the person is
// too, also where the answer to its card was not kept.
func TestRemoteHub_SaysWhatCameOfASend(t *testing.T) {
	broken := errors.New("no room")
	for name, tc := range map[string]struct{ err, want error }{
		"went":                        {nil, nil},
		"went, and is not kept":       {&cardask.Ended{Sent: true, Err: broken}, nil},
		"did not go":                  {&cardask.Ended{Err: broken}, remote.ErrCardChanged},
		"a task that may have gone":   {bottool.ErrHeldUnsure, remote.ErrMayHaveGone},
		"a comment that may have too": {bottool.ErrCommentUnsure, remote.ErrMayHaveGone},
		"something else":              {broken, broken},
	} {
		t.Run(name, func(t *testing.T) {
			h := newRemoteHub(t)
			h.WithWaiting(app.Waits{Cards: answers{waitingCards{asked("send", "mira", card.KindSend, cardask.RefHeldTask, false)}, tc.err}})
			err := h.Answer(t.Context(), remote.Press{Card: "card:send", Bot: "mira", Action: "accept", Pick: card.AllowOnce})
			assert.ErrorIs(t, err, tc.want)
		})
	}
}

func TestRemoteHub_TellsAPersonalTaskUnderTheBotThatHadAHandInIt(t *testing.T) {
	h := newRemoteHub(t)
	mira := document.TaskPerson{ID: "mira", Bot: true}
	owner := document.TaskPerson{ID: participant.OwnerID}
	task := func(id string, stage cowork.Stage, last, requested document.TaskPerson) document.Task {
		return document.Task{Page: id, Stage: stage, RequestedBy: requested, Last: document.TaskMove{By: last, At: time.UnixMilli(2000)}}
	}
	waits := app.Waits{
		Cards: waitingCards{}, Inbox: waitingInbox{}, Messages: allHeld{},
		Tasks: personalTasks{all: []document.Task{
			task("moved", cowork.StageYours, mira, owner),
			task("asked", cowork.StageYours, owner, mira),
			task("both", cowork.StageYours, mira, mira),
			task("none", cowork.StageYours, owner, owner),
			task("other", cowork.Stage("elsewhere"), mira, mira),
			task("unread", cowork.StageYours, mira, mira),
		}, bots: map[string]document.PageBots{
			"moved": {}, "none": {}, "other": {},
			"asked": {Writes: []document.PageWrite{{By: "mira", At: time.UnixMilli(1000)}}},
			"both":  {Named: []string{"noah"}, Writes: []document.PageWrite{{By: "mira", At: time.UnixMilli(1000)}}},
		}},
	}
	h.WithWaiting(waits)

	all := byKey(t, h)

	require.Len(t, all, 3)
	created, moved := remote.Made{Bot: "mira", At: time.UnixMilli(1000)}, remote.Made{Bot: "mira", At: time.UnixMilli(2000)}
	assert.Equal(t, []remote.Made{moved}, all["task:moved"].Made)
	assert.Equal(t, []remote.Made{created}, all["task:asked"].Made)
	assert.Equal(t, []remote.Made{created, moved}, all["task:both"].Made, "the title and the note")
	assert.Contains(t, all["task:both"].Also, "noah")
	assert.Equal(t, "mira", all["task:moved"].Bot)
	assert.Equal(t, "mira", all["task:asked"].Bot)

	waits.Tasks = personalTasks{err: page.ErrLocked}
	h.WithWaiting(waits)
	assert.Empty(t, byKey(t, h), "a locked Cowork tells nothing and fails nothing")
}

func TestRemoteHub_PlacesACardAsThePageOfItsChatDoes(t *testing.T) {
	for name, chat := range map[string]string{"the first chat": "mira", "another chat": "second"} {
		t.Run(name, func(t *testing.T) { placesACard(t, chat) })
	}
}

func placesACard(t *testing.T, chat string) {
	t.Helper()
	h := newRemoteHub(t)
	_, err := h.db.ExecContext(t.Context(), "INSERT INTO chats (id, bot, first, created_at) VALUES ('mira', 'mira', 1, 1), ('second', 'mira', 0, 2)")
	require.NoError(t, err)
	for i, one := range []struct{ id, sender, recipient, repliedTo, task string }{
		{"ASK", "owner", "mira", "", "done"},
		{"FIRST", "mira", "owner", "ASK", ""},
		{"LAST", "mira", "owner", "ASK", ""},
		{"BARE", "owner", "mira", "", "failed"},
		{"BUSY", "owner", "mira", "", "given"},
		{"EARLY", "mira", "owner", "BUSY", ""},
	} {
		var repliedTo any
		if one.repliedTo != "" {
			repliedTo = one.repliedTo
		}
		_, err := h.db.ExecContext(t.Context(),
			"INSERT INTO messages (id, kind, sender, recipient, body, sent_at, state, replied_to, chat) VALUES (?, 'chat', ?, ?, '', ?, 'sent', ?, ?)",
			one.id, one.sender, one.recipient, i+1, repliedTo, chat)
		require.NoError(t, err)
		if one.task != "" {
			_, err = h.db.ExecContext(t.Context(), "INSERT INTO tasks (message, bot, state) VALUES (?, 'mira', ?)", one.id, one.task)
			require.NoError(t, err)
		}
	}
	var cards waitingCards
	for _, turn := range []string{"ASK", "BARE", "BUSY", "none"} {
		c := asked("of "+turn, "mira", card.KindChoose, "", false)
		c.Task, c.Chat = turn, chat
		cards = append(cards, c)
	}
	h.WithWaiting(app.Waits{Cards: cards, Inbox: waitingInbox{}, Messages: allHeld{}})

	all, err := h.Cards(t.Context(), chat)
	require.NoError(t, err)

	under := map[string]string{}
	for _, one := range all {
		under[one.Turn] = one.Under
	}
	assert.Equal(t, map[string]string{"ASK": "LAST", "BARE": "BARE", "BUSY": "", "none": ""}, under)
	listed := byKey(t, h)
	assert.Equal(t, "LAST", listed["card:of ASK"].Under)

	_, through, _, err := h.Changes(t.Context(), chat, 0, 100)
	require.NoError(t, err)
	_, err = h.db.ExecContext(t.Context(),
		"INSERT INTO cards (id, bot, chat, task, kind, message, choices, facts, effect, revision, state, asked_at) "+
			"VALUES ('of ASK', 'mira', ?, 'ASK', 'choose', '', '', '', x'', '1', 'open', 1)", chat)
	require.NoError(t, err)

	changes, _, _, err := h.Changes(t.Context(), chat, through, 100)
	require.NoError(t, err)
	require.Len(t, changes, 1, "a card changes the message it is under")
	assert.Equal(t, "LAST", changes[0].Message)
	assert.NotZero(t, changes[0].Place)

	// A card asked in a turn is under no message until the turn ends, and
	// the bot's answer may have been read by then.
	_, through, _, err = h.Changes(t.Context(), chat, 0, 100)
	require.NoError(t, err)
	_, err = h.db.ExecContext(t.Context(), "UPDATE tasks SET state = 'done', ended_at = 10 WHERE message = 'BUSY'")
	require.NoError(t, err)

	changes, _, _, err = h.Changes(t.Context(), chat, through, 100)
	require.NoError(t, err)
	var said []string
	for _, one := range changes {
		said = append(said, one.Message)
		assert.NotZero(t, one.Place, one.Message)
	}
	assert.Contains(t, said, "EARLY", "the message the card is now under")
}

// A chat places its own cards alone: a turn of it that ended changes
// nothing for a card of another chat.
func TestRemoteHub_PlacesNoCardOfAnotherChat(t *testing.T) {
	for name, one := range map[string]struct {
		of    string
		moved bool
	}{"of the chat, the control": {"mira", true}, "of another": {"second", false}} {
		t.Run(name, func(t *testing.T) {
			h := newRemoteHub(t)
			for _, query := range []string{
				"INSERT INTO chats (id, bot, first, created_at) VALUES ('mira', 'mira', 1, 1), ('second', 'mira', 0, 2)",
				"INSERT INTO messages (id, kind, sender, recipient, body, sent_at, state, chat) VALUES ('BUSY', 'chat', 'owner', 'mira', '', 1, 'sent', 'mira')",
				"INSERT INTO tasks (message, bot, state) VALUES ('BUSY', 'mira', 'given')",
				"INSERT INTO messages (id, kind, sender, recipient, body, sent_at, state, replied_to, chat) VALUES ('EARLY', 'chat', 'mira', 'owner', '', 2, 'sent', 'BUSY', 'mira')",
			} {
				_, err := h.db.ExecContext(t.Context(), query)
				require.NoError(t, err)
			}
			c := asked("of BUSY", "mira", card.KindChoose, "", false)
			c.Task, c.Chat = "BUSY", one.of
			h.WithWaiting(app.Waits{Cards: waitingCards{c}, Inbox: waitingInbox{}, Messages: allHeld{}})
			_, through, _, err := h.Changes(t.Context(), "mira", 0, 100)
			require.NoError(t, err)
			_, err = h.db.ExecContext(t.Context(), "UPDATE tasks SET state = 'done', ended_at = 10 WHERE message = 'BUSY'")
			require.NoError(t, err)

			changes, _, _, err := h.Changes(t.Context(), "mira", through, 100)

			require.NoError(t, err)
			assert.Equal(t, one.moved, slices.ContainsFunc(changes, func(c remote.MessageChange) bool { return c.Message == "EARLY" }))
		})
	}
}

// TestRemoteHub_TellsWhatWaitsOfATaskOnceTasksAreRecords holds that a
// task made after the move, which has no page, is told of: a move of it
// that waits, a comment on it that waits, and the owner's turn on it.
func TestRemoteHub_TellsWhatWaitsOfATaskOnceTasksAreRecords(t *testing.T) {
	own := ownRecords(t)
	_, err := own.Store.Give(t.Context(), personaltask.Gift{ID: "k1", By: "hana", To: participant.OwnerID, Title: "July"})
	require.NoError(t, err)
	held := []bottool.HeldTask{{ID: "T", Bot: "mira", To: "noah", Page: "k1", State: bottool.TaskHeld}}
	comments := []bottool.HeldComment{
		{ID: "C", Bot: "mira", Page: "k1", OnTask: true, Mentions: []string{"noah"}, State: bottool.TaskHeld},
	}
	for name, moved := range map[string]bool{"moved": true, "the control, not moved": false} {
		t.Run(name, func(t *testing.T) {
			h := newRemoteHub(t)
			h.WithWaiting(app.Waits{
				Cards: waitingCards{}, Inbox: waitingInbox{tasks: held, comments: comments},
				Messages: allHeld{}, Held: heldBeside{tasks: held, comments: comments},
				Tasks:   personalTasks{bots: map[string]document.PageBots{}},
				Records: own.Store, Moved: func() bool { return moved },
			})

			all := byKey(t, h)

			if !moved {
				assert.Empty(t, all)
				return
			}
			require.Len(t, all, 3)
			assert.Equal(t, []string{"noah", "hana"}, all["held-task:T"].Also)
			assert.Equal(t, []string{"hana", "noah"}, all["held-comment:C"].Also)
			turn := all["task:k1"]
			assert.Equal(t, []string{"task", "hana", "July"}, []string{turn.Kind, turn.Bot, turn.Title})
			require.Len(t, turn.Made, 1)
			assert.Equal(t, "hana", turn.Made[0].Bot)
		})
	}
}

// A chat's cards are its own, and none of its bot's other chats.
func TestRemoteHub_TellsTheCardsOfTheChatAlone(t *testing.T) {
	h := newRemoteHub(t)
	_, err := h.db.Exec("INSERT INTO chats (id, bot, first, created_at) VALUES ('second', 'mira', 0, 1)")
	require.NoError(t, err)
	first, second := asked("one", "mira", card.KindChoose, "", false), asked("two", "mira", card.KindChoose, "", false)
	first.Chat, second.Chat = "mira", "second"
	h.WithWaiting(app.Waits{Cards: waitingCards{first, second}, Inbox: waitingInbox{}, Messages: allHeld{}})

	for chat, want := range map[string]string{"mira": "card:one", "second": "card:two"} {
		all, err := h.Cards(t.Context(), chat)
		require.NoError(t, err)
		require.Len(t, all, 1, chat)
		assert.Equal(t, []string{want, chat}, []string{all[0].Key, all[0].Chat})
	}
}
