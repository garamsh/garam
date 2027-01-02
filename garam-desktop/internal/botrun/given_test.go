package botrun_test

import (
	"testing"
	"time"

	"github.com/garamsh/garam/lib/errorx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/botrun"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
)

// given begins given work for bot and answers its turn.
func (p *pc) given(t *testing.T, bot string, rows ...string) string {
	t.Helper()
	turn, held, err := p.BeginGiven(t.Context(), bot, rows, false)
	require.NoError(t, err)
	require.NotEmpty(t, held.ID)
	return turn
}

func (p *pc) pass(t *testing.T) {
	t.Helper()
	require.NoError(t, p.Pass(t.Context()))
}

// TestBeginGiven_IsTheRunOfTheTurnThatFollows holds that the turn of given
// work is done in the run its rows began, whose end is that turn's.
func TestBeginGiven_IsTheRunOfTheTurnThatFollows(t *testing.T) {
	p := newPC(t)
	p.garam.takes = []string{"a"}

	turn, held, err := p.BeginGiven(t.Context(), "mira", []string{"a", "b"}, false)
	require.NoError(t, err)
	assert.Equal(t, []string{"a"}, held.Rows, "what garam took, and not what was asked")
	p.turns.at(turn, message.WorkWaiting)
	require.NoError(t, p.Begin(t.Context(), "mira", turn, message.RunStart{Given: true}))
	p.turns.at(turn, message.WorkRunning)

	assert.Equal(t, "run-1", p.of(t, "mira", turn))
	assert.Equal(t, 1, p.garam.asks, "the turn begins no run of its own")
	assert.Equal(t, []string{"a", "b"}, p.garam.begun[0].Rows)
	assert.False(t, p.garam.begun[0].ByPerson)

	p.turns.at(turn, message.WorkDone)
	p.pass(t)
	assert.Equal(t, map[string]botrun.Ending{"run-1": botrun.EndedDone}, p.garam.ended)
	assert.Empty(t, p.runs(t))
}

// TestBeginGiven_AnAnswerThatWasLostBeginsNoSecondRun holds that the same
// request is sent again, and the rows are those asked for first.
func TestBeginGiven_AnAnswerThatWasLostBeginsNoSecondRun(t *testing.T) {
	p := newPC(t)
	p.garam.lost = 1
	_, _, err := p.BeginGiven(t.Context(), "mira", []string{"a"}, false)
	require.Error(t, err)
	p.restart(t)
	p.clock = p.clock.Add(20 * time.Second)

	_, held, err := p.BeginGiven(t.Context(), "mira", []string{"b"}, false)

	require.NoError(t, err)
	assert.Equal(t, "run-1", held.ID)
	assert.Equal(t, []string{"a"}, held.Rows)
	assert.Len(t, p.garam.begun, 1)
}

// TestBeginGiven_TellsGaramOfOutsideWordsInWhatBeganIt holds that the run
// bears the mark from its start, also where garam's answer was lost and
// does not say it.
func TestBeginGiven_TellsGaramOfOutsideWordsInWhatBeganIt(t *testing.T) {
	p := newPC(t)
	p.garam.lost = 1
	_, _, err := p.BeginGiven(t.Context(), "mira", []string{"a"}, true)
	require.Error(t, err)
	p.restart(t)
	p.clock = p.clock.Add(20 * time.Second)

	_, held, err := p.BeginGiven(t.Context(), "mira", []string{"b"}, false)

	require.NoError(t, err)
	assert.True(t, p.garam.begun[0].Outside)
	assert.True(t, held.Outside)
}

// TestPass_EndsARunWhoseTurnWasNeverMade holds an app closed between the
// run and its turn: the rows wait again, and no work is done twice.
func TestPass_EndsARunWhoseTurnWasNeverMade(t *testing.T) {
	p := newPC(t)
	turn := p.given(t, "mira", "a")
	p.restart(t)

	p.pass(t)
	assert.Empty(t, p.garam.ended, "the turn may be about to be made")
	p.clock = p.clock.Add(time.Minute)
	p.pass(t)

	assert.Equal(t, map[string]botrun.Ending{"run-1": botrun.EndedNotBegun}, p.garam.ended)
	assert.ErrorIs(t, p.Begin(t.Context(), "mira", turn, message.RunStart{Given: true}), message.ErrRunStopped,
		"the turn is not given without the run it was for")
}

