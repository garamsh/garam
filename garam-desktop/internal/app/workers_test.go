package app_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/worker"
)

type heldWorkers struct{ detail worker.Detail }

func (h heldWorkers) Turns(context.Context, string) ([]worker.Turn, error) {
	return h.detail.Turns, nil
}

func (h heldWorkers) Kept(context.Context, string) ([]worker.Worker, error) {
	return []worker.Worker{h.detail.Worker}, nil
}

func (h heldWorkers) Read(context.Context, string) (worker.Detail, error) { return h.detail, nil }

func (h heldWorkers) List(context.Context, string, string) ([]worker.Worker, error) {
	return []worker.Worker{h.detail.Worker}, nil
}

func (h heldWorkers) Working(context.Context) (map[string]int, error) {
	return map[string]int{h.detail.Bot: 1}, nil
}

func TestWorkerService(t *testing.T) {
	at := time.Date(2027, 1, 2, 3, 0, 0, 0, time.UTC)
	held := heldWorkers{worker.Detail{
		Worker: worker.Worker{
			ID: "w-1", StartedBy: "message-1", Bot: "lead", Chat: "lead", Name: "fixer", Work: "fix it",
			Status: worker.Status{State: worker.StateWaiting, Why: worker.WhyUsageLimit, Until: at.Add(time.Hour), Since: at},
			Given:  []worker.Item{{Kind: worker.ItemSecret, ID: "secret-1", Name: "DEPLOY_KEY"}},
		},
		Turns: []worker.Turn{
			{State: worker.TurnEnded, Began: at, Ended: at.Add(time.Minute), Ran: time.Second, Result: "first"},
			{State: worker.TurnEnded, Began: at, Ended: at.Add(time.Minute), Result: "second"},
			{State: worker.TurnGiven, Began: at.Add(2 * time.Minute), Ran: 2 * time.Second},
		},
		Questions: []worker.Question{{Text: "which branch?", Asked: at}},
	}}
	s := app.NewWorkerService(held, nil, false)
	assert.False(t, s.WorkersOn())
	assert.True(t, app.NewWorkerService(held, nil, true).WorkersOn())

	d, err := s.Worker(context.Background(), "w-1")
	require.NoError(t, err)
	assert.Equal(t, int64(123_000), d.WorkedMS)
	assert.Equal(t, at.Add(2*time.Minute), *d.RunningSince)
	assert.Equal(t, "second", d.Result)
	assert.Equal(t, at.Add(time.Hour), *d.Until)
	assert.Nil(t, d.Questions[0].Answered)

	list, err := s.Workers(context.Background(), "lead", "lead")
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.Equal(t, held.detail.Worker.StartedBy, list[0].WorkID)
	assert.NotEmpty(t, list[0].WorkID)
	assert.Equal(t, int64(123_000), list[0].WorkedMS)
	assert.Equal(t, at.Add(2*time.Minute), *list[0].RunningSince)
	// A secret goes to the page by its name alone.
	said, err := json.Marshal(list)
	require.NoError(t, err)
	assert.Contains(t, string(said), "DEPLOY_KEY")
	assert.NotContains(t, string(said), "secret-1")
}

func TestWorkerService_SaysWhenLooseFilesAreRemoved(t *testing.T) {
	seen := time.Date(2027, 1, 2, 3, 0, 0, 0, time.UTC)
	for _, test := range []struct {
		seen time.Time
		want string
	}{{seen: seen, want: "2027-01-09T03:00:00Z"}, {}} {
		held := heldWorkers{worker.Detail{Worker: worker.Worker{ID: "w-1", FilesSeen: test.seen}}}
		views, err := app.NewWorkerService(held, nil, true).KeptWorkers(t.Context(), "lead")
		require.NoError(t, err)
		require.Len(t, views, 1)
		if test.want == "" {
			assert.Nil(t, views[0].Removes)
			continue
		}
		require.NotNil(t, views[0].Removes)
		assert.Equal(t, test.want, views[0].Removes.Format(time.RFC3339))
	}
}
