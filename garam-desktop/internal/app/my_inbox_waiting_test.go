package app_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/app"
	cardask "github.com/garamsh/garam/garam-desktop/internal/ask"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/inbox"
	inboxsqlite "github.com/garamsh/garam/garam-desktop/internal/inbox/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/garam-desktop/internal/siteaddress"
	"github.com/garamsh/garam/garam-desktop/internal/store"
	"github.com/garamsh/garam/garam-desktop/internal/worktask"
	"github.com/garamsh/garam/lib/card"
	"github.com/garamsh/garam/lib/errorx"
)

// ownerAsked answers what it holds as waiting, and fails the held tasks
// with tasksErr.
type ownerAsked struct {
	messages []message.Message
	tasks    []bottool.HeldTask
	cards    []cardask.Card
	cluster  []account.OrgCard
	asks     []message.Ask
	tasksErr error
	mails    []message.Mail
	read     []string
}

func (o *ownerAsked) Exchanged(context.Context, string) ([]message.Mail, error) { return o.mails, nil }

func (o *ownerAsked) MarkRead(_ context.Context, id string) error {
	o.read = append(o.read, id)
	return nil
}

func (o *ownerAsked) HeldMessages(context.Context) ([]message.Message, error) { return o.messages, nil }

func (o *ownerAsked) HeldTasks(context.Context) ([]bottool.HeldTask, error) {
	return o.tasks, o.tasksErr
}

func (o *ownerAsked) HeldComments(context.Context) ([]bottool.HeldComment, error) { return nil, nil }

func (o *ownerAsked) GrantRequests(context.Context) ([]message.Request, error) { return nil, nil }

func (o *ownerAsked) OwnerAsks(context.Context) ([]message.Ask, error) {
	return o.asks, nil
}

func (o *ownerAsked) OpenCards(context.Context) ([]cardask.Card, error) { return o.cards, nil }

func (o *ownerAsked) OrgCards(context.Context) ([]account.OrgCard, error) { return o.cluster, nil }

type siteNames []siteaddress.Name

func (s siteNames) List(context.Context) ([]siteaddress.Name, error) { return s, nil }

func inboxOfWaiting(t *testing.T, asked *ownerAsked, sites siteNames, now func() time.Time) *app.MyInboxService {
	t.Helper()
	return inboxMovedOrNot(t, movedTo{is: true}, asked, sites, now)
}

func inboxMovedOrNot(
	t *testing.T, move app.PersonalMove, asked *ownerAsked, sites siteNames, now func() time.Time,
) *app.MyInboxService {
	t.Helper()
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	return app.NewMyInboxService(inbox.Tasks{Store: ownRecords(t).Store, People: ownerAndBots{}},
		inboxsqlite.New(db), &orgInbox{}, move, now,
		app.WithWaiting(app.OwnerWaiting{Asked: asked, Sites: sites, People: ownerAndBots{}}))
}

func inboxList(t *testing.T, s *app.MyInboxService, done bool) inbox.List {
	t.Helper()
	list, err := s.List(t.Context(), done)
	require.NoError(t, err)
	return list
}

func rowIDs(rows []inbox.Row) []string {
	out := []string{}
	for _, r := range rows {
		out = append(out, r.ID)
	}
	return out
}

func TestMyInboxService_WhatWaitsHereIsARowOfItsOwnAndTheOwnersTurn(t *testing.T) {
	at := time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC)
	open := func(id string, ref cardask.Ref, unread bool) cardask.Card {
		return cardask.Card{Card: card.Card{ID: id, Message: "shall I?", AskedAt: at}, Bot: "rex", RefKind: ref, Unread: unread}
	}
	asked := &ownerAsked{
		messages: []message.Message{{ID: "m1", Sender: "rex", Body: "the words\nand more", SentAt: at}},
		tasks:    []bottool.HeldTask{{ID: "h1", Bot: "rex", Title: "a task", HeldAt: at}},
		cards: []cardask.Card{
			open("c1", "", false),
			open("c2", cardask.RefQuestion, false),
			open("c3", cardask.RefHeldTask, true),
		},
	}
	s := inboxOfWaiting(t, asked, siteNames{{Host: "a.local", Taken: true}, {Host: "b.local"}}, time.Now)

	list := inboxList(t, s, false)

	assert.ElementsMatch(t, []string{"pc:held_message:m1", "pc:held_task:h1", "pc:card:c1", "pc:site_address:a.local"},
		rowIDs(list.Rows))
	for _, r := range list.Rows {
		assert.Equal(t, inbox.TurnYours, r.Turn, r.ID)
		assert.Nil(t, r.Ask, "a row of what waits holds no button: %s", r.ID)
		if r.ID == "pc:held_message:m1" {
			assert.Equal(t, "the words", r.Line)
			assert.Equal(t, inbox.SourceMessage, r.Of.Source)
		}
	}
	err := s.Mark(t.Context(), inbox.Marks{IDs: []string{"pc:held_task:h1"}, Done: yes()})
	require.Error(t, err)
	code, _, _ := errorx.CodeOf(err)
	assert.Equal(t, "inbox.your_turn", code)
}

