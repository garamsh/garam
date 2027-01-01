package worker_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/worker"
)

// pc is the daemon, the leads and the rest the loop works with, faked,
// and the Service over them.
type pc struct {
	*bots
	service *worker.Service
	memory  uint64
	others  int
	// held says what holds a lead's workers.
	held map[string]worker.Why
	// messages are what each side Bot was given, by message, and gives
	// how often. early counts those given before a Follow saw their turn
	// in hand.
	messages map[string]worker.Progress
	gives    map[string]int
	early    int
	// crash has Give fail as an app that ends there would leave it: the
	// daemon holds the message and the caller hears nothing of it.
	crash bool
}

func (p *pc) Memory(context.Context) (uint64, error)       { return p.memory, nil }
func (p *pc) Declare(context.Context, worker.Worker) error { return nil }
func (p *pc) Give(_ context.Context, side, id, _ string) error {
	if !p.followed[id] {
		p.early++
	}
	p.messages[id] = worker.Progress{Given: true}
	p.gives[id]++
	p.running[side] = true
	if p.crash {
		return errors.New("the app ended")
	}
	return nil
}

func (p *pc) Read(_ context.Context, _, id string) (worker.Progress, error) {
	return p.messages[id], nil
}

func (p *pc) InHand(context.Context) (int, error) { return p.others, nil }
func (p *pc) Held(_ context.Context, bot string) (worker.Why, time.Time, error) {
	return p.held[bot], time.Time{}, nil
}

func newPC(t *testing.T, gibibytes uint64) *pc {
	t.Helper()
	p := &pc{
		bots: newBots(t), memory: gibibytes << 30, held: map[string]worker.Why{},
		messages: map[string]worker.Progress{}, gives: map[string]int{},
	}
	p.restart()
	return p
}

// restart is the app started again over what it kept.
func (p *pc) restart() {
	p.service = worker.NewService(p.repository, p, p, p, p, p.clock)
}

func (p *pc) start(t *testing.T, bot, name string) worker.Worker {
	t.Helper()
	p.now = p.now.Add(time.Second)
	w, err := p.service.Start(t.Context(), draft(bot, name))
	require.NoError(t, err)
	return w
}

func (p *pc) round(t *testing.T) {
	t.Helper()
	require.NoError(t, p.service.Round(t.Context()))
}

func (p *pc) states(t *testing.T) map[string]worker.State {
	t.Helper()
	all, err := p.repository.Workers(t.Context(), "")
	require.NoError(t, err)
	states := map[string]worker.State{}
	for _, w := range all {
		states[w.Name] = w.State
	}
	return states
}

func (p *pc) turn(t *testing.T, w worker.Worker) worker.Turn {
	t.Helper()
	d, err := p.service.Read(t.Context(), w.ID)
	require.NoError(t, err)
	return d.Turns[len(d.Turns)-1]
}

func (p *pc) end(t *testing.T, w worker.Worker, result string) {
	t.Helper()
	p.messages[p.turn(t, w).ID] = worker.Progress{Given: true, Ended: true, Result: result}
}

func TestService_GivesAsManyTurnsAsThePCHasRoomFor(t *testing.T) {
	// The limit of all bots is half the PC's memory.
	for limit, want := range map[uint64]int{4: 1, 8: 3, 16: 7, 32: 15, 0: 1} {
		p := newPC(t, limit)
		for i := range 20 {
			p.start(t, "scout", fmt.Sprint(i))
		}
		p.round(t)
		p.round(t)
		assert.Len(t, p.running, want, "%d GiB of bots", limit)
	}
}

func TestService_AChatsTurnPutsTheNextStartOff(t *testing.T) {
	p := newPC(t, 8)
	p.others = 2
	first, second, third := p.start(t, "scout", "a"), p.start(t, "scout", "b"), p.start(t, "scout", "c")
	p.round(t)
	assert.Len(t, p.running, 1, "one worker is always at work")
	p.others = 4
	p.end(t, first, "done")
	p.round(t)
	assert.Equal(t, map[string]worker.State{"a": worker.StateDone, "b": worker.StateWorking, "c": worker.StateWaiting}, p.states(t))
	p.others = 0
	p.round(t)
	assert.Len(t, p.running, 2)
	assert.True(t, p.running[second.SideBot] && p.running[third.SideBot])
	assert.False(t, p.running[first.SideBot], "a worker's bot stops with its turn")
}

func TestService_TakesTheLeadsByTurns(t *testing.T) {
	p := newPC(t, 4)
	first := p.start(t, "scout", "0")
	for i := range 29 {
		p.start(t, "scout", fmt.Sprint(i+1))
	}
	other := p.start(t, "mira", "other")
	p.round(t)
	assert.Equal(t, map[string]bool{first.SideBot: true}, p.running)
	p.end(t, first, "done")
	p.round(t)
	assert.Equal(t, map[string]bool{other.SideBot: true}, p.running)
}

