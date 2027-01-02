package givenwork_test

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/botrun"
	"github.com/garamsh/garam/garam-desktop/internal/givenwork"
	"github.com/garamsh/garam/garam-desktop/internal/message"
)

// TestPass_TakesBackAWaitingTurnThatMayNoLongerBegin holds that the
// setting holds until the turn has started: its run ends not_chosen, which
// leaves its rows waiting, and then it is stopped.
func TestPass_TakesBackAWaitingTurnThatMayNoLongerBegin(t *testing.T) {
	kims := message.GivenWork{From: []string{kim}}
	for name, c := range map[string]struct {
		change func(t *testing.T, d *desk)
		work   message.GivenWork
		taken  bool
	}{
		"nothing changed":              {func(*testing.T, *desk) {}, kims, false},
		"turned off":                   {func(t *testing.T, d *desk) { require.NoError(t, d.Set(t.Context(), "mira", givenwork.Setting{})) }, kims, true},
		"narrowed to another":          {func(t *testing.T, d *desk) { d.set(t, givenwork.Chosen{ID: lee, Kind: givenwork.KindPerson}) }, kims, true},
		"isolation off":                {func(_ *testing.T, d *desk) { d.isolated = false }, kims, true},
		"the owner's, turned off":      {func(t *testing.T, d *desk) { require.NoError(t, d.Set(t.Context(), "mira", givenwork.Setting{})) }, message.GivenWork{}, false},
		"the owner's, isolation off":   {func(_ *testing.T, d *desk) { d.isolated = false }, message.GivenWork{}, true},
		"the model is reached another": {func(_ *testing.T, d *desk) { d.basis = "codex key" }, kims, true},
	} {
		t.Run(name, func(t *testing.T) {
			d := newDesk()
			d.set(t)
			d.runs["g1"] = []string{"r1"}
			d.unbegun = []message.UnbegunGiven{{Turn: "g1", Work: c.work}}
			c.change(t, d)

			d.pass(t)

			if !c.taken {
				assert.Empty(t, d.ended)
				assert.Empty(t, d.stopped)
				return
			}
			assert.Equal(t, []string{"r1 not_chosen"}, d.ended)
			assert.Equal(t, []string{"g1"}, d.stopped)
		})
	}
}

// TestStill_EndsTheRunOfATurnThatMayNoLongerBegin holds what is asked as a
// turn is given to the daemon.
func TestStill_EndsTheRunOfATurnThatMayNoLongerBegin(t *testing.T) {
	d := newDesk()
	d.set(t, givenwork.Chosen{ID: kim, Kind: givenwork.KindPerson})
	d.runs["g1"] = []string{"r1"}
	work := message.GivenWork{From: []string{kim}}

	may, err := d.Still(t.Context(), "mira", "g1", work)
	require.NoError(t, err)
	assert.True(t, may)
	assert.Empty(t, d.ended)

	d.set(t, givenwork.Chosen{ID: lee, Kind: givenwork.KindPerson})
	may, err = d.Still(t.Context(), "mira", "g1", work)
	require.NoError(t, err)
	assert.False(t, may)
	assert.Equal(t, []string{"r1 not_chosen"}, d.ended)
}

// TestPass_AtAnAskersLimitOnlyTheirWorkWaits holds the one limit that is
// not of the bot.
func TestPass_AtAnAskersLimitOnlyTheirWorkWaits(t *testing.T) {
	d := newDesk()
	d.set(t)
	d.ask("r1", theTask, kim, 2)
	d.ask("r2", another, lee, 1)
	d.refuses = func(rows []string) error {
		if rows[0] == "r1" {
			return &botrun.LimitError{After: 20 * time.Minute, Asker: true, Err: errors.New("too many")}
		}
		return nil
	}

	d.pass(t)
	assert.Equal(t, []string{"r2"}, d.startedRows())

	d.ask("r3", page, kim, 0)
	d.now = d.now.Add(19 * time.Minute)
	d.pass(t)
	assert.Len(t, d.asked, 2, "nothing of theirs is asked for")

	d.now = d.now.Add(2 * time.Minute)
	d.refuses = nil
	d.pass(t)
	assert.Equal(t, []string{"r2", "r1"}, d.startedRows())
}

// TestPass_AnOwnersAnsweredCallGoesOnAsTheTurnThatAskedForIt holds that a
// run of the owner's begins only where it is known what bound the turn
// that asked.
func TestPass_AnOwnersAnsweredCallGoesOnAsTheTurnThatAskedForIt(t *testing.T) {
	answered := func() *desk {
		d := newDesk(givenwork.Row{ID: "a", Link: "grn:acme/iam/toolcall/1", Of: givenwork.OfCall, Call: "1"})
		d.rows[0].At = d.now.Add(-time.Minute)
		d.askers["a"], d.kinds["a"] = []string{owner}, botrun.KindOwner
		return d
	}

	d := answered()
	d.pass(t)
	assert.Empty(t, d.started, "nothing says what bound the turn")
	assert.Equal(t, []string{"a not_begun"}, d.ended)

	d = answered()
	require.NoError(t, d.KeepCall(t.Context(), "mira", "1", "turn-7"))
	d.pass(t)
	require.Len(t, d.started, 1)
	assert.Equal(t, "turn-7", d.started[0].work.AskedIn)
}
