package app_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/worker"
)

type heldWorkers struct{ detail worker.Detail }

func (h heldWorkers) Turns(context.Context, string) ([]worker.Turn, error) {
	return h.detail.Turns, nil
}

func (h heldWorkers) Kept(context.Context, string) ([]worker.Worker, error) {
	return []worker.Worker{h.detail.Worker}, nil
}

type acted struct{ done []string }

func (a *acted) Stop(_ context.Context, id string) error {
	a.done = append(a.done, "stop "+id)
	return nil
}

func (a *acted) StopAll(_ context.Context, bot, chat string) error {
	a.done = append(a.done, "stop all "+bot+" "+chat)
	return nil
}

func (a *acted) SendAbout(_ context.Context, id, body, _ string) (message.Message, error) {
	a.done = append(a.done, "tell "+id+" "+body)
	return message.Message{}, nil
}

func (a *acted) DeleteFiles(_ context.Context, id string) error {
	a.done = append(a.done, "delete "+id)
	return nil
}

func (h heldWorkers) Read(context.Context, string) (worker.Detail, error) { return h.detail, nil }

func (h heldWorkers) List(context.Context, string, string) ([]worker.Worker, error) {
	return []worker.Worker{h.detail.Worker}, nil
}

func TestWorkerService(t *testing.T) {
	at := time.Date(2027, 1, 2, 3, 0, 0, 0, time.UTC)
	held := heldWorkers{worker.Detail{
		Worker: worker.Worker{
			ID: "w-1", Bot: "lead", Chat: "lead", Name: "fixer", Work: "fix it",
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
	s := app.NewWorkerService(held, nil)
	assert.False(t, s.WorkersOn())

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
	assert.Equal(t, int64(123_000), list[0].WorkedMS)
	assert.Equal(t, at.Add(2*time.Minute), *list[0].RunningSince)
	// A secret goes to the page by its name alone.
	said, err := json.Marshal(list)
	require.NoError(t, err)
	assert.Contains(t, string(said), "DEPLOY_KEY")
	assert.NotContains(t, string(said), "secret-1")
}

// Nothing is done about workers where the app lets bots start none.
func TestWorkerService_Acts(t *testing.T) {
	ctx := context.Background()
	acts := func(s *app.WorkerService) []error {
		stopped, all := s.StopWorker(ctx, "w-1"), s.StopWorkers(ctx, "lead", "chat-1")
		_, told := s.SendAboutWorker(ctx, "w-1", "how far", "")
		return []error{stopped, all, told, s.DeleteWorkerFiles(ctx, "w-1")}
	}
	for _, err := range acts(app.NewWorkerService(heldWorkers{}, nil)) {
		assert.ErrorIs(t, err, app.ErrWorkersOff)
	}
	done := &acted{}
	on := app.NewWorkerService(heldWorkers{}, done)
	assert.True(t, on.WorkersOn())
	for _, err := range acts(on) {
		assert.NoError(t, err)
	}
	assert.Equal(t, []string{"stop w-1", "stop all lead chat-1", "tell w-1 how far", "delete w-1"}, done.done)
}
