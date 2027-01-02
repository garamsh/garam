package bottool_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	messagesqlite "github.com/garamsh/garam/garam-desktop/internal/message/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	participantsqlite "github.com/garamsh/garam/garam-desktop/internal/participant/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
	permissionsqlite "github.com/garamsh/garam/garam-desktop/internal/permission/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

// takingDaemon takes every turn it is given, and ends the one it reads
// once told to.
type takingDaemon struct{ ends bool }

func (*takingDaemon) Fits(string) bool                                          { return true }
func (*takingDaemon) Carries(context.Context) error                             { return nil }
func (*takingDaemon) Converses(context.Context) (bool, error)                   { return false, nil }
func (*takingDaemon) Give(context.Context, string, string, message.Given) error { return nil }
func (*takingDaemon) Take(context.Context, string, string) error                { return nil }
func (*takingDaemon) Stop(context.Context, string, string) error                { return nil }

func (d *takingDaemon) Read(context.Context, string, string) (message.Result, error) {
	return message.Result{Ended: d.ends}, nil
}

func (*takingDaemon) Steps(context.Context, string, string, int64) (message.StepChanges, error) {
	return message.StepChanges{}, nil
}

func (*takingDaemon) Forget(context.Context, string, []string) (message.Kept, error) {
	return message.Kept{}, nil
}

// takingBots declares every bot it is told of.
type takingBots struct{}

func (takingBots) Declare(context.Context, participant.Declaration) error           { return nil }
func (takingBots) Holds(context.Context, participant.Declaration) (bool, error)     { return false, nil }
func (takingBots) Remove(context.Context, string) error                             { return nil }
func (takingBots) SetHarness(context.Context, string, string, []string) error       { return nil }
func (takingBots) SetModel(context.Context, string, string) error                   { return nil }
func (takingBots) Kinds(context.Context) ([]participant.KindStatus, error)          { return nil, nil }
func (takingBots) SetKind(context.Context, string, participant.WorkspaceKind) error { return nil }

// The turns here are the ones the hub's own messaging makes: the owner's
// chat writes, and what another bot of the owner's sends does not.
func TestCall_AGitHubWriteInTheTurnsTheHubMakes(t *testing.T) {
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	participants := participant.NewService(participantsqlite.New(db), takingBots{})
	require.NoError(t, participants.EnsureOwner(t.Context(), "Ada"))
	permissions := permission.NewService(permissionsqlite.New(db), participants, messagesqlite.New(db), time.Now,
		permission.WithIsolation(func(context.Context, string) (bool, bool) { return true, true }))
	daemon := &takingDaemon{}
	require.NoError(t, permissions.SetSettings(t.Context(),
		permission.Settings{MailsPerHour: 30, WakeDepth: 8, Wakes: 32}))
	hub := message.NewService(messagesqlite.New(db), participants, permissions, daemon, time.Now,
		message.WithWaking(func(context.Context, string) (bool, error) { return true, nil }))
	bot := func(name string) string {
		made, err := participants.CreateBot(t.Context(), participant.NewBot{Name: name})
		require.NoError(t, err)
		return made.ID
	}
	mira, noor := bot("mira"), bot("noor")
	require.Error(t, hub.UseTool(t.Context(), mira, "github"))
	asked, err := hub.Requests(t.Context())
	require.NoError(t, err)
	require.Len(t, asked, 1)
	require.NoError(t, hub.Grant(t.Context(), asked[0].ID))
	github := &writing{}
	s := bottool.NewService(hub, participants, newDocuments(), newBoard(), bottool.Coworks{}, githubOwned(), nil,
		never, bottool.WithGitHubWrites(github))
	// turn gives mira's next turn and answers what a comment in it gets.
	turn := func() bottool.Answer {
		_, err := hub.Deliver(t.Context())
		require.NoError(t, err)
		_, err = hub.Deliver(t.Context())
		require.NoError(t, err)
		m, ok, err := hub.InHandOf(t.Context(), mira)
		require.NoError(t, err)
		require.True(t, ok, "a turn began")
		c := call(bottool.CommentOnGitHub, aComment)
		c.Bot, c.Task = mira, m.ID
		got := s.Call(t.Context(), c)
		daemon.ends = true
		_, err = hub.Deliver(t.Context())
		require.NoError(t, err)
		daemon.ends = false
		return got
	}

	_, err = hub.Send(t.Context(), message.Draft{
		Kind: message.KindChat, Sender: participant.OwnerID, Recipient: mira, Body: "comment", Own: true,
	})
	require.NoError(t, err)
	succeeded(t, turn())

	_, err = hub.Send(t.Context(), message.Draft{
		Kind: message.KindChat, Sender: participant.OwnerID, Recipient: noor, Body: "ask mira", Own: true,
	})
	require.NoError(t, err)
	_, err = hub.Deliver(t.Context())
	require.NoError(t, err)
	asking, ok, err := hub.InHandOf(t.Context(), noor)
	require.NoError(t, err)
	require.True(t, ok, "noor's turn began")
	_, err = hub.Send(t.Context(), message.Draft{
		Kind: message.KindMail, Sender: noor, Recipient: mira, Body: "comment", Task: asking.ID,
	})
	require.NoError(t, err)
	got := turn()

	assert.True(t, got.Failed, got.Text)
	assert.Len(t, github.made, 1)
}
