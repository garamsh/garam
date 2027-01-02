package botrun_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/botrun"
	"github.com/garamsh/garam/garam-desktop/internal/message"
)

// beside begins the run of a turn of the side Bot side of mira's.
func (p *pc) beside(t *testing.T, side, turn string) {
	t.Helper()
	p.turns.at(turn, message.WorkRunning)
	require.NoError(t, p.Begin(t.Context(), "mira", turn, message.RunStart{Lane: side}))
}

func (p *pc) own(t *testing.T, turn string) {
	t.Helper()
	p.turns.at(turn, message.WorkRunning)
	require.NoError(t, p.Begin(t.Context(), "mira", turn, message.RunStart{ByPerson: true}))
}

func TestBegin_ASideBotsRunAndTheBotsOwnEndNeitherTheOther(t *testing.T) {
	for name, order := range map[string][]string{
		"the side bot after": {"", "worker-1", "worker-2"},
		"the bot after":      {"worker-1", "worker-2", ""},
	} {
		t.Run(name, func(t *testing.T) {
			p := newPC(t)

			for i, side := range order {
				turn := []string{"t1", "t2", "t3"}[i]
				if side == "" {
					p.own(t, turn)
					continue
				}
				p.beside(t, side, turn)
			}
			p.pass(t)

			assert.Empty(t, p.garam.ended)
			assert.Len(t, p.runs(t), 3)
		})
	}
}

// The next turn of a lane begins a run in place of the ended one's before
// any pass.
func TestBegin_ALanesNextTurnEndsThatLanesRunAlone(t *testing.T) {
	p := newPC(t)
	p.own(t, "t1")
	p.beside(t, "worker-1", "w1")
	p.beside(t, "worker-2", "w2")
	p.turns.at("t1", message.WorkDone)
	p.turns.at("w1", message.WorkDone)
	p.turns.at("w2", message.WorkDone)

	p.beside(t, "worker-1", "w3")

	assert.Equal(t, map[string]botrun.Ending{"run-2": botrun.EndedDone}, p.garam.ended)
}

func TestPass_EndsTheRunOfASideBotsEndedTurnAndSendsNoMailForIt(t *testing.T) {
	p := newPC(t)
	p.own(t, "t1")
	p.beside(t, "worker-1", "w1")
	p.registered.answered = nil
	p.turns.at("w1", message.WorkDone)

	p.pass(t)

	assert.Equal(t, map[string]botrun.Ending{"run-2": botrun.EndedDone}, p.garam.ended)
	assert.Empty(t, p.registered.answered)
	assert.Equal(t, "", p.of(t, "mira", "w1"))
	assert.Equal(t, "run-1", p.of(t, "mira", "t1"))
}

func TestInHand_IsTheBotsOwnRunAndNoSideBots(t *testing.T) {
	p := newPC(t)
	p.own(t, "t1")
	p.beside(t, "worker-1", "w1")

	assert.Equal(t, "run-1", p.inHand(t, "mira"))
	assert.Equal(t, "run-2", p.of(t, "mira", "w1"))

	p.restart(t)

	assert.Equal(t, "run-1", p.inHand(t, "mira"), "the lane is kept")
}

func TestOutside_TellsGaramOfTheSideBotsRun(t *testing.T) {
	p := newPC(t)
	p.own(t, "t1")
	p.beside(t, "worker-1", "w1")

	require.NoError(t, p.Outside(t.Context(), "mira", "w1"))

	assert.Equal(t, []string{"run-2"}, p.garam.outside)
}

func TestBegin_ASlowGaramForOneLaneIsAskedForTheBotsOwnTurnToo(t *testing.T) {
	p := newPC(t)
	p.garam.slow = make(chan struct{})
	p.turns.at("w1", message.WorkRunning)
	p.turns.at("t1", message.WorkRunning)
	assert.ErrorIs(t, p.Begin(t.Context(), "mira", "w1", message.RunStart{Lane: "worker-1"}), message.ErrRunAsked)

	err := p.Begin(t.Context(), "mira", "t1", message.RunStart{})

	assert.ErrorIs(t, err, message.ErrRunAsked, "asked for itself, not answered with the side bot's")
	close(p.garam.slow)
	require.Eventually(t, func() bool { return len(p.runs(t)) == 2 && p.of(t, "mira", "t1") != "" }, 10*time.Second, time.Millisecond)
}

// split begins the run of a turn of the side Bot side of mira's, split
// from the run from.
func (p *pc) split(t *testing.T, side, turn, from string) error {
	t.Helper()
	p.turns.at(turn, message.WorkRunning)
	return p.Begin(t.Context(), "mira", turn, message.RunStart{Lane: side, SplitFrom: from})
}

func TestBegin_ARunSplitFromGivenWorkNamesItAndNoRunBefore(t *testing.T) {
	p := newPC(t)

	require.NoError(t, p.split(t, "worker-1", "w1", "lead-run"))
	p.turns.at("w1", message.WorkDone)
	require.NoError(t, p.split(t, "worker-1", "w2", "lead-run"))

	require.Len(t, p.garam.begun, 2)
	for _, r := range p.garam.begun {
		assert.Equal(t, []string{"lead-run", ""}, []string{r.SplitFrom, r.After})
	}
	from, err := p.SplitOf(t.Context(), "mira", "w2")
	require.NoError(t, err)
	assert.Equal(t, "lead-run", from, "what a split run begins is split from the same one")
}

func TestSplitOf_IsTheRunOfGivenWorkAndNoneOfTheOwners(t *testing.T) {
	p := newPC(t)
	p.own(t, "t1")
	given, _, err := p.BeginGiven(t.Context(), "mira", []string{"row"}, false)
	require.NoError(t, err)
	p.turns.at(given, message.WorkRunning)

	of, err := p.SplitOf(t.Context(), "mira", "t1")
	require.NoError(t, err)
	assert.Empty(t, of)
	of, err = p.SplitOf(t.Context(), "mira", given)
	require.NoError(t, err)
	assert.Equal(t, p.of(t, "mira", given), of)
}

func TestBegin_NothingSplitFromGivenWorkIsDoneWithoutGaramsWord(t *testing.T) {
	p := newPC(t)
	p.garam.refused = botrun.ErrUnsupported

	err := p.split(t, "worker-1", "w1", "lead-run")

	assert.ErrorIs(t, err, message.ErrRunRefused)
	assert.Empty(t, p.runs(t))
}

func TestLeave_TheRunOfATurnTakenBackEndsAndTheTurnBeginsAnother(t *testing.T) {
	p := newPC(t)
	p.beside(t, "worker-1", "w1")
	require.NoError(t, p.Leave(t.Context(), "mira", "w1"))
	p.turns.at("w1", message.WorkWaiting)

	p.pass(t)

	assert.Equal(t, map[string]botrun.Ending{"run-1": botrun.EndedStopped}, p.garam.ended)
	assert.Empty(t, p.runs(t))

	// Given again before any pass, the turn begins anew too.
	p.beside(t, "worker-1", "w1")
	require.NoError(t, p.Leave(t.Context(), "mira", "w1"))
	p.beside(t, "worker-1", "w1")

	assert.Equal(t, botrun.EndedStopped, p.garam.ended["run-2"])
	assert.Equal(t, "run-3", p.of(t, "mira", "w1"))
}
