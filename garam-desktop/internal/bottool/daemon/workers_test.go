package daemon_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/bottool/daemon"
)

// workers holds one bot, or does not know whose any is.
type workers struct {
	bot    string
	broken bool
	calls  []string
}

func (w *workers) Holds(_ context.Context, bot string) (bool, error) {
	if w.broken {
		return false, errors.New("the database is gone")
	}
	return bot == w.bot, nil
}

func (w *workers) Tools(context.Context, string, string) ([]bottool.Tool, error) {
	return []bottool.Tool{{Name: bottool.AskLead, Description: "Ask.", Schema: json.RawMessage(`{"type":"object"}`)}}, nil
}

func (w *workers) Guide(_ context.Context, bot, turn string) (string, error) {
	return "guide of " + bot + " in " + turn, nil
}

func (w *workers) Call(_ context.Context, bot, task, name string, _ json.RawMessage) bottool.Answer {
	w.calls = append(w.calls, bot+" "+task+" "+name)
	return bottool.Answer{Text: "answered as a worker"}
}

func TestServer_AWorkersCallNeverReachesTheHubsTools(t *testing.T) {
	h := placeHub(t, "ada", "bo")
	held := &workers{bot: "ada"}
	h.opts = []daemon.Option{daemon.WithWorkers(held)}
	h.run(t, 0)
	m := h.ask(t, "ada", "hello")
	h.ask(t, "bo", "hello")

	for _, tool := range []string{"list_documents", "list_secrets", bottool.SendMail} {
		assert.Equal(t, "answered as a worker", text(t, h.call(t, "ada", tool, map[string]any{})), tool)
	}
	assert.Equal(t, []string{
		"ada " + m.ID + " list_documents", "ada " + m.ID + " list_secrets", "ada " + m.ID + " " + bottool.SendMail,
	}, held.calls)

	assert.NotEqual(t, "answered as a worker", text(t, h.call(t, "bo", "list_documents", map[string]any{})))
	assert.Len(t, held.calls, 3)
}

func TestServer_AnswersNobodyWhereItCannotTellWhetherACallIsAWorkers(t *testing.T) {
	h := placeHub(t, "ada")
	h.opts = []daemon.Option{daemon.WithWorkers(&workers{broken: true})}
	h.run(t, 0)
	h.ask(t, "ada", "hello")

	assert.True(t, h.call(t, "ada", "list_documents", map[string]any{}).IsError)
}

func TestServer_AConfinedBotUsesNoWorkers(t *testing.T) {
	h := placeHub(t, "ada", "noor")
	held := &confined{bot: "ada", owner: "noor"}
	h.opts = []daemon.Option{daemon.WithOutside(held)}
	// Only for the tools to be listed: the refusal comes before them.
	h.made = []bottool.Option{bottool.WithWorkers(bottool.WorkerParts{})}
	h.run(t, 0)
	h.ask(t, "ada", "hello")

	answer := h.call(t, "ada", "start_worker", map[string]any{"name": "a", "work": "w"})

	assert.True(t, answer.IsError)
	assert.Contains(t, text(t, answer), "cannot use workers")
}

func TestServer_PutsAWorkersOwnListOnItsBot(t *testing.T) {
	h := placeHub(t, "ada")
	h.opts = []daemon.Option{daemon.WithWorkers(&workers{bot: "ada"})}
	h.run(t, 0)
	h.call(t, "ada", "list_documents", map[string]any{})

	require.NoError(t, h.tools.ReadyWorker(t.Context(), "ada", "turn-1"))

	assert.Equal(t, []string{"ask_lead"}, h.listed(t, "ada"))
	list, _ := h.list(t, "ada")
	assert.Equal(t, "guide of ada in turn-1", list.Instructions)
}
