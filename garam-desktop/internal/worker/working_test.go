package worker_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/worker"
)

type listed struct {
	worker.Repository
	workers []worker.Worker
}

func (l listed) Workers(context.Context, string) ([]worker.Worker, error) { return l.workers, nil }

func TestWorking_CountsTheWorkersAtWorkAlone(t *testing.T) {
	var all []worker.Worker
	for _, state := range []worker.State{
		worker.StateWorking, worker.StateWorking, worker.StateWaiting, worker.StateStopped,
		worker.StateDismissed,
	} {
		all = append(all, worker.Worker{Bot: "scout", Status: worker.Status{State: state}})
	}
	all = append(all, worker.Worker{Bot: "rest", Status: worker.Status{State: worker.StateWaiting}})

	at, err := worker.NewReader(listed{workers: all}).Working(t.Context())

	require.NoError(t, err)
	assert.Equal(t, map[string]int{"scout": 2}, at)
}
