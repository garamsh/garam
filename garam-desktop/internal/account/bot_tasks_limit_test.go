package account_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/tasktool/tasktooltest"
	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	messagesqlite "github.com/garamsh/garam/garam-desktop/internal/message/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	participantsqlite "github.com/garamsh/garam/garam-desktop/internal/participant/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
	permissionsqlite "github.com/garamsh/garam/garam-desktop/internal/permission/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

type declaredBots struct{}

func (declaredBots) Declare(context.Context, participant.Declaration) error       { return nil }
func (declaredBots) Holds(context.Context, participant.Declaration) (bool, error) { return false, nil }
func (declaredBots) Remove(context.Context, string) error                         { return nil }
func (declaredBots) SetHarness(context.Context, string, string, []string) error {
	return nil
}
func (declaredBots) SetModel(context.Context, string, string) error          { return nil }
func (declaredBots) Kinds(context.Context) ([]participant.KindStatus, error) { return nil, nil }
func (declaredBots) SetKind(context.Context, string, participant.WorkspaceKind) error {
	return nil
}

type silentBots struct{}

func (silentBots) Fits(string) bool                        { return true }
func (silentBots) Carries(context.Context) error           { return nil }
func (silentBots) Converses(context.Context) (bool, error) { return false, nil }
func (silentBots) Give(context.Context, string, string, message.Given) error {
	return message.ErrGone
}
func (silentBots) Read(context.Context, string, string) (message.Result, error) {
	return message.Result{}, message.ErrGone
}
func (silentBots) Take(context.Context, string, string) error { return nil }

func (silentBots) Steps(context.Context, string, string, int64) (message.StepChanges, error) {
	return message.StepChanges{}, nil
}

func (silentBots) Stop(context.Context, string, string) error { return message.ErrGone }
func (silentBots) Forget(context.Context, string, []string) (message.Kept, error) {
	return message.Kept{}, nil
}

// TestBotTasks_CountToTheHoursLimitWhatTheClustersDo holds the hub's check of a registered bot's tasks,
// over the PC's own limit of mail, to the examples the cluster connector's is held to (ADR-0383).
func TestBotTasks_CountToTheHoursLimitWhatTheClustersDo(t *testing.T) {
	tasktooltest.RunLimit(t, func(t *testing.T, garam http.Handler) func(tool, arguments string) error {
		client, _ := botClient(t, func(w http.ResponseWriter, r *http.Request, path string) {
			r.URL.Path, r.URL.RawPath = path, ""
			garam.ServeHTTP(w, r)
		})
		call, _ := taskTools(t, client)
		return call
	})
}

// taskTools are the tools of a registered bot over client, called in a
// turn in hand, and whether that turn bears the mark of outside words.
func taskTools(t *testing.T, client *account.Client) (call func(tool, arguments string) error, marked func() bool) {
	t.Helper()
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	participants := participant.NewService(participantsqlite.New(db), declaredBots{})
	require.NoError(t, participants.EnsureOwner(t.Context(), "Ada"))
	bot, err := participants.CreateBot(t.Context(), participant.NewBot{Name: "mira"})
	require.NoError(t, err)
	stored := messagesqlite.New(db)
	permissions := permission.NewService(permissionsqlite.New(db), participants, stored, time.Now)
	messages := message.NewService(stored, participants, permissions, silentBots{}, time.Now)
	// The bot calls from a task in hand that an automation woke it with, not
	// the owner's chat, so that each call is checked.
	inHand, err := messages.Send(t.Context(), message.Draft{
		Kind: message.KindChat, Sender: participant.OwnerID, Recipient: bot.ID, Body: "See to the tasks.", Own: true,
		Automation: "sweep",
	})
	require.NoError(t, err)
	require.NoError(t, stored.Given(t.Context(), inHand.ID))
	tools := bottool.NewService(messages, participants, nil, nil,
		bottool.Coworks{OrganizationTasks: account.RegisteredBots{Client: client}.Tasks(keeper{})}, nil, nil,
		func(context.Context, string) (bool, error) { return true, nil },
		bottool.WithChannels(func(context.Context, string) (string, error) { return participant.OwnerID, nil }))
	call = func(tool, arguments string) error {
		answer := tools.Call(t.Context(), bottool.Call{Bot: bot.ID, Task: inHand.ID, Name: tool, Arguments: json.RawMessage(arguments)})
		if answer.Failed {
			return errors.New(answer.Text)
		}
		return nil
	}
	marked = func() bool {
		marks, err := messages.TurnMarked(t.Context(), bot.ID, inHand.ID)
		require.NoError(t, err)
		return marks.Outside()
	}
	return call, marked
}
