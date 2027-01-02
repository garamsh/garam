package worker_test

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/worker"
)

// held is a message the faked daemon holds for a side Bot.
type held struct {
	side          string
	done          bool
	result        string
	failed, waits worker.Why
	until         time.Time
}

// pc is the daemon, the leads and the rest the loop works with, faked,
// and the Service over them. The daemon holds messages as the real one
// does: it changes none it holds, a stopped Bot keeps its waiting ones,
// and a Bot that runs again takes every one still waiting.
type pc struct {
	*bots
	service *worker.Service
	memory  uint64
	others  int
	// held says what holds a lead's workers.
	held     map[string]worker.Why
	messages map[string]*held
	off      map[string]bool
	gone     map[string]bool
	// deleted holds the lead Bots the daemon holds no longer, remade
	// those made again under their names, and isolated how the
	// isolation of each stands.
	deleted  map[string]bool
	remade   map[string]string
	isolated map[string]string
	// takes is how often a Bot took up each message, and early counts
	// those given before a Follow saw their turn in hand.
	takes map[string]int
	early int
	// crash has Give fail as an app that ends there would leave it: the
	// daemon holds the message and the caller hears nothing of it.
	crash bool
	disk  disk
	// switched is the stop switch turned on while the loop runs.
	switched atomic.Bool
	// stops hears each side Bot that was suspended, where set.
	stops chan string
	// failDeclare has every Declare fail, and noRead every Read.
	failDeclare, noRead bool
	declared            int
	// unsaid are the messages that were deleted.
	unsaid map[string]bool
}

func (p *pc) Memory(context.Context) (uint64, error) { return p.memory, nil }
func (p *pc) Declare(context.Context, worker.Worker) error {
	p.declared++
	if p.failDeclare {
		return errors.New("the daemon is off")
	}
	return nil
}

func (p *pc) Give(_ context.Context, side, id, _ string) error {
	if !p.followed[id] {
		p.early++
	}
	_, had := p.messages[id]
	if !had {
		p.messages[id] = &held{side: side}
	}
	for other, m := range p.messages {
		starts := m.side == side && !m.done && p.off[side]
		if starts || (other == id && !had && !p.off[side]) {
			p.takes[other]++
		}
	}
	delete(p.off, side)
	p.running[side] = true
	if p.crash {
		return errors.New("the app ended")
	}
	return nil
}

func (p *pc) Read(_ context.Context, side, id string) (worker.Progress, error) {
	if p.noRead {
		return worker.Progress{}, errors.New("the daemon is off")
	}
	m := p.messages[id]
	switch {
	case p.gone[side]:
		return worker.Progress{}, worker.ErrGone
	case m == nil:
		return worker.Progress{}, nil
	}
	return worker.Progress{
		Given: true, Stopped: !m.done && p.off[side], Ended: m.done, Result: m.result, Failed: m.failed,
		Waits: m.waits, Until: m.until,
	}, nil
}

func (p *pc) Suspend(_ context.Context, side string) error {
	p.off[side] = true
	delete(p.running, side)
	if p.stops != nil {
		p.stops <- side
	}
	return nil
}

func (p *pc) End(ctx context.Context, side string, ids []string) error {
	p.off[side] = true
	for _, id := range ids {
		if m := p.messages[id]; m != nil && !m.done {
			m.done, m.failed = true, "cancelled"
		}
	}
	return p.bots.End(ctx, side, ids)
}

func (p *pc) InHand(context.Context) (int, error) { return p.others, nil }

// Identities names every lead the tests start workers for, but the
// deleted ones.
func (p *pc) Identities(ctx context.Context) (map[string]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	all := map[string]string{}
	for _, bot := range []string{"scout", "mira", "noor", "kit"} {
		if !p.deleted[bot] {
			all[bot] = bot + "-1"
		}
	}
	for bot, identity := range p.remade {
		all[bot] = identity
	}
	return all, nil
}

func (p *pc) Isolation(_ context.Context, bot string) (string, error) { return p.isolated[bot], nil }

func (p *pc) Held(_ context.Context, bot string) (worker.Why, time.Time, error) {
	if p.switched.Load() {
		return worker.WhyStopSwitch, time.Time{}, nil
	}
	return p.held[bot], time.Time{}, nil
}