func TestService_EndsATurnPastSixHours(t *testing.T) {
	p := newPC(t, 8)
	w := p.start(t, "scout", "a")
	p.round(t)
	p.now = p.now.Add(worker.MaxTurn - time.Second)
	p.round(t)
	assert.Equal(t, worker.StateWorking, p.states(t)["a"])
	p.now = p.now.Add(time.Second)
	p.round(t)
	assert.Equal(t, worker.StateFailed, p.states(t)["a"])
	assert.Equal(t, worker.WhyTooLong, p.turn(t, w).Failed)
	assert.Empty(t, p.running)
}

func TestService_GivesATurnOnceThoughTheAppEndsAsItDoes(t *testing.T) {
	p := newPC(t, 8)
	w := p.start(t, "scout", "a")
	p.crash = true
	require.Error(t, p.service.Round(t.Context()))
	p.crash = false
	p.restart()
	p.round(t)
	p.round(t)
	assert.Equal(t, 1, p.gives[p.turn(t, w).ID])
	p.end(t, w, "all pass")
	p.noFollow = true
	p.restart()
	require.Error(t, p.service.Round(t.Context()))
	assert.Equal(t, worker.TurnGiven, p.turn(t, w).State, "a restart reads no turn before its bot holds what it may now")
	p.noFollow = false
	p.round(t)
	assert.Empty(t, p.followed, "an ended turn is followed by its bot holding nothing")
	assert.Equal(t, "all pass", p.turn(t, w).Result)
	assert.Equal(t, 1, p.gives[p.turn(t, w).ID])
}

func TestService_GivesAKeptTurnTheDaemonNeverHad(t *testing.T) {
	p := newPC(t, 8)
	w := p.start(t, "scout", "a")
	p.round(t)
	delete(p.messages, p.turn(t, w).ID)
	p.restart()
	p.round(t)
	assert.Equal(t, 2, p.gives[p.turn(t, w).ID])
}

func TestService_BeginsNothingWhereASideBotCannotBeGivenWhatItHolds(t *testing.T) {
	p := newPC(t, 8)
	w := p.start(t, "scout", "a")
	p.noFollow = true
	require.Error(t, p.service.Round(t.Context()))
	assert.Empty(t, p.gives)
	assert.Equal(t, worker.TurnQueued, p.turn(t, w).State)
	p.noFollow = false
	p.round(t)
	assert.Equal(t, 1, p.gives[p.turn(t, w).ID])
}

func TestService_GivesNoTurnItsBotWasNotFollowedFor(t *testing.T) {
	p := newPC(t, 8)
	w := p.start(t, "scout", "a")
	// The first Follow of the app, the one before the turn is kept, and
	// then the one that follows it being in hand.
	p.failFollow = 3
	require.Error(t, p.service.Round(t.Context()))
	assert.Empty(t, p.gives)
	p.round(t)
	assert.Equal(t, 1, p.gives[p.turn(t, w).ID])
	assert.Zero(t, p.early)
}

func TestService_HoldsTheWorkersOfALeadThatIsStopped(t *testing.T) {
	p := newPC(t, 8)
	w := p.start(t, "scout", "a")
	p.round(t)
	p.held["scout"] = worker.WhyStopSwitch
	p.round(t)
	assert.Empty(t, p.running)
	assert.Empty(t, p.followed)
	got, err := p.repository.Worker(t.Context(), w.ID)
	require.NoError(t, err)
	assert.Equal(t, []any{worker.StateWaiting, worker.WhyStopSwitch}, []any{got.State, got.Why})
	p.now = p.now.Add(2 * worker.MaxTurn)
	p.round(t)
	assert.Empty(t, p.running, "held, it begins nothing")
	delete(p.held, "scout")
	p.round(t)
	assert.Equal(t, worker.StateWorking, p.states(t)["a"], "the time it was held is no part of the turn's")
	assert.Len(t, p.running, 1)
}

func TestService_ShowsWhatATurnWaitsFor(t *testing.T) {
	p := newPC(t, 8)
	w := p.start(t, "scout", "a")
	p.round(t)
	p.messages[p.turn(t, w).ID] = worker.Progress{Given: true, Waits: worker.WhySignIn}
	p.round(t)
	assert.Equal(t, worker.StateWaiting, p.states(t)["a"])
	p.messages[p.turn(t, w).ID] = worker.Progress{Given: true}
	p.round(t)
	assert.Equal(t, worker.StateWorking, p.states(t)["a"])
}
