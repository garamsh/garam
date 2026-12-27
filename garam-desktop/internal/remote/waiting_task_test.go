package remote_test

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
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/remote"
	"github.com/garamsh/garam/lib/cowork"
	format "github.com/garamsh/garam/lib/remote"
)

// noneBeside is a PC where nothing waits but its Cowork tasks.
type noneBeside struct {
	app.WaitCards
	tasks []document.Task
}

func (noneBeside) OpenCards(context.Context) ([]cardask.Card, error)           { return nil, nil }
func (noneBeside) HeldMessages(context.Context) ([]message.Message, error)     { return nil, nil }
func (noneBeside) HeldTasks(context.Context) ([]bottool.HeldTask, error)       { return nil, nil }
func (noneBeside) HeldComments(context.Context) ([]bottool.HeldComment, error) { return nil, nil }
func (noneBeside) GrantRequests(context.Context) ([]message.Request, error)    { return nil, nil }
func (noneBeside) OwnerAsks(context.Context) ([]message.Ask, error)            { return nil, nil }
func (noneBeside) Held(context.Context) ([]message.Message, error)             { return nil, nil }
func (n noneBeside) Tasks(context.Context, string) (document.TaskList, error) {
	return document.TaskList{Tasks: n.tasks}, nil
}

type unnamed struct{ participant.Service }

func (unnamed) List(context.Context) ([]participant.Participant, error) { return nil, nil }

// waitsOf is what the app says waits where that task does.
func waitsOf(t *testing.T, task document.Task) []remote.Waiting {
	t.Helper()
	pc0 := noneBeside{tasks: []document.Task{task}}
	waits, err := app.NewRemoteHub(unnamed{}, nil, nil, nil, nil).
		WithWaiting(app.Waits{Cards: pc0, Inbox: pc0, Messages: pc0, Tasks: pc0}).
		Waiting(t.Context())
	require.NoError(t, err)
	return waits
}

// A task's words can be of each bot that had a hand in it, so one of a
// bot that is not shown is told of through no other.
func TestView_TellsNoTaskThatAHiddenBotHadAHandIn(t *testing.T) {
	const mark = "HIDDENMARK"
	shown := document.TaskPerson{ID: "mira", Bot: true}
	hidden := document.TaskPerson{ID: "noah", Bot: true}
	for name, task := range map[string]document.Task{
		"asked for it": {RequestedBy: hidden},
		"has it":       {Assignee: hidden},
	} {
		t.Run(name, func(t *testing.T) {
			task.Page, task.Title, task.Stage = "P", mark, cowork.StageYours
			with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
				v.views()
				task.CreatedAt, task.Last = time.Now(), document.TaskMove{By: shown, At: time.Now()}
				a.hub.waiting = waitsOf(t, task)
				require.Len(t, v.views().Entries, 1, "control")
				a.hub.hide("noah", true)
				from := len(g.sent)

				seen := v.views()

				assert.Empty(t, seen.Entries)
				assert.EqualValues(t, 0, *seen.EntriesTotal)
				for _, raw := range v.opened(from) {
					assert.NotContains(t, raw, mark)
				}
			})
		})
	}
}
