package worker_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/worker"
)

// garam is the runs and the turns of the leads, faked.
type garam struct {
	begun   []message.RunStart
	turns   []string
	outside []string
	// beginErr and outsideErr are what Begin and Outside answer.
	beginErr, outsideErr error
	// onOutside runs inside Outside, as a stop garam asks for does.
	onOutside func()
	stopped   []string
	// read is what NewService had the runs read turns through.
	read message.RunTurns
}

func (g *garam) ReadTurns(wrap func(message.RunTurns) message.RunTurns) { g.read = wrap(g) }

func (g *garam) Begin(_ context.Context, _, turn string, start message.RunStart) error {
	g.turns, g.begun = append(g.turns, turn), append(g.begun, start)
	return g.beginErr
}

func (g *garam) Outside(_ context.Context, _, turn string) error {
	g.outside = append(g.outside, turn)
	if g.onOutside != nil {
		g.onOutside()
	}
	return g.outsideErr
}

func (g *garam) WorksOf(_ context.Context, turns []string) ([]message.Work, error) {
	var works []message.Work
	for _, id := range turns {
		works = append(works, message.Work{Message: id, State: message.WorkRunning})
	}
	return works, nil
}

func (g *garam) StopWork(_ context.Context, turn string) error {
	g.stopped = append(g.stopped, turn)
	return nil
}

func withGaram(t *testing.T) (*pc, *garam) {
	t.Helper()
	p, g := newPC(t, 64), &garam{}
	p.service = worker.NewService(p.repository, p, p, p, p, p.clock, worker.WithRuns(g))
	return p, g
}

func (p *pc) lastTurn(t *testing.T, w worker.Worker) worker.Turn {
	t.Helper()
	turns, err := p.repository.Turns(t.Context(), w.ID)
	require.NoError(t, err)
	require.NotEmpty(t, turns)
	return turns[len(turns)-1]
}

func TestRound_EachTurnBeginsARunOfItsSideBot(t *testing.T) {
	p, g := withGaram(t)
	plain := p.start(t, "mira", "one")
	marked := p.start(t, "mira", "two")
	require.NoError(t, p.service.Mark(t.Context(), marked.ID, message.MarkOutside))

	p.round(t)

	assert.Equal(t, []string{p.lastTurn(t, plain).ID, p.lastTurn(t, marked).ID}, g.turns)
	assert.Equal(t, []message.RunStart{{Lane: plain.SideBot}, {Lane: marked.SideBot, Outside: true}}, g.begun)
	assert.Len(t, p.messages, 2)
}

func TestRound_ATurnGaramDoesNotBeginIsNotGiven(t *testing.T) {
	cases := []struct {
		name  string
		err   error
		state worker.State
		why   worker.Why
		turn  worker.TurnState
	}{
		{"not answered yet", message.ErrRunAsked, worker.StateWaiting, worker.WhyRoom, worker.TurnQueued},
		{"cannot be asked", message.ErrRunWaits, worker.StateWaiting, worker.WhyRoom, worker.TurnQueued},
		{"nobody signed in", message.ErrRunSignedOut, worker.StateWaiting, worker.WhySignIn, worker.TurnQueued},
		{"stopped at garam", message.ErrRunStopped, worker.StateStopped, worker.WhyByPerson, worker.TurnDropped},
		{"refused", message.ErrRunRefused, worker.StateStopped, worker.WhyByPerson, worker.TurnDropped},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p, g := withGaram(t)
			g.beginErr = tc.err
			w := p.start(t, "mira", "one")

			p.round(t)

			got, err := p.repository.Worker(t.Context(), w.ID)
			require.NoError(t, err)
			assert.Equal(t, tc.state, got.State)
			assert.Equal(t, tc.why, got.Why)
			assert.Equal(t, tc.turn, p.lastTurn(t, w).State)
			assert.Empty(t, p.messages)
		})
	}
}

func TestRound_ARunThatCouldNotBeAskedForIsReported(t *testing.T) {
	p, g := withGaram(t)
	g.beginErr = errors.New("the disk is full")
	p.start(t, "mira", "one")

	require.Error(t, p.service.Round(t.Context()))
	assert.Empty(t, p.messages)
}

func TestRound_ATurnWithNobodySignedInIsAskedAgainOnlyLater(t *testing.T) {
	p, g := withGaram(t)
	g.beginErr = message.ErrRunSignedOut
	w := p.start(t, "mira", "one")
	p.round(t)

	p.now = p.now.Add(29 * time.Second)
	p.round(t)
	assert.Len(t, g.turns, 1)

	g.beginErr = nil
	p.now = p.now.Add(time.Second)
	p.round(t)
	assert.Len(t, g.turns, 2)
	assert.Equal(t, worker.TurnGiven, p.lastTurn(t, w).State)
}