func newPC(t *testing.T, gibibytes uint64) *pc {
	t.Helper()
	p := &pc{
		bots: newBots(t), memory: gibibytes << 30, held: map[string]worker.Why{},
		messages: map[string]*held{}, remade: map[string]string{}, isolated: map[string]string{}, off: map[string]bool{}, gone: map[string]bool{}, takes: map[string]int{},
	}
	p.restart()
	return p
}

// restart is the app started again over what it kept.
func (p *pc) restart() {
	p.service = worker.NewService(p.repository, p, p, p, p, p, p, p.clock)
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
	m := p.messages[p.turn(t, w).ID]
	m.done, m.result = true, result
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
	assert.Equal(t, 1, p.takes[p.turn(t, w).ID])
	p.end(t, w, "all pass")
	p.round(t)
	assert.Equal(t, "all pass", p.turn(t, w).Result)
	assert.Equal(t, 1, p.takes[p.turn(t, w).ID])
}

func TestService_GivesAKeptTurnTheDaemonNeverHad(t *testing.T) {
	p := newPC(t, 8)
	w := p.start(t, "scout", "a")
	p.round(t)
	delete(p.messages, p.turn(t, w).ID)
	p.off[w.SideBot] = true
	p.restart()
	p.round(t)
	assert.Equal(t, 2, p.takes[p.turn(t, w).ID])
	assert.NotNil(t, p.messages[p.turn(t, w).ID])
}

func TestService_BeginsNothingWhereASideBotCannotBeGivenWhatItHolds(t *testing.T) {
	p := newPC(t, 8)
	w := p.start(t, "scout", "a")
	p.noFollow = true
	require.Error(t, p.service.Round(t.Context()))
	assert.Empty(t, p.takes)
	assert.Equal(t, worker.TurnQueued, p.turn(t, w).State)
	p.noFollow = false
	p.round(t)
	assert.Equal(t, 1, p.takes[p.turn(t, w).ID])
}