// TestPass_EndsARunGaramBeganAndThisPCDidNotHearOf holds the same where
// garam's answer was lost too.
func TestPass_EndsARunGaramBeganAndThisPCDidNotHearOf(t *testing.T) {
	p := newPC(t)
	p.garam.lost = 1
	_, _, err := p.BeginGiven(t.Context(), "mira", []string{"a"}, false)
	require.Error(t, err)

	p.clock = p.clock.Add(time.Minute)
	p.pass(t)

	assert.Equal(t, map[string]botrun.Ending{"run-1": botrun.EndedNotBegun}, p.garam.ended)
	assert.Empty(t, p.runs(t))
}

func TestBeginGiven_KeepsNothingOfARefusal(t *testing.T) {
	limit := &botrun.LimitError{After: time.Minute, Err: errRefused}
	for name, refused := range map[string]error{"its rule": errRefused, "its limit": limit} {
		t.Run(name, func(t *testing.T) {
			p := newPC(t)
			p.garam.refused = refused

			_, _, err := p.BeginGiven(t.Context(), "mira", []string{"a"}, false)

			require.ErrorIs(t, err, refused)
			assert.Equal(t, errorx.KindOf(refused), errorx.KindOf(err), "its kind is read off it")
			assert.Empty(t, p.runs(t))
			p.garam.refused = nil
			require.NoError(t, p.Begin(t.Context(), "mira", "m1", message.RunStart{ByPerson: true}),
				"the owner's turn is not held by it")
		})
	}
}

func TestBeginGiven_OfABotThatActsNowhereIsNone(t *testing.T) {
	p := newPC(t)

	_, _, err := p.BeginGiven(t.Context(), "jin", []string{"a"}, false)

	require.ErrorIs(t, err, registeredbot.ErrNotRegistered)
	assert.Zero(t, p.garam.asks)
}

// TestBeginGiven_EndsTheTurnBeforeFirst holds that two runs of one bot
// are never open at once.
func TestBeginGiven_EndsTheTurnBeforeFirst(t *testing.T) {
	p := newPC(t)
	require.NoError(t, p.Begin(t.Context(), "mira", "m1", message.RunStart{ByPerson: true}))
	p.turns.at("m1", message.WorkDone)

	turn := p.given(t, "mira", "a")

	assert.Equal(t, botrun.EndedDone, p.garam.ended["run-1"])
	assert.Equal(t, "run-2", p.of(t, "mira", turn))
}

// TestBeginGiven_TakesNoRunOfAKindItDoesNotKnow holds an answer that is of
// no given work.
func TestBeginGiven_TakesNoRunOfAKindItDoesNotKnow(t *testing.T) {
	p := newPC(t)
	p.garam.kind = "schedule"

	_, _, err := p.BeginGiven(t.Context(), "mira", []string{"a"}, false)

	require.Error(t, err)
	assert.Equal(t, map[string]botrun.Ending{"run-1": botrun.EndedNotBegun}, p.garam.ended)
	assert.Empty(t, p.runs(t))
}

// TestBeginGiven_ARunThatIsOverStartsNothing holds a request heard of only
// after garam cut the run off.
func TestBeginGiven_ARunThatIsOverStartsNothing(t *testing.T) {
	p := newPC(t)
	p.garam.stops["run-1"] = true

	_, _, err := p.BeginGiven(t.Context(), "mira", []string{"a"}, false)

	require.ErrorIs(t, err, botrun.ErrOver)
	assert.Empty(t, p.runs(t))
}

func TestEndGiven_EndsTheRunAsItIsTold(t *testing.T) {
	p := newPC(t)
	turn := p.given(t, "mira", "a")

	require.NoError(t, p.EndGiven(t.Context(), "mira", turn, botrun.EndedNotChosen))
	require.NoError(t, p.EndGiven(t.Context(), "mira", "unknown", botrun.EndedNotChosen))

	assert.Equal(t, map[string]botrun.Ending{"run-1": botrun.EndedNotChosen}, p.garam.ended)
	assert.Empty(t, p.runs(t))
}

// TestBegin_GivenWorkOfABotThatIsRegisteredNoMoreIsNotDone holds that its
// turn is not done with no run.
func TestBegin_GivenWorkOfABotThatIsRegisteredNoMoreIsNotDone(t *testing.T) {
	p := newPC(t)
	turn := p.given(t, "mira", "a")
	delete(p.registered.bots, "mira")

	assert.ErrorIs(t, p.Begin(t.Context(), "mira", turn, message.RunStart{Given: true}), message.ErrRunStopped)
}