func TestMark_GaramIsToldOfOutsideWordsInTheTurnInHand(t *testing.T) {
	p, g := withGaram(t)
	w := p.start(t, "mira", "one")
	require.NoError(t, p.service.Mark(t.Context(), w.ID, message.MarkOutside))
	assert.Empty(t, g.outside, "no turn is in hand")

	p.round(t)
	require.NoError(t, p.service.Mark(t.Context(), w.ID, 0))
	assert.Empty(t, g.outside, "nothing from outside")

	require.NoError(t, p.service.Mark(t.Context(), w.ID, message.MarkOutside))
	assert.Equal(t, []string{p.lastTurn(t, w).ID}, g.outside)

	g.outsideErr = message.ErrRunWaits
	require.ErrorIs(t, p.service.Mark(t.Context(), w.ID, message.MarkOutside), message.ErrRunWaits)
}

// A run that garam stops as it hears of outside words stops the worker
// from inside the call.
func TestMark_TheWorkerMayBeStoppedWhileGaramIsTold(t *testing.T) {
	p, g := withGaram(t)
	w := p.start(t, "mira", "one")
	p.round(t)
	g.onOutside = func() {
		_, err := p.service.Stop(context.Background(), w.ID, worker.WhyByPerson)
		assert.NoError(t, err)
	}

	require.NoError(t, p.service.Mark(t.Context(), w.ID, message.MarkOutside))
}

func TestRunTurns_SaysHowAWorkersTurnStands(t *testing.T) {
	cases := []struct {
		name    string
		reach   func(t *testing.T, p *pc, w worker.Worker)
		state   message.WorkState
		started bool
	}{
		{"queued", func(*testing.T, *pc, worker.Worker) {}, message.WorkWaiting, false},
		{"in hand", func(t *testing.T, p *pc, _ worker.Worker) { p.round(t) }, message.WorkRunning, true},
		{"done", func(t *testing.T, p *pc, w worker.Worker) {
			p.round(t)
			p.messages[p.lastTurn(t, w).ID].done = true
			p.round(t)
		}, message.WorkDone, true},
		{"failed", func(t *testing.T, p *pc, w worker.Worker) {
			p.round(t)
			m := p.messages[p.lastTurn(t, w).ID]
			m.done, m.failed = true, worker.WhyEngine
			p.round(t)
		}, message.WorkFailed, true},
		{"stopped in hand", func(t *testing.T, p *pc, w worker.Worker) {
			p.round(t)
			p.now = p.now.Add(time.Second)
			_, err := p.service.Stop(t.Context(), w.ID, worker.WhyByLead)
			require.NoError(t, err)
		}, message.WorkStopped, true},
		{"stopped before it began", func(t *testing.T, p *pc, w worker.Worker) {
			_, err := p.service.Stop(t.Context(), w.ID, worker.WhyByLead)
			require.NoError(t, err)
		}, message.WorkStopped, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p, g := withGaram(t)
			w := p.start(t, "mira", "one")
			id := p.lastTurn(t, w).ID
			tc.reach(t, p, w)

			works, err := g.read.WorksOf(t.Context(), []string{id})

			require.NoError(t, err)
			require.Len(t, works, 1)
			assert.Equal(t, id, works[0].Message)
			assert.Equal(t, tc.state, works[0].State)
			assert.Equal(t, tc.started, works[0].StartedAt != nil)
		})
	}
}

func TestRunTurns_LeavesTheLeadsTurnsToThem(t *testing.T) {
	p, g := withGaram(t)
	w := p.start(t, "mira", "one")

	works, err := g.read.WorksOf(t.Context(), []string{"lead-turn", p.lastTurn(t, w).ID})
	require.NoError(t, err)
	require.NoError(t, g.read.StopWork(t.Context(), "lead-turn"))

	require.Len(t, works, 2)
	assert.Equal(t, []string{"lead-turn"}, g.stopped)
	got, err := p.repository.Worker(t.Context(), w.ID)
	require.NoError(t, err)
	assert.Equal(t, worker.StateWaiting, got.State)
}

func TestRunTurns_StoppingAWorkersTurnStopsTheWorker(t *testing.T) {
	p, g := withGaram(t)
	w := p.start(t, "mira", "one")
	p.round(t)
	id := p.lastTurn(t, w).ID

	require.NoError(t, g.read.StopWork(t.Context(), id))

	got, err := p.repository.Worker(t.Context(), w.ID)
	require.NoError(t, err)
	assert.Equal(t, worker.StateStopped, got.State)
	assert.Empty(t, g.stopped)
	assert.ErrorIs(t, g.read.StopWork(t.Context(), id), message.ErrEnded)
}