func TestService_GivesNoTurnItsBotWasNotFollowedFor(t *testing.T) {
	p := newPC(t, 8)
	w := p.start(t, "scout", "a")
	// The first Follow of the app, the one before the turn is kept, and
	// then the one that follows it being in hand.
	p.failFollow = 3
	require.Error(t, p.service.Round(t.Context()))
	assert.Empty(t, p.takes)
	p.round(t)
	assert.Equal(t, 1, p.takes[p.turn(t, w).ID])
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

// tell queues words for w and gives them.
func (p *pc) tell(t *testing.T, w worker.Worker, words string) {
	t.Helper()
	_, err := p.service.Tell(t.Context(), w.ID, words)
	require.NoError(t, err)
	p.round(t)
}

func TestService_AnEndedTurnsMessageNeverRunsAgain(t *testing.T) {
	stop := func(t *testing.T, p *pc, w worker.Worker) {
		_, err := p.service.Stop(t.Context(), w.ID, worker.WhyByPerson)
		require.NoError(t, err)
	}
	for name, ended := range map[string]func(*testing.T, *pc, worker.Worker){
		"a person's stop": stop,
		"six hours": func(t *testing.T, p *pc, _ worker.Worker) {
			p.now = p.now.Add(worker.MaxTurn)
			p.round(t)
		},
		"a person's stop of a turn taken back": func(t *testing.T, p *pc, w worker.Worker) {
			p.held["scout"] = worker.WhyStopSwitch
			p.round(t)
			delete(p.held, "scout")
			stop(t, p, w)
		},
	} {
		t.Run(name, func(t *testing.T) {
			p := newPC(t, 8)
			w := p.start(t, "scout", "a")
			p.round(t)
			first := p.turn(t, w).ID
			ended(t, p, w)
			p.tell(t, w, "something else")
			assert.Equal(t, 1, p.takes[first])
			assert.Equal(t, 1, p.takes[p.turn(t, w).ID])
		})
	}
}

func TestService_ATurnTakenBackGoesOnUnderItsMessage(t *testing.T) {
	p := newPC(t, 8)
	w := p.start(t, "scout", "a")
	p.round(t)
	id := p.turn(t, w).ID
	p.held["scout"] = worker.WhyStopSwitch
	p.round(t)
	delete(p.held, "scout")
	p.round(t)
	assert.Equal(t, 2, p.takes[id], "the bot takes up the message it was stopped in")
	assert.Len(t, p.messages, 1)
	assert.Equal(t, worker.StateWorking, p.states(t)["a"])

	// The app ends between stopping the bot and taking the turn back.
	require.NoError(t, p.Suspend(t.Context(), w.SideBot))
	p.restart()
	p.round(t)
	assert.Equal(t, 3, p.takes[id])
	assert.True(t, p.running[w.SideBot])
}

func TestService_AUsageLimitsWaitLeavesThePlaceAndIsNoPartOfTheTurn(t *testing.T) {
	p := newPC(t, 4)
	w, other := p.start(t, "scout", "a"), p.start(t, "scout", "b")
	p.round(t)
	p.now = p.now.Add(4 * time.Hour)
	until := p.now.Add(5 * time.Hour)
	id := p.turn(t, w).ID
	p.messages[id].waits, p.messages[id].until = worker.WhyUsageLimit, until
	p.round(t)
	assert.Equal(t, map[string]bool{other.SideBot: true}, p.running, "the place goes to another")
	got, err := p.repository.Worker(t.Context(), w.ID)
	require.NoError(t, err)
	assert.Equal(t, worker.WhyUsageLimit, got.Why)
	assert.True(t, until.Equal(got.Until))

	p.end(t, other, "done")
	p.now = until.Add(-time.Second)
	p.round(t)
	assert.Empty(t, p.running, "not before the limit ends")
	p.messages[id].waits, p.messages[id].until = "", time.Time{}
	p.now = until
	p.round(t)
	assert.Equal(t, 2, p.takes[id])
	p.now = p.now.Add(2*time.Hour - time.Second)
	p.round(t)
	assert.Equal(t, worker.StateWorking, p.states(t)["a"], "four hours ran, and the five waited are no part of it")
	p.now = p.now.Add(time.Second)
	p.round(t)
	assert.Equal(t, worker.WhyTooLong, p.turn(t, w).Failed)
}

func TestService_TriesASignInsWaitAgainNowAndThen(t *testing.T) {
	p := newPC(t, 8)
	w := p.start(t, "scout", "a")
	p.round(t)
	id := p.turn(t, w).ID
	p.messages[id].waits = worker.WhySignIn
	p.round(t)
	assert.Empty(t, p.running)
	p.messages[id].waits = ""
	p.now = p.now.Add(4 * time.Minute)
	p.round(t)
	assert.Empty(t, p.running)
	p.now = p.now.Add(time.Minute)
	p.round(t)
	assert.Equal(t, worker.StateWorking, p.states(t)["a"])
}

func TestService_FailsATurnWhoseBotIsGone(t *testing.T) {
	p := newPC(t, 8)
	w := p.start(t, "scout", "a")
	p.round(t)
	p.gone[w.SideBot] = true
	p.round(t)
	assert.Equal(t, worker.WhyBotGone, p.turn(t, w).Failed)
}

func TestService_FollowsAgainAfterAFollowThatFailed(t *testing.T) {
	for name, act := range map[string]func(*testing.T, *pc, worker.Worker){
		"a turn that ends": func(t *testing.T, p *pc, w worker.Worker) {
			p.end(t, w, "done")
			require.Error(t, p.service.Round(t.Context()))
		},
		"a turn that is taken back": func(t *testing.T, p *pc, _ worker.Worker) {
			p.held["scout"] = worker.WhyStopSwitch
			require.Error(t, p.service.Round(t.Context()))
		},
		"a worker that is stopped": func(t *testing.T, p *pc, w worker.Worker) {
			_, err := p.service.Stop(t.Context(), w.ID, worker.WhyByPerson)
			require.Error(t, err)
		},
	} {
		t.Run(name, func(t *testing.T) {
			p := newPC(t, 8)
			w := p.start(t, "scout", "a")
			p.round(t)
			p.noFollow = true
			act(t, p, w)
			assert.NotEmpty(t, p.followed)
			p.noFollow = false
			p.round(t)
			assert.Empty(t, p.followed)
		})
	}
}

func TestService_HoldsAStoppedLeadsWorkersThoughFollowFails(t *testing.T) {
	p := newPC(t, 8)
	p.start(t, "scout", "a")
	p.round(t)
	p.noFollow = true
	p.restart()
	p.held["scout"] = worker.WhyStopSwitch
	require.Error(t, p.service.Round(t.Context()))
	assert.Empty(t, p.running)
}

// writes counts the changes of the repository a round makes.
type writes struct {
	worker.Repository
	count int
}

func (w *writes) Apply(ctx context.Context, id string, e worker.Event, at time.Time) (worker.Worker, error) {
	w.count++
	return w.Repository.Apply(ctx, id, e, at)
}

func (w *writes) BeginTurn(ctx context.Context, turn string, at time.Time) (worker.Worker, error) {
	w.count++
	return w.Repository.BeginTurn(ctx, turn, at)
}

func (w *writes) RequeueTurn(ctx context.Context, turn string, held worker.Event, at time.Time) (worker.Worker, error) {
	w.count++
	return w.Repository.RequeueTurn(ctx, turn, held, at)
}

func (w *writes) EndTurn(ctx context.Context, turn, result string, failed worker.Why, at time.Time) (worker.Worker, error) {
	w.count++
	return w.Repository.EndTurn(ctx, turn, result, failed, at)
}

func TestService_WritesNothingInARoundThatChangesNothing(t *testing.T) {
	p := newPC(t, 4)
	counted := &writes{Repository: p.repository}
	p.service = worker.NewService(counted, p, p, p, p, p, p, p.clock)
	first := p.start(t, "scout", "0")
	for i := range 29 {
		p.start(t, "scout", fmt.Sprint(i+1))
	}
	p.start(t, "mira", "held")
	p.held["mira"] = worker.WhyStopSwitch
	p.round(t)
	m := p.messages[p.turn(t, first).ID]
	m.waits = worker.WhySignIn
	p.round(t)
	p.round(t)
	counted.count = 0
	p.now = p.now.Add(2 * time.Second)
	p.round(t)
	assert.Zero(t, counted.count)
}

// A deleted lead's workers are forgotten, and their Bots then hold
// nothing: what is copied to the gateway for them goes by these records.
func TestBotGone_ForgetsTheWorkersAndHasTheirBotsHoldNothing(t *testing.T) {
	p := newPC(t, 64)
	w, other := p.start(t, "scout", "one"), p.start(t, "mira", "one")
	p.round(t)
	require.NoError(t, p.service.BotLeaving(t.Context(), "scout"))
	require.ErrorIs(t, p.service.BotGone(t.Context(), "scout"), worker.ErrState)
	p.deleted = map[string]bool{"scout": true}

	p.failFollow = 1
	require.Error(t, p.service.BotGone(t.Context(), "scout"))

	_, err := p.service.Read(t.Context(), w.ID)
	assert.ErrorIs(t, err, worker.ErrUnknown)
	_, err = p.service.Read(t.Context(), other.ID)
	assert.NoError(t, err)
}

// While a lead's workers are held none of them starts or takes a turn,
// and another lead's do.
func TestHoldBots_HasNoWorkerOfTheBotBegin(t *testing.T) {
	p := newPC(t, 64)
	w := p.start(t, "scout", "one")
	release := p.service.HoldBots([]string{"scout"})

	_, err := p.service.Start(t.Context(), draft("scout", "two"))
	assert.ErrorIs(t, err, worker.ErrHeld)
	other := p.start(t, "mira", "one")
	p.round(t)
	assert.Equal(t, worker.TurnQueued, p.turn(t, w).State)
	assert.Equal(t, worker.TurnGiven, p.turn(t, other).State)
	unfinished, err := p.service.Unfinished(t.Context(), "scout")
	require.NoError(t, err)
	assert.True(t, unfinished)

	require.NoError(t, p.service.StopBot(t.Context(), "scout", worker.WhyByPerson))
	release()
	p.round(t)

	d, err := p.service.Read(t.Context(), w.ID)
	require.NoError(t, err)
	assert.Equal(t, worker.StateStopped, d.State)
	unfinished, err = p.service.Unfinished(t.Context(), "scout")
	require.NoError(t, err)
	assert.False(t, unfinished)
	p.start(t, "scout", "two")
}

// Copying holds no other change, so a switch or a deletion may begin and
// end within it: the worker then gets no copies.
func TestRound_GivesNoTurnForALeadChangedWhileItsCopiesWereMade(t *testing.T) {
	for name, change := range map[string]func(p *pc){
		"its isolation switched": func(p *pc) {
			release := p.service.HoldBots([]string{"scout"})
			p.isolated["scout"] = "switched"
			release()
		},
		"it was deleted":    func(p *pc) { p.deleted = map[string]bool{"scout": true} },
		"it was made again": func(p *pc) { p.remade["scout"] = "scout-2" },
	} {
		t.Run(name, func(t *testing.T) {
			p := newPC(t, 64)
			d := draft("scout", "one")
			d.Clones = []worker.Clone{{Folder: "repo", Name: "repo", Branch: "main"}}
			p.disk.onClone = func() { change(p) }
			w, err := p.service.Start(t.Context(), d)
			require.NoError(t, err)

			assert.ErrorIs(t, p.service.Round(t.Context()), worker.ErrLeadChanged)

			// One made again under its name has its records forgotten.
			all, err := p.repository.Workers(t.Context(), "scout")
			require.NoError(t, err)
			for _, got := range all {
				assert.Equal(t, worker.StateFailed, got.State)
			}
			assert.Empty(t, p.messages, "no turn was given")
			assert.Contains(t, p.disk.removed, w.SideBot, "what was made for it is removed")
		})
	}
}

// A deletion that ended has nothing left to wait for its caller, and its
// workers' records are removed though the caller left.
func TestBotGone_GoesOnThoughItsCallerLeft(t *testing.T) {
	p := newPC(t, 64)
	w := p.start(t, "scout", "one")
	p.deleted = map[string]bool{"scout": true}
	left, cancel := context.WithCancel(t.Context())
	cancel()

	require.NoError(t, p.service.BotGone(left, "scout"))

	_, err := p.service.Read(t.Context(), w.ID)
	assert.ErrorIs(t, err, worker.ErrUnknown)
}

// unlisted is Leads whose bots cannot be listed.
type unlisted struct{ *pc }

func (unlisted) Identities(context.Context) (map[string]string, error) {
	return nil, errors.New("the daemon is off")
}

func TestBotGone_KeepsTheRecordsWhereTheBotsCannotBeListed(t *testing.T) {
	p := newPC(t, 64)
	w := p.start(t, "scout", "one")
	p.deleted = map[string]bool{"scout": true}
	s := worker.NewService(p.repository, p, p, p, unlisted{p}, p, p, p.clock)

	require.Error(t, s.BotGone(t.Context(), "scout"))

	_, err := p.service.Read(t.Context(), w.ID)
	assert.NoError(t, err)
}

// A bot deleted by a client that says nothing of it and made again under
// its name has none of the workers of the one before: they are forgotten
// before any turn of theirs is given.
func TestRound_ForgetsTheWorkersOfALeadMadeAgain(t *testing.T) {
	p := newPC(t, 64)
	old, other := p.start(t, "scout", "one"), p.start(t, "mira", "one")
	p.remade["scout"] = "scout-2"

	p.round(t)

	_, err := p.service.Read(t.Context(), old.ID)
	assert.ErrorIs(t, err, worker.ErrUnknown)
	assert.Equal(t, worker.TurnGiven, p.turn(t, other).State)
	assert.Len(t, p.messages, 1, "no turn of the old one was given")
	fresh := p.start(t, "scout", "one")
	p.round(t)
	assert.Equal(t, worker.TurnGiven, p.turn(t, fresh).State)
}

// A worker that asked takes a turn once answered, so its bot is not
// switched unasked.
func TestUnfinished_CountsAWorkerThatAsks(t *testing.T) {
	p := newPC(t, 64)
	w := p.start(t, "scout", "one")
	p.round(t)
	require.NoError(t, p.service.Ask(t.Context(), w.SideBot, p.turn(t, w).ID, "which one?"))
	p.end(t, w, "")
	p.round(t)
	got, err := p.service.Read(t.Context(), w.ID)
	require.NoError(t, err)
	require.Equal(t, worker.StateAsking, got.State)

	unfinished, err := p.service.Unfinished(t.Context(), "scout")

	require.NoError(t, err)
	assert.True(t, unfinished)
}

// Between turns a worker has no process, and its next turn starts its
// bot again (ADR-0505 decision 12).
func TestRound_StopsAWorkersBotOnceItsTurnEnded(t *testing.T) {
	p := newPC(t, 4)
	w := p.start(t, "scout", "a")
	p.round(t)
	require.True(t, p.running[w.SideBot])

	p.stops = make(chan string, 1)
	p.messages[p.turn(t, w).ID].done = true
	p.round(t)

	require.Len(t, p.stops, 1)
	assert.Equal(t, w.SideBot, <-p.stops)
	p.stops = nil
	_, err := p.service.Tell(t.Context(), w.ID, "again")
	require.NoError(t, err)
	p.round(t)
	assert.True(t, p.running[w.SideBot])
}

// A worker's tools are put for the turn it is about to be given, which is
// kept as in hand and not yet at the Bot: without them it cannot ask its
// lead.
func TestRound_ListsAWorkersToolsBeforeItsTurnIsGiven(t *testing.T) {
	p := newPC(t, 4)
	var listed []string
	p.service.ReadyBy(func(ctx context.Context, side, turn string) error {
		_, err := p.service.InTurn(ctx, side, turn)
		assert.Empty(t, p.messages, "the Bot holds no turn yet")
		listed = append(listed, side+" "+turn)
		return err
	})
	w := p.start(t, "scout", "a")

	p.round(t)

	assert.Equal(t, []string{w.SideBot + " " + p.turn(t, w).ID}, listed)
	assert.NotEmpty(t, p.messages)
}

// A list that cannot be put keeps no turn from being given.
func TestRound_GivesATurnWhoseToolsCouldNotBeListed(t *testing.T) {
	p := newPC(t, 4)
	off := errors.New("the daemon takes no list")
	p.service.ReadyBy(func(context.Context, string, string) error { return off })
	p.start(t, "scout", "a")

	assert.ErrorIs(t, p.service.Round(t.Context()), off)

	assert.NotEmpty(t, p.messages)
}

// The tools of a turn are listed with the Service left to others, who may
// change what the round read before it (ADR-0505 decision 12).
func TestRound_DeclaresNoDismissedWorker(t *testing.T) {
	p := newPC(t, 8)
	first, second := p.start(t, "scout", "a"), p.start(t, "scout", "b")
	p.service.ReadyBy(func(ctx context.Context, side, _ string) error {
		if side != first.SideBot {
			return nil
		}
		_, err := p.service.Dismiss(ctx, second.ID, worker.WhyByPerson)
		return err
	})

	p.round(t)

	assert.Equal(t, 1, p.declared, "a dismissed worker's bot is not made again")
}

func TestRound_GivesNoTurnOnceHeldWhileListing(t *testing.T) {
	p := newPC(t, 8)
	p.start(t, "scout", "a")
	p.service.ReadyBy(func(context.Context, string, string) error {
		p.switched.Store(true)
		return nil
	})

	p.round(t)

	assert.Empty(t, p.messages)
}

func TestRound_GivesNoTurnStoppedWhileListing(t *testing.T) {
	p := newPC(t, 8)
	w := p.start(t, "scout", "a")
	p.service.ReadyBy(func(ctx context.Context, _, _ string) error {
		_, err := p.service.Stop(ctx, w.ID, worker.WhyByPerson)
		return err
	})

	p.round(t)

	assert.Empty(t, p.messages)
}

func TestRound_ListsToolsForATurnKeptAsGiven(t *testing.T) {
	p := newPC(t, 8)
	w := p.start(t, "scout", "a")
	p.round(t)
	delete(p.messages, p.turn(t, w).ID)
	p.off[w.SideBot] = true
	p.restart()
	var listed []string
	p.service.ReadyBy(func(_ context.Context, side, _ string) error {
		listed = append(listed, side)
		return nil
	})

	p.round(t)

	assert.Equal(t, []string{w.SideBot}, listed)
}

func TestStart_StartsNoneOfAChatBeingDeletedOrWordsTakenAway(t *testing.T) {
	p := newPC(t, 8)
	release := p.service.HoldChat("scout")
	_, err := p.service.Start(t.Context(), draft("scout", "a"))
	require.ErrorIs(t, err, worker.ErrHeld)
	release()
	p.unsaid = map[string]bool{"task": true}
	_, err = p.service.Start(t.Context(), draft("scout", "a"))
	require.ErrorIs(t, err, worker.ErrState)
	p.unsaid = nil
	_, err = p.service.Start(t.Context(), draft("scout", "a"))
	require.NoError(t, err)
}

func TestDismissChat_LeavesAWorkerStartedAfterTheDeletionWasAsked(t *testing.T) {
	p := newPC(t, 8)
	p.start(t, "scout", "before")
	asked := p.now
	p.start(t, "scout", "after")

	require.NoError(t, p.service.DismissChat(t.Context(), "scout", "scout", asked))

	assert.Equal(t, map[string]worker.State{"before": worker.StateDismissed, "after": worker.StateWaiting}, p.states(t))
}
