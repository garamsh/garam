package enginechange_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	// breaks is the second a first engine breaks at, and marked the one an administrator marks the Bot at.
	breaks, marked = 80, 130
	declares       = 100
)

// oneTurn is the turn that the first engine still does.
func (w *world) oneTurn() *turn {
	return &turn{name: "turn-3", from: w.at(3), answers: map[string]bool{}}
}

// brokenEngines are the worlds whose first engine breaks before the declaration names the other one: its process
// asks for no turn, as where the body does not come up or its adapter does not answer, or never ends the one it has.
func brokenEngines() map[string]plan {
	all := map[string]plan{}
	for _, way := range [][2]string{{adam, claude}, {claude, adam}} {
		p := plan{from: way[0], changes: map[int]string{declares: way[1]}, seconds: 420, breaks: breaks}
		all[way[0]+" asks for no turn"] = p
		p.inRun = true
		all[way[0]+" ends no run"] = p
		p.lingers = [2]int{marked - 1, marked + 40}
		all[way[0]+" ends no run on a node that does not answer"] = p
	}

	return all
}

func TestChangeNow_ABrokenEngineStaysUntilAnAdministratorMarksIt(t *testing.T) {
	for name, p := range brokenEngines() {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, p)
			w.garam.turns = []*turn{w.oneTurn(), {name: "turn-90", from: w.at(90), answers: map[string]bool{}}}
			w.run()
			assert.Equal(t, p.from, w.process.engine, "control: nothing gives it up by itself")
			assert.Empty(t, w.ended)

			p.marked = marked
			w = play(t, p)
			if p.inRun {
				assert.Len(t, w.ended, 1)
				assert.Equal(t, 2, w.done[w.ended[0]], "the turn in hand is done again")
			} else {
				assert.Empty(t, w.ended)
			}
		})
	}
}

func TestChangeNow_KilledBeforeAndAfterEachStepRunsNoTwoEngines(t *testing.T) {
	for name, p := range brokenEngines() {
		if p.inRun && p.lingers == [2]int{} {
			continue // the one on a node that does not answer has each of its moments
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p.marked = marked
			w := play(t, p)
			first, last := w.by[marked-20], w.by[marked+70]
			require.Greater(t, last-first, 20)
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

func TestChangeNow_IsForTheDeclarationItWasMarkedAt(t *testing.T) {
	// The mark comes before the declaration that changes the engine, and none after it.
	p := plan{from: adam, changes: map[int]string{declares: claude}, seconds: 420, breaks: breaks, marked: declares - 10}
	w := newWorld(t, p)
	w.garam.turns = []*turn{w.oneTurn()}
	w.run()
	assert.Equal(t, adam, w.process.engine)

	// It changes again before the Pods have ended, to another engine that is no body.
	p.marked, p.lingers = marked, [2]int{marked - 1, marked + 200}
	p.changes = map[int]string{declares: claude, marked + 30: codex}
	w = newWorld(t, p)
	w.garam.turns = []*turn{w.oneTurn()}
	w.run()
	assert.Equal(t, adam, w.process.engine)
}
