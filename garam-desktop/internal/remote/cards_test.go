package remote_test

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/ask"
	asksqlite "github.com/garamsh/garam/garam-desktop/internal/ask/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	messagesqlite "github.com/garamsh/garam/garam-desktop/internal/message/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	participantsqlite "github.com/garamsh/garam/garam-desktop/internal/participant/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
	permissionsqlite "github.com/garamsh/garam/garam-desktop/internal/permission/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/lib/card"
	format "github.com/garamsh/garam/lib/remote"
)

// ready is a daemon that ends each task as soon as it is given.
type ready struct {
	message.Bots
	place.DaemonStatus
}

func (ready) Fits(string) bool                                          { return true }
func (ready) Carries(context.Context) error                             { return nil }
func (ready) Converses(context.Context) (bool, error)                   { return false, nil }
func (ready) Give(context.Context, string, string, message.Given) error { return nil }
func (ready) Take(context.Context, string, string) error                { return nil }
func (ready) Steps(context.Context, string, string, int64) (message.StepChanges, error) {
	return message.StepChanges{}, nil
}
func (ready) Read(context.Context, string, string) (message.Result, error) {
	return message.Result{Ended: true, Text: "done"}, nil
}
func (r ready) Daemon(context.Context) (place.DaemonStatus, error) { return r.DaemonStatus, nil }

type noSeats struct{ registeredbot.Service }

func (noSeats) List(context.Context) ([]registeredbot.Registration, error) { return nil, nil }

// emptyInbox is an Inbox with nothing but cards.
type emptyInbox struct{}

func (emptyInbox) HeldMessages(context.Context) ([]message.Message, error)     { return nil, nil }
func (emptyInbox) HeldTasks(context.Context) ([]bottool.HeldTask, error)       { return nil, nil }
func (emptyInbox) HeldComments(context.Context) ([]bottool.HeldComment, error) { return nil, nil }
func (emptyInbox) GrantRequests(context.Context) ([]message.Request, error)    { return nil, nil }
func (emptyInbox) OwnerAsks(context.Context) ([]message.Ask, error)            { return nil, nil }

// An answer from a phone goes through the cards and the messages as the
// app has them, and starts a turn that began away from this PC.
func TestAnswer_ThroughTheCardsOfTheApp(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		participants := participant.NewService(participantsqlite.New(a.db), nil)
		require.NoError(t, participants.EnsureOwner(t.Context(), "Ada"))
		_, err := a.db.ExecContext(t.Context(), "INSERT INTO participants (id, kind, name, role) VALUES ('mira', 'bot', 'Mira', '')")
		require.NoError(t, err)
		kept, daemon := messagesqlite.New(a.db), ready{DaemonStatus: place.DaemonStatus{DeveloperModeKnown: true, Run: "run", Since: time.Now()}}
		granted := permission.NewService(permissionsqlite.New(a.db), participants, kept, time.Now)
		messages := message.NewService(kept, participants, granted, daemon, time.Now)
		cards := ask.NewService(asksqlite.New(a.db), messages, granted, nil, time.Now)
		a.serves = app.NewRemoteHub(participants, noSeats{}, daemon, messages, kept).
			WithWaiting(app.Waits{Cards: cards, Inbox: emptyInbox{}, Messages: messages})
		later(time.Minute)
		a.restart()
		v.views()
		later(time.Second)
		turn, err := messages.Send(t.Context(), message.Draft{
			Kind: message.KindChat, Sender: participant.OwnerID, Recipient: "mira", Body: "ask me", Own: true,
		})
		require.NoError(t, err)
		deliver := func() { _, err := messages.Deliver(t.Context()); require.NoError(t, err) }
		deliver()
		require.NoError(t, cards.Ask(t.Context(), "mira", turn.ID, card.Draft{
			Kind: card.KindChoose, Message: "Which?", Choices: []card.Choice{{Title: "Red"}, {Title: "Blue"}},
		}))
		deliver()
		shown := v.waits("Which?")
		require.True(t, shown.Here)

		receipt := v.keeps(format.SayCardAnswer, picks(shown, "1"))
		synctest.Wait()

		require.Equal(t, format.OutcomeReceived, receipt.Outcome, "%s", receipt.Reason)
		assert.Equal(t, &format.EntryAnswer{Action: "accept", Pick: "1", At: receipt.Entry.Answer.At, Device: "My phone"}, receipt.Entry.Answer)
		all, err := cards.Cards(t.Context(), "mira")
		require.NoError(t, err)
		require.Len(t, all, 1)
		assert.Equal(t, card.StateAnswered, all[0].State)
		deliver()
		all2, err := messages.InHandMessages(t.Context(), "mira")
		require.NoError(t, err)
		require.Len(t, all2, 1)
		next := all2[0]
		assert.Equal(t, "Blue", next.Body)
		assert.Equal(t, all[0].ID, next.Card)
		assert.True(t, next.Marks.Away())
		assert.False(t, turn.Marks.Away(), "control")
		assert.Equal(t, format.ReasonChanged, v.keeps(format.SayCardAnswer, picks(shown, "0")).Reason)
	})
}
