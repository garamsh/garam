package app

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
	"github.com/garamsh/garam/garam-desktop/internal/worker"
)

type keptWorkers struct {
	all     []worker.Worker
	inHands []worker.Turn
}

func (k keptWorkers) Workers(context.Context, string) ([]worker.Worker, error) { return k.all, nil }

func (k keptWorkers) TurnsIn(context.Context, worker.TurnState) ([]worker.Turn, error) {
	return k.inHands, nil
}

func TestWorkerSides_LendsAWorkerOnlyWhatItMayHave(t *testing.T) {
	given := []worker.Item{{Kind: worker.ItemSecret, ID: "s1"}, {Kind: worker.ItemConnector, ID: "c1"}}
	of := func(id string, state worker.State, marks message.Marks, by worker.BeginnerKind) worker.Worker {
		return worker.Worker{
			ID: id, SideBot: "side-" + id, Bot: "mira", State: state, Marks: marks,
			Beginner: worker.Beginner{Kind: by}, Given: given,
		}
	}
	sides, err := workerSides{keptWorkers{
		all: []worker.Worker{
			of("w1", worker.StateWorking, 0, worker.BeginnerOwner),
			of("w2", worker.StateAsking, message.MarkOutside, worker.BeginnerOwner),
			of("w3", worker.StateDone, 0, worker.BeginnerAutomation),
			of("w4", worker.StateDismissed, 0, worker.BeginnerOwner),
		},
		inHands: []worker.Turn{{Worker: "w1"}},
	}}.Workers(t.Context())

	require.NoError(t, err)
	assert.Equal(t, []secret.SideUse{
		{Side: "side-w1", Bot: "mira", InHand: true, Secrets: []string{"s1"}},
		// An unmarked turn picked it, and no marked turn may speak to it.
		{Side: "side-w2", Bot: "mira", Secrets: []string{"s1"}},
		{Side: "side-w3", Bot: "mira"},
	}, sides)
}
