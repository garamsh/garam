// Package enginechange_test kills a bot's process, the connector and the manager before and after each step of a
// change of engine, over a garam that hands turns out again (bot ADR 0153 decisions 14 to 18).
package enginechange_test

import (
	"fmt"
	"math/rand/v2"
	"os"
	"slices"
	"testing"

	"github.com/go-logr/logr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	ctrl "sigs.k8s.io/controller-runtime"

	"github.com/garamsh/garam/bot/operator/internal/enginechange"
)

const (
	// before and after are how many seconds before the first change and after the last one a part is killed. Killed
	// earlier or later, it changes nothing of the change.
	before, after = 70, 90
	// feed is how far apart the turns come.
	feed = 11
	// quiet is how many seconds at the end no turn comes in, so that the last ones are answered.
	quiet = 150
)

// play runs a world under p and holds it to what must be true of every one.
func play(t *testing.T, p plan) *world {
	t.Helper()
	w := newWorld(t, p)
	for second := 3; second < p.seconds-quiet; second += feed {
		w.garam.turns = append(w.garam.turns, &turn{
			name: fmt.Sprintf("turn-%d", second), from: w.at(second),
			itself: p.itself && len(w.garam.turns)%2 == 1, answers: map[string]bool{},
		})
	}
	w.run()

	killed := false
	for moment, part := range p.kills {
		killed = killed || part == theProcess && moment <= w.moment
	}
	for _, turn := range w.garam.turns {
		switch {
		case turn.today:
			continue
		case turn.begun && turn.answered == 0:
			assert.True(t, killed, "%s began and was cut off by no kill of its process", turn.name)
			continue
		case turn.acked && turn.answered == 0:
			assert.NotZero(t, p.deaf[1], "%s was acknowledged without its answer", turn.name)
			assert.Equal(t, 1, w.done[turn.name], "%s was done so often", turn.name)
			continue
		case !assert.Equal(t, 1, turn.answered, "%s is not answered after %d times", turn.name, turn.outs):
			continue
		}
		assert.Len(t, turn.answers, 1, "%s was answered by two", turn.name)
		if slices.Contains(w.ended, turn.name) {
			assert.LessOrEqual(t, w.done[turn.name], 2, "%s was done so often", turn.name)
			continue
		}
		assert.Equal(t, 1, w.done[turn.name], "%s was done so often", turn.name)
	}
	assert.Empty(t, w.cut, "work in hand as the process was replaced")
	last := p.from
	for _, second := range sorted(p.changes) {
		last = p.changes[second]
	}
	assert.Equal(t, last, w.process.engine, "the engine at the end")
	assert.Equal(t, last == adam, w.body, "a body is there")
	for _, c := range w.bot().Status.Conditions {
		assert.NotEqual(t, enginechange.ConditionReady, c.Type, "the word still stands")
	}

	return w
}

func sorted(changes map[int]string) []int {
	var seconds []int
	for second := range 10_000 {
		if _, ok := changes[second]; ok {
			seconds = append(seconds, second)
		}
	}

	return seconds
}

// scenarios are the worlds in which each part is killed at each moment.
func scenarios() map[string]plan {
	return map[string]plan{
		"to the body":                   {from: claude, changes: map[int]string{100: adam}, seconds: 420},
		"from the body":                 {from: adam, changes: map[int]string{100: claude}, seconds: 420},
		"to the body, work by itself":   {from: claude, changes: map[int]string{100: adam}, seconds: 420, itself: true},
		"from the body, work by itself": {from: adam, changes: map[int]string{100: claude}, seconds: 420, itself: true},
		"there and back":                {from: claude, changes: map[int]string{100: adam, 124: claude}, seconds: 420},
		"back and there":                {from: adam, changes: map[int]string{100: claude, 124: adam}, seconds: 420},
		"taken back at once":            {from: claude, changes: map[int]string{100: adam, 109: claude}, seconds: 420},
		"an answer garam does not take": {
			from: claude, changes: map[int]string{100: adam},
			seconds: 480, deaf: [2]int{90, 150},
		},
		"by another engine": {from: claude, changes: map[int]string{100: adam, 124: codex}, seconds: 420},
		"the body made anew, then from it": {
			from: adam, changes: map[int]string{130: claude}, seconds: 420, reformed: 100,
		},
		"from the body, an answer untaken": {
			from: adam, changes: map[int]string{100: claude},
			seconds: 480, deaf: [2]int{90, 150},
		},
	}
}

func TestChange_Undisturbed(t *testing.T) {
	for name, p := range scenarios() {
		t.Run(name, func(t *testing.T) { t.Log(play(t, p).moment) })
	}
}

// A body that runs is made anew between two runs where its form has changed, and no turn is lost by it.
func TestChange_MakesARunningBodyAnewBetweenTwoRuns(t *testing.T) {
	w := play(t, plan{from: adam, seconds: 420, reformed: 100})

	assert.Equal(t, 1, w.remade)
}

func TestMain(m *testing.M) {
	ctrl.SetLogger(logr.Discard())
	os.Exit(m.Run())
}

func TestChange_KilledBeforeAndAfterEachStepDoesEachTurnOnce(t *testing.T) {
	for name, p := range scenarios() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := play(t, p)
			changes := sorted(p.changes)
			first, last := w.by[changes[0]-before], w.by[min(changes[len(changes)-1]+after, p.seconds-1)]
			require.Greater(t, last-first, 100)
			for moment := first; moment <= last; moment++ {
				for _, which := range []part{theProcess, theConnector, theManager} {
					if which == theManager && !slices.Contains(w.managers, moment) {
						continue
					}
					with := p
					with.kills = map[int]part{moment: which}
					if !t.Run(fmt.Sprintf("%s at %d", which, moment), func(t *testing.T) { play(t, with) }) {
						return
					}
				}
			}
		})
	}
}

func TestChange_KilledAgainAndAgainDoesEachTurnOnce(t *testing.T) {
	engines := []string{claude, adam}
	for seed := range uint64(300) {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			t.Parallel()
			random := rand.New(rand.NewPCG(seed, 0))
			at := random.IntN(2)
			p := plan{
				from: engines[at], changes: map[int]string{}, kills: map[int]part{},
				seconds: 600, itself: random.IntN(2) == 0,
			}
			// Three changes with no run between end a turn unanswered, so they come apart.
			for second := 40 + random.IntN(60); second < 300; second += 90 + random.IntN(80) {
				at = 1 - at
				p.changes[second] = engines[at]
			}
			// A process is killed seldom, since garam ends a turn that three processes left.
			for moment := 20 + random.IntN(60); moment < 400; moment += 20 + random.IntN(80) {
				p.kills[moment] = theConnector + part(random.IntN(2))
			}
			p.kills[100+random.IntN(200)] = theProcess
			play(t, p)
		})
	}
}

func TestChange_WithoutARunsNameDoesEachTurnOnce(t *testing.T) {
	w := newWorld(t, plan{from: claude, changes: map[int]string{100: adam}, seconds: 300, nameless: true})
	for second := 3; second < 250; second += feed {
		w.garam.turns = append(w.garam.turns, &turn{
			name: fmt.Sprintf("turn-%d", second), from: w.at(second), answers: map[string]bool{},
		})
	}
	w.run()

	assert.Equal(t, claude, w.process.engine, "a turn of before may be one of them")
	for _, turn := range w.garam.turns {
		assert.Equal(t, 1, w.done[turn.name], turn.name)
	}
}