func TestMyInboxService_WhatWasAnsweredStaysAmongThosePutAway(t *testing.T) {
	now := time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC)
	held := []bottool.HeldTask{{ID: "h1", Bot: "rex", Title: "a secret title", HeldAt: now}}
	asked := &ownerAsked{tasks: held}
	s := inboxOfWaiting(t, asked, nil, func() time.Time { return now })
	require.Len(t, inboxList(t, s, false).Rows, 1)

	asked.tasks = nil
	open, done := inboxList(t, s, false), inboxList(t, s, true)

	assert.Empty(t, open.Rows)
	require.Equal(t, []string{"pc:held_task:h1"}, rowIDs(done.Rows))
	assert.Equal(t, &inbox.Outcome{At: now}, done.Rows[0].Outcome)
	assert.Empty(t, done.Rows[0].Title, "no words are kept of what waited")

	asked.tasks = held
	assert.Equal(t, []string{"pc:held_task:h1"}, rowIDs(inboxList(t, s, false).Rows), "it waits again")

	asked.tasks = nil
	inboxList(t, s, false)
	now = now.Add(31 * 24 * time.Hour)
	assert.Empty(t, inboxList(t, s, true).Rows)
}

func TestMyInboxService_WhatCannotBeReadIsSaidAndNotTakenAsAnswered(t *testing.T) {
	asked := &ownerAsked{tasks: []bottool.HeldTask{{ID: "h1", Bot: "rex", HeldAt: time.Now()}}}
	s := inboxOfWaiting(t, asked, nil, time.Now)
	require.Len(t, inboxList(t, s, false).Rows, 1)

	asked.tasks, asked.tasksErr = nil, errors.New("no")

	open := inboxList(t, s, false)
	assert.True(t, open.PCUnread)
	assert.Empty(t, inboxList(t, s, true).Rows)
}

func TestMyInboxService_AMoveKeepsTheMarksOfWhatWaitsHere(t *testing.T) {
	asked := &ownerAsked{tasks: []bottool.HeldTask{{ID: "h1", Bot: "rex", HeldAt: time.Now()}}}
	s := inboxOfWaiting(t, asked, nil, time.Now)
	require.NoError(t, s.Mark(t.Context(), inbox.Marks{IDs: []string{"pc:held_task:h1"}, Read: yes()}))

	require.NoError(t, s.Settle(t.Context(), nil))

	rows := inboxList(t, s, false).Rows
	require.Len(t, rows, 1)
	assert.True(t, rows[0].Read)
}

func TestMyInboxService_WhatWaitsHereIsListedAndMarkedBeforeTheTasksMove(t *testing.T) {
	asked := &ownerAsked{tasks: []bottool.HeldTask{{ID: "h1", Bot: "rex", HeldAt: time.Now()}}}
	s := inboxMovedOrNot(t, movedTo{}, asked, nil, time.Now)

	require.NoError(t, s.Mark(t.Context(), inbox.Marks{IDs: []string{"pc:held_task:h1"}, Read: yes()}))

	list := inboxList(t, s, false)
	assert.True(t, list.Moving)
	require.Len(t, list.Rows, 1)
	assert.True(t, list.Rows[0].Read)
	err := s.Mark(t.Context(), inbox.Marks{IDs: []string{"pc:task:t1:m1"}, Read: yes()})
	code, _, _ := errorx.CodeOf(err)
	assert.Equal(t, "cowork.tasks_moving", code)
}

func TestMyInboxService_AMailToTheOwnerIsARowThatKeepsItsReadMark(t *testing.T) {
	now := time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC)
	mail := func(id, from, to string, at time.Time, read bool) message.Mail {
		return message.Mail{Message: message.Message{ID: id, Sender: from, Recipient: to, Body: "hello\nmore", SentAt: at}, Read: read}
	}
	asked := &ownerAsked{mails: []message.Mail{
		mail("new", "rex", participant.OwnerID, now, false),
		mail("seen", "rex", participant.OwnerID, now, true),
		mail("sent", participant.OwnerID, "rex", now, true),
		mail("old", "rex", participant.OwnerID, now.AddDate(-2, 0, 0), true),
	}}
	s := inboxOfWaiting(t, asked, nil, func() time.Time { return now })

	list := inboxList(t, s, false)

	require.ElementsMatch(t, []string{"pc:mail:new", "pc:mail:seen"}, rowIDs(list.Rows))
	assert.Equal(t, 1, list.Unread)
	for _, r := range list.Rows {
		assert.Equal(t, "hello", r.Line)
		assert.Equal(t, "mail", r.Reply)
	}

	require.NoError(t, s.Mark(t.Context(), inbox.Marks{IDs: []string{"pc:mail:seen"}, Done: yes()}))
	done := inboxList(t, s, true)
	require.Len(t, done.Rows, 1)
	assert.True(t, done.Rows[0].Read, "putting it away does not make it unread")
	assert.Empty(t, asked.read)

	require.NoError(t, s.Mark(t.Context(), inbox.Marks{IDs: []string{"pc:mail:new"}, Read: yes()}))
	assert.Equal(t, []string{"new"}, asked.read)
}

