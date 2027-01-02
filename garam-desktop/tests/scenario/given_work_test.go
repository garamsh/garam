package scenario_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/botrun"
	"github.com/garamsh/garam/garam-desktop/internal/givenwork"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
)

const kim = "grn:garam/iam/user/kim"

// givingServer is an orgServer that is told of the runs of its bots, where
// Kim gave the bot a task.
type givingServer struct {
	*orgServer
	// begun are the rows of each run that was begun, and ended how each
	// run ended.
	begun [][]string
	ended map[string]botrun.Ending
	rows  []givenwork.Row
}

var (
	_ registeredbot.Platform = (*givingServer)(nil)
	_ botrun.Platform        = (*givingServer)(nil)
	_ givenwork.Platform     = (*givingServer)(nil)
)

func (*givingServer) Owner(context.Context) (string, error) { return "grn:garam/iam/user/ada", nil }

func (*givingServer) InTeam(context.Context, string, string) ([]string, error) { return nil, nil }

func (g *givingServer) Given(context.Context, string, string) ([]givenwork.Row, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.rows), nil
}

func (g *givingServer) BeginRun(_ context.Context, r botrun.Run) (botrun.Held, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if len(r.Rows) == 0 {
		return botrun.Held{ID: "chat of " + r.Turn, Kind: botrun.KindOwner}, nil
	}
	g.begun = append(g.begun, r.Rows)
	g.rows = nil
	return botrun.Held{ID: "given", Kind: botrun.KindGiven, Rows: r.Rows, Askers: []botrun.Asker{{ID: kim, Name: "Kim"}}}, nil
}

func (*givingServer) RenewRun(context.Context, botrun.Run, bool) (bool, error) { return false, nil }

func (g *givingServer) EndRun(_ context.Context, r botrun.Run, how botrun.Ending) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.ended[r.ID] = how
	return nil
}

func (*givingServer) ForgetRun(botrun.Run) {}

// TestGivenWork_StartsTheBotOnceItsOwnerLetsIt holds that the hub wires
// what a registered bot was given: nothing starts at first, and once its
// owner lets it, one run begins, its turn goes to the bot and its end to
// garam.
func TestGivenWork_StartsTheBotOnceItsOwnerLetsIt(t *testing.T) {
	giving := &givingServer{ended: map[string]botrun.Ending{}, rows: []givenwork.Row{{
		ID: "n1", Link: "grn:acme/iam/task/t1", Of: givenwork.OfMove, Move: "assign", From: kim,
		At: time.Date(2026, time.December, 14, 9, 0, 0, 0, time.Local),
	}}}
	unsandboxed := true
	s, _, reg := registeredScout(t, func(p *app.HubParts) {
		giving.orgServer = p.Registered.(*orgServer)
		p.Registered = giving
		p.Seats = developing{SeatPlace: p.Daemon, on: &unsandboxed}
	})
	ctx := t.Context()
	pass := func() {
		t.Helper()
		require.NoError(t, s.hub.GivenWork.Pass(ctx))
	}
	pass()
	s.idle(t, reg.Bot)
	require.NoError(t, app.NewGivenWorkService(s.hub.GivenWork).Set(ctx, reg.Bot, givenwork.Setting{On: true, Everybody: true}))
	pass()
	s.idle(t, reg.Bot)
	require.Empty(t, giving.begun, "a bot with no isolation is started on nobody's work")
	unsandboxed = false
	pass()

	task := s.wake(t, reg.Bot)

	assert.Equal(t, [][]string{{"n1"}}, giving.begun)
	assert.Contains(t, task.content, wakeLine)
	assert.Contains(t, task.content, "grn:acme/iam/task/t1")
	s.end(t, reg.Bot, task.id, "Done.")
	require.NoError(t, s.hub.TellRuns(ctx))
	assert.Equal(t, map[string]botrun.Ending{"given": botrun.EndedDone}, giving.ended)
	pass()
	s.idle(t, reg.Bot)
	assert.Len(t, giving.begun, 1)
}

// TestGivenWork_LateWorkGoesBeforeTheOwnersWords holds that the hub asks
// what waits for the bot before it gives it the owner's next words.
func TestGivenWork_LateWorkGoesBeforeTheOwnersWords(t *testing.T) {
	giving := &givingServer{ended: map[string]botrun.Ending{}}
	unsandboxed := false
	s, _, reg := registeredScout(t, func(p *app.HubParts) {
		giving.orgServer = p.Registered.(*orgServer)
		p.Registered = giving
		p.Seats = developing{SeatPlace: p.Daemon, on: &unsandboxed}
	})
	ctx := t.Context()
	require.NoError(t, s.hub.GivenWork.Set(ctx, reg.Bot, givenwork.Setting{On: true, Everybody: true}))
	s.chat(t, reg.Bot, "One.")
	first := s.wake(t, reg.Bot)
	giving.mu.Lock()
	giving.rows = []givenwork.Row{{
		ID: "n1", Link: "grn:acme/iam/task/t1", Of: givenwork.OfMove, Move: "assign", From: kim, At: s.clock.Now(),
	}}
	giving.mu.Unlock()
	s.clock.advance(31 * time.Minute)
	require.NoError(t, s.hub.GivenWork.Pass(ctx))
	s.chat(t, reg.Bot, "Two.")

	s.end(t, reg.Bot, first.id, "")
	s.idle(t, reg.Bot)
	require.NoError(t, s.hub.GivenWork.Pass(ctx))

	assert.Contains(t, s.wake(t, reg.Bot).content, "grn:acme/iam/task/t1")
}

// TestGivenWork_WorkThatCannotBeginHoldsNoWordsOfTheOwner holds that the
// bot answers its owner while the stop switch keeps it from work that
// waited long enough to go first.
func TestGivenWork_WorkThatCannotBeginHoldsNoWordsOfTheOwner(t *testing.T) {
	giving := &givingServer{ended: map[string]botrun.Ending{}}
	unsandboxed := false
	s, _, reg := registeredScout(t, func(p *app.HubParts) {
		giving.orgServer = p.Registered.(*orgServer)
		p.Registered = giving
		p.Seats = developing{SeatPlace: p.Daemon, on: &unsandboxed}
	})
	ctx := t.Context()
	require.NoError(t, s.hub.GivenWork.Set(ctx, reg.Bot, givenwork.Setting{On: true, Everybody: true}))
	require.NoError(t, s.hub.Messages.SetStopSwitch(ctx, true))
	giving.mu.Lock()
	giving.rows = []givenwork.Row{{
		ID: "n1", Link: "grn:acme/iam/task/t1", Of: givenwork.OfMove, Move: "assign", From: kim,
		At: s.clock.Now().Add(-31 * time.Minute),
	}}
	giving.mu.Unlock()
	require.NoError(t, s.hub.GivenWork.Pass(ctx))

	s.chat(t, reg.Bot, "Are you there?")

	assert.Contains(t, s.wake(t, reg.Bot).content, "Are you there?")
	assert.Empty(t, giving.begun)
}