func TestMyInboxService_ACardOfABotOnAClusterIsARowOfItsOrganization(t *testing.T) {
	at := time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC)
	asked := &ownerAsked{cluster: []account.OrgCard{{
		Card:    cardask.Card{Card: card.Card{ID: "k1", Message: "deploy?", AskedAt: at}, Bot: "grn:acme/iam/bot/ops"},
		OrgName: "Acme", BotName: "Ops",
	}}}

	list := inboxList(t, inboxOfWaiting(t, asked, siteNames{}, time.Now), false)

	require.Equal(t, []string{"pc:org_card:k1"}, rowIDs(list.Rows))
	row := list.Rows[0]
	assert.Equal(t, "acme", row.Org)
	assert.Equal(t, "Ops", row.From.Name)
	assert.Equal(t, inbox.TurnYours, row.Turn)
}

type seatsHeld []registeredbot.SeatView

func (s seatsHeld) Seats(context.Context) ([]registeredbot.SeatView, error) { return s, nil }

func TestMyInboxService_ASeatThatWaitsForTheOwnerIsARow(t *testing.T) {
	at := time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC)
	seat := func(id string, state registeredbot.SeatState, change func(*registeredbot.Seat)) registeredbot.SeatView {
		s := registeredbot.Seat{
			Organization: "acme", ID: id, State: state,
			Terms: registeredbot.Terms{Version: 2, Name: "Support", At: at},
		}
		change(&s)
		return registeredbot.SeatView{Seat: s}
	}
	held := seatsHeld{
		seat("asked", registeredbot.SeatAsked, func(s *registeredbot.Seat) {
			s.Request = &registeredbot.SeatRequest{ID: "r", ByOrganization: true, At: at}
		}),
		seat("applied", registeredbot.SeatApplied, func(s *registeredbot.Seat) {
			s.Request = &registeredbot.SeatRequest{ID: "r", At: at}
		}),
		seat("changed", registeredbot.SeatFilled, func(s *registeredbot.Seat) {
			s.Accepted = &registeredbot.Terms{Version: 1}
		}),
		seat("declined", registeredbot.SeatFilled, func(s *registeredbot.Seat) {
			s.Accepted, s.Declined = &registeredbot.Terms{Version: 1}, 2
		}),
		seat("running", registeredbot.SeatFilled, func(*registeredbot.Seat) {}),
		seat("skilled", registeredbot.SeatFilled, func(s *registeredbot.Seat) { s.SkillsWaiting = 1 }),
	}
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	s := app.NewMyInboxService(inbox.Tasks{Store: ownRecords(t).Store, People: ownerAndBots{}},
		inboxsqlite.New(db), &orgInbox{list: inbox.List{Orgs: []worktask.OrgRead{{Org: "acme", Name: "Acme", State: "read"}}}},
		movedTo{is: true}, time.Now,
		app.WithWaiting(app.OwnerWaiting{Asked: &ownerAsked{}, Sites: siteNames{}, People: ownerAndBots{}, Seats: &held}))

	list := inboxList(t, s, false)

	require.ElementsMatch(t, []string{
		"pc:seat:acme/asked", "pc:seat:acme/changed", "pc:seat_skills:acme/skilled",
	}, rowIDs(list.Rows))
	assert.Equal(t, "Support", list.Rows[0].Title)
	for _, row := range list.Rows {
		assert.Equal(t, "acme", row.Org, row.ID)
		assert.Equal(t, "Acme", row.OrgName, row.ID)
	}

	held = nil
	done := inboxList(t, s, true)

	require.Len(t, done.Rows, 3)
	for _, row := range done.Rows {
		assert.Equal(t, "Acme", row.OrgName, row.ID)
	}
}

func TestMyInboxService_AnApplicationABotAsksToSendNamesItsSeat(t *testing.T) {
	asked := &ownerAsked{asks: []message.Ask{{
		ID: "a1", Bot: "ada", Question: "Apply to acme?", State: message.AskOpen,
		Offer: &message.Offer{Organization: "acme", Bot: "mira", Name: "Painter"},
	}}}
	s := inboxOfWaiting(t, asked, nil, time.Now)

	row := inboxList(t, s, false).Rows[0]
	assert.Equal(t, "Painter", row.Title)
	assert.Empty(t, row.Line, "the question made in English is not the row's")
	assert.Equal(t, inbox.EventOffer, row.Of.Event)
}
