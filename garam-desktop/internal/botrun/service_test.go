package botrun_test

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/botrun"
	"github.com/garamsh/garam/garam-desktop/internal/botrun/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/garam-desktop/internal/store"
	"github.com/garamsh/garam/lib/errorx"
)

var (
	errUnreached = errorx.New(errorx.KindUnavailable, "garam.sh is not reached")
	errSignedOut = errorx.New(errorx.KindUnauthenticated, "nobody is signed in")
	errRefused   = errorx.New(errorx.KindPermissionDenied, "the organization's rule says no")
)

// garam keeps the runs it began by their request, as garam does.
type garam struct {
	// mu holds its records, which two lanes may ask of at once.
	mu sync.Mutex
	// slow, where set, holds back the answer to begin until it is closed.
	slow chan struct{}
	// asks counts what was asked of it to begin.
	asks    int
	begun   []botrun.Run
	renewed []string
	outside []string
	ended   map[string]botrun.Ending
	// forgotten are the runs whose tokens were dropped.
	forgotten []string
	// down is why it answers nothing.
	down error
	// refused is what it answers a run to begin, and lost drops the
	// answer of that many it began.
	refused error
	lost    int
	// stops are the runs it tells to stop, and unheld what it answers a
	// renewal of a run.
	stops  map[string]bool
	unheld map[string]error
	// takes are the rows it says it took into a run of given work, and
	// kind what it says started that.
	takes []string
	kind  string
}

func newGaram() *garam {
	return &garam{ended: map[string]botrun.Ending{}, stops: map[string]bool{}, unheld: map[string]error{}}
}

func (g *garam) BeginRun(_ context.Context, r botrun.Run) (botrun.Held, error) {
	if g.slow != nil {
		<-g.slow
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.asks++
	if g.down != nil {
		return botrun.Held{}, g.down
	}
	if g.refused != nil {
		return botrun.Held{}, g.refused
	}
	i := slices.IndexFunc(g.begun, func(b botrun.Run) bool { return b.Request == r.Request })
	if i < 0 {
		r.ID = fmt.Sprintf("run-%d", len(g.begun)+1)
		g.begun, i = append(g.begun, r), len(g.begun)
	}
	if g.lost > 0 {
		g.lost--
		return botrun.Held{}, errUnreached
	}
	id := g.begun[i].ID
	if len(g.begun[i].Rows) > 0 {
		return botrun.Held{ID: id, Kind: cmp.Or(g.kind, botrun.KindGiven), Stop: g.stops[id], Rows: g.takes}, nil
	}
	if g.begun[i].SplitFrom != "" {
		return botrun.Held{ID: id, Kind: cmp.Or(g.kind, botrun.KindGiven), Stop: g.stops[id]}, nil
	}
	return botrun.Held{ID: id, Kind: botrun.KindOwner, Stop: g.stops[id]}, nil
}

func (g *garam) RenewRun(_ context.Context, r botrun.Run, outside bool) (bool, error) {
	if g.down != nil {
		return false, g.down
	}
	if err := g.unheld[r.ID]; err != nil {
		return false, err
	}
	g.renewed = append(g.renewed, r.ID)
	if outside {
		g.outside = append(g.outside, r.ID)
	}
	return g.stops[r.ID], nil
}

func (g *garam) EndRun(_ context.Context, r botrun.Run, how botrun.Ending) error {
	if g.down != nil {
		return g.down
	}
	g.ended[r.ID] = how
	return nil
}

func (g *garam) ForgetRun(r botrun.Run) { g.forgotten = append(g.forgotten, r.ID) }

// registered are the bots that act in an organization. It notes under
// which run each bot's answers went.
type registered struct {
	bots     map[string]registeredbot.Acting
	answered []string
}

func (r *registered) Acting(_ context.Context, bot string) (registeredbot.Acting, error) {
	a, ok := r.bots[bot]
	if !ok {
		return registeredbot.Acting{}, registeredbot.ErrNotRegistered
	}
	return a, nil
}

func (r *registered) Answer(ctx context.Context, bot string) error {
	r.answered = append(r.answered, bot+" "+botrun.Of(ctx))
	return nil
}

// turns are how the bots' turns stand, by their message.
type turns struct {
	works   map[string]message.Work
	stopped []string
}

func (s *turns) WorksOf(_ context.Context, messages []string) ([]message.Work, error) {
	var works []message.Work
	for _, m := range messages {
		if w, ok := s.works[m]; ok {
			works = append(works, w)
		}
	}
	return works, nil
}

func (s *turns) StopWork(_ context.Context, turn string) error {
	s.stopped = append(s.stopped, turn)
	return nil
}

func (s *turns) at(turn string, state message.WorkState) {
	w := message.Work{Message: turn, State: state}
	if state != message.WorkWaiting {
		w.StartedAt = new(time.Now())
	}
	s.works[turn] = w
}

// pc is a PC with the bots mira and noor of acme, and the personal bot
// jin.
type pc struct {
	botrun.Service
	garam      *garam
	registered *registered
	turns      *turns
	clock      time.Time
	path       string
	db         *sql.DB
}

func newPC(t *testing.T) *pc {
	t.Helper()
	p := &pc{
		garam: newGaram(),
		registered: &registered{bots: map[string]registeredbot.Acting{
			"mira": {Organization: "acme", Slug: "mira-1"}, "noor": {Organization: "acme", Slug: "noor-1"},
		}},
		turns: &turns{works: map[string]message.Work{}},
		clock: time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC),
		path:  filepath.Join(t.TempDir(), "hub", "hub.db"),
	}
	p.restart(t)
	return p
}

// restart is the app opened anew over what it kept.
func (p *pc) restart(t *testing.T) {
	t.Helper()
	if p.db != nil {
		require.NoError(t, p.db.Close())
	}
	db, err := store.Open(t.Context(), p.path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	p.db = db
	p.Service = botrun.NewService(sqlite.New(db), p.garam, p.registered, p.turns, func() time.Time { return p.clock })
}

// runs are the runs kept.
func (p *pc) runs(t *testing.T) []botrun.Run {
	t.Helper()
	all, err := sqlite.New(p.db).Open(t.Context())
	require.NoError(t, err)
	return all
}

// of is the run that what the turn asks garam for names.
func (p *pc) of(t *testing.T, bot, turn string) string {
	t.Helper()
	ctx, err := p.In(t.Context(), bot, turn)
	require.NoError(t, err)
	return botrun.Of(ctx)
}

func (p *pc) inHand(t *testing.T, bot string) string {
	t.Helper()
	ctx, err := p.InHand(t.Context(), bot)
	require.NoError(t, err)
	return botrun.Of(ctx)
}

func TestBegin_TellsGaramWhoseTurnItIsAndEndsItWithTheTurn(t *testing.T) {
	p := newPC(t)

	require.NoError(t, p.Begin(t.Context(), "mira", "m1", message.RunStart{ByPerson: true, Outside: true}))

	require.Len(t, p.garam.begun, 1)
	began := p.garam.begun[0]
	assert.Equal(t, []any{"acme", "mira-1", "", true, true},
		[]any{began.Organization, began.Slug, began.After, began.ByPerson, began.Outside})
	p.turns.at("m1", message.WorkRunning)
	require.NoError(t, p.Pass(t.Context()))
	assert.Empty(t, p.garam.ended)

	p.turns.at("m1", message.WorkDone)
	require.NoError(t, p.Pass(t.Context()))

	assert.Equal(t, map[string]botrun.Ending{"run-1": botrun.EndedDone}, p.garam.ended)
	assert.Equal(t, []string{"mira "}, p.registered.answered, "each answer names its own turn's run")
	assert.Equal(t, []string{"run-1"}, p.garam.forgotten)
	assert.Empty(t, p.runs(t))
}

func TestBegin_TellsNothingOfAPersonalBot(t *testing.T) {
	p := newPC(t)

	require.NoError(t, p.Begin(t.Context(), "jin", "m1", message.RunStart{ByPerson: true}))
	require.NoError(t, p.Outside(t.Context(), "jin", "m1"))

	assert.Empty(t, p.garam.begun)
	assert.Empty(t, p.garam.renewed)
	assert.Empty(t, p.of(t, "jin", "m1"))
	// The control: the same of a bot of the organization is told.
	require.NoError(t, p.Begin(t.Context(), "mira", "m2", message.RunStart{ByPerson: true}))
	assert.Len(t, p.garam.begun, 1)
}

func TestIn_TwoTurnsAtOnceEachNameTheirOwnRun(t *testing.T) {
	p := newPC(t)
	require.NoError(t, p.Begin(t.Context(), "mira", "m1", message.RunStart{}))
	require.NoError(t, p.Begin(t.Context(), "noor", "m2", message.RunStart{}))

	assert.Equal(t, "run-1", p.of(t, "mira", "m1"))
	assert.Equal(t, "run-2", p.of(t, "noor", "m2"))
	assert.Equal(t, "run-1", p.inHand(t, "mira"))
	assert.Equal(t, "run-2", p.inHand(t, "noor"))
	// A turn named with another bot is none of it.
	assert.Empty(t, p.of(t, "noor", "m1"))
	assert.Empty(t, p.of(t, "mira", "m2"))
	assert.Empty(t, p.inHand(t, "jin"))

	p.turns.at("m1", message.WorkDone)
	p.turns.at("m2", message.WorkRunning)
	require.NoError(t, p.Pass(t.Context()))

	assert.Empty(t, p.inHand(t, "mira"))
	assert.Equal(t, "run-2", p.inHand(t, "noor"))
}

func TestBegin_StartsNothingWhereGaramSaysNo(t *testing.T) {
	for name, c := range map[string]struct {
		refused error
		want    error
		// kept says the same request is asked again.
		kept bool
	}{
		"its rule":     {errRefused, message.ErrRunRefused, false},
		"unreached":    {errUnreached, message.ErrRunWaits, true},
		"too many":     {errorx.New(errorx.KindResourceExhausted, "100 runs are open"), message.ErrRunWaits, true},
		"signed out":   {errSignedOut, message.ErrRunSignedOut, true},
		"the bot gone": {botrun.ErrUnknown, message.ErrRunRefused, false},
	} {
		t.Run(name, func(t *testing.T) {
			p := newPC(t)
			p.garam.refused = c.refused

			err := p.Begin(t.Context(), "mira", "m1", message.RunStart{})

			require.ErrorIs(t, err, c.want)
			assert.Empty(t, p.of(t, "mira", "m1"))
			assert.Equal(t, c.kept, len(p.runs(t)) == 1)
			// The control: the turn begins once garam says so.
			p.garam.refused = nil
			p.clock = p.clock.Add(time.Minute)
			require.NoError(t, p.Begin(t.Context(), "mira", "m1", message.RunStart{}))
			assert.Equal(t, "run-1", p.of(t, "mira", "m1"))
		})
	}
}

func TestBegin_GoesOnWithNoRunWhereGaramKnowsNone(t *testing.T) {
	p := newPC(t)
	p.garam.refused = botrun.ErrUnsupported

	require.NoError(t, p.Begin(t.Context(), "mira", "m1", message.RunStart{}))
	require.NoError(t, p.Outside(t.Context(), "mira", "m1"))

	assert.Empty(t, p.of(t, "mira", "m1"))
	assert.Empty(t, p.runs(t))
}

func TestBegin_AnAnswerThatWasLostBeginsNoSecondRun(t *testing.T) {
	p := newPC(t)
	p.garam.lost = 1
	require.ErrorIs(t, p.Begin(t.Context(), "mira", "m1", message.RunStart{ByPerson: true}), message.ErrRunWaits)

	p.restart(t)
	require.NoError(t, p.Begin(t.Context(), "mira", "m1", message.RunStart{ByPerson: true}))

	assert.Len(t, p.garam.begun, 1)
	assert.Equal(t, "run-1", p.of(t, "mira", "m1"))
}

func TestBegin_AsksAGaramThatDidNotAnswerAgainOnlyAfterAWhile(t *testing.T) {
	p := newPC(t)
	p.garam.down = errUnreached
	require.ErrorIs(t, p.Begin(t.Context(), "mira", "m1", message.RunStart{}), message.ErrRunWaits)
	p.garam.down = nil

	p.clock = p.clock.Add(14 * time.Second)
	require.ErrorIs(t, p.Begin(t.Context(), "mira", "m1", message.RunStart{}), message.ErrRunWaits)
	assert.Empty(t, p.garam.begun)

	p.clock = p.clock.Add(time.Second)
	require.NoError(t, p.Begin(t.Context(), "mira", "m1", message.RunStart{}))
	assert.Len(t, p.garam.begun, 1)
}

func TestPass_AfterARestartGoesOnWithARunAndEndsOneWhoseTurnEnded(t *testing.T) {
	p := newPC(t)
	require.NoError(t, p.Begin(t.Context(), "mira", "m1", message.RunStart{}))
	require.NoError(t, p.Begin(t.Context(), "noor", "m2", message.RunStart{}))
	p.turns.at("m1", message.WorkRunning)
	p.turns.at("m2", message.WorkFailed)

	p.restart(t)
	p.clock = p.clock.Add(time.Minute)
	require.NoError(t, p.Pass(t.Context()))

	assert.Equal(t, map[string]botrun.Ending{"run-2": botrun.EndedFailed}, p.garam.ended)
	assert.Equal(t, []string{"run-1"}, p.garam.renewed)
	assert.Len(t, p.garam.begun, 2)
	assert.Equal(t, "run-1", p.of(t, "mira", "m1"))
	assert.Empty(t, p.turns.stopped)
}

func TestPass_RenewsARunOnlyWhenItIsDue(t *testing.T) {
	p := newPC(t)
	require.NoError(t, p.Begin(t.Context(), "mira", "m1", message.RunStart{}))
	p.turns.at("m1", message.WorkRunning)

	for range 4 {
		p.clock = p.clock.Add(20 * time.Second)
		require.NoError(t, p.Pass(t.Context()))
	}

	assert.Equal(t, []string{"run-1", "run-1"}, p.garam.renewed)
}

func TestPass_StopsATurnThatGaramStopped(t *testing.T) {
	p := newPC(t)
	require.NoError(t, p.Begin(t.Context(), "mira", "m1", message.RunStart{}))
	require.NoError(t, p.Begin(t.Context(), "noor", "m2", message.RunStart{}))
	p.turns.at("m1", message.WorkRunning)
	p.turns.at("m2", message.WorkRunning)
	p.garam.stops["run-1"] = true

	p.clock = p.clock.Add(time.Minute)
	require.NoError(t, p.Pass(t.Context()))

	assert.Equal(t, []string{"m1"}, p.turns.stopped)
	p.turns.at("m1", message.WorkStopped)
	require.NoError(t, p.Pass(t.Context()))
	assert.Equal(t, map[string]botrun.Ending{"run-1": botrun.EndedStopped}, p.garam.ended)
}

func TestPass_ATurnWhoseRunGaramCutOffGoesOnInAnother(t *testing.T) {
	p := newPC(t)
	require.NoError(t, p.Begin(t.Context(), "mira", "m1", message.RunStart{ByPerson: true}))
	p.turns.at("m1", message.WorkRunning)
	p.garam.unheld["run-1"] = botrun.ErrOver

	p.clock = p.clock.Add(5 * time.Minute)
	require.NoError(t, p.Pass(t.Context()))

	require.Len(t, p.garam.begun, 2)
	assert.Equal(t, "run-1", p.garam.begun[1].After)
	assert.Equal(t, "run-2", p.of(t, "mira", "m1"))
	assert.Contains(t, p.garam.forgotten, "run-1")
	assert.Empty(t, p.turns.stopped)
}

func TestPass_ATurnWhoseRunLetsNoneFollowIsStopped(t *testing.T) {
	p := newPC(t)
	require.NoError(t, p.Begin(t.Context(), "mira", "m1", message.RunStart{}))
	p.turns.at("m1", message.WorkRunning)
	p.garam.unheld["run-1"] = botrun.ErrOver
	p.garam.refused = botrun.ErrOver

	p.clock = p.clock.Add(5 * time.Minute)
	require.Error(t, p.Pass(t.Context()))

	assert.Equal(t, []string{"m1"}, p.turns.stopped)
	assert.Empty(t, p.of(t, "mira", "m1"))
}

func TestOutside_IsToldBeforeTheWordsComeIn(t *testing.T) {
	p := newPC(t)
	require.NoError(t, p.Begin(t.Context(), "mira", "m1", message.RunStart{}))

	p.garam.down = errUnreached
	require.Error(t, p.Outside(t.Context(), "mira", "m1"))
	assert.Empty(t, p.garam.outside)

	p.garam.down = nil
	require.NoError(t, p.Outside(t.Context(), "mira", "m1"))
	require.NoError(t, p.Outside(t.Context(), "mira", "m1"))

	assert.Equal(t, []string{"run-1"}, p.garam.outside)
}

func TestOutside_ARunStoppedAtGaramTakesNoneIn(t *testing.T) {
	p := newPC(t)
	require.NoError(t, p.Begin(t.Context(), "mira", "m1", message.RunStart{}))
	p.garam.stops["run-1"] = true

	require.ErrorIs(t, p.Outside(t.Context(), "mira", "m1"), message.ErrRunStopped)

	assert.Equal(t, []string{"m1"}, p.turns.stopped)
}

func TestBegin_EndsTheBotsTurnBeforeFirst(t *testing.T) {
	p := newPC(t)
	require.NoError(t, p.Begin(t.Context(), "mira", "m1", message.RunStart{}))
	p.turns.at("m1", message.WorkDone)

	p.garam.down = errUnreached
	require.ErrorIs(t, p.Begin(t.Context(), "mira", "m2", message.RunStart{}), message.ErrRunWaits)
	assert.Len(t, p.runs(t), 1)

	p.garam.down = nil
	p.clock = p.clock.Add(time.Minute)
	require.NoError(t, p.Begin(t.Context(), "mira", "m2", message.RunStart{}))

	assert.Equal(t, map[string]botrun.Ending{"run-1": botrun.EndedDone}, p.garam.ended)
	assert.Equal(t, "run-2", p.inHand(t, "mira"))
}

func TestBegin_ASlowGaramHoldsUpNoOtherBot(t *testing.T) {
	p := newPC(t)
	slow := make(chan struct{})
	p.garam.slow = slow
	began := time.Now()

	require.ErrorIs(t, p.Begin(t.Context(), "mira", "m1", message.RunStart{}), message.ErrRunAsked)
	require.NoError(t, p.Begin(t.Context(), "jin", "j1", message.RunStart{}))

	assert.Less(t, time.Since(began), 5*time.Second)
	close(slow)
	require.Eventually(t, func() bool {
		return p.Begin(t.Context(), "mira", "m1", message.RunStart{}) == nil
	}, 10*time.Second, time.Millisecond)
	assert.Len(t, p.garam.begun, 1)
	assert.Equal(t, "run-1", p.of(t, "mira", "m1"))
}

func TestBegin_HearsTheRefusalThatCameAfterItStoppedWaiting(t *testing.T) {
	p := newPC(t)
	slow := make(chan struct{})
	p.garam.slow, p.garam.refused = slow, errRefused
	require.ErrorIs(t, p.Begin(t.Context(), "mira", "m1", message.RunStart{}), message.ErrRunAsked)
	close(slow)

	err := p.Begin(t.Context(), "mira", "m1", message.RunStart{})

	require.ErrorIs(t, err, message.ErrRunRefused)
	assert.Equal(t, 1, p.garam.asks)
	// The control: another turn's refusal is not this one's.
	p.garam.slow = make(chan struct{})
	require.ErrorIs(t, p.Begin(t.Context(), "mira", "m2", message.RunStart{}), message.ErrRunAsked)
	close(p.garam.slow)
	require.Eventually(t, func() bool { return len(p.runs(t)) == 0 }, 10*time.Second, time.Millisecond)
	p.garam.refused = nil
	require.NoError(t, p.Begin(t.Context(), "mira", "m3", message.RunStart{}))
}

func TestPass_ABeginningSentAgainThatWasCutOffGoesOnInAnother(t *testing.T) {
	p := newPC(t)
	require.NoError(t, p.Begin(t.Context(), "mira", "m1", message.RunStart{}))
	p.turns.at("m1", message.WorkRunning)
	// The run that follows is begun, its answer is lost, and it is cut off
	// before it is asked for again.
	p.garam.unheld["run-1"] = botrun.ErrOver
	p.garam.lost = 1
	p.clock = p.clock.Add(5 * time.Minute)
	require.NoError(t, p.Pass(t.Context()))
	require.Empty(t, p.of(t, "mira", "m1"))
	p.garam.stops["run-2"] = true

	p.clock = p.clock.Add(5 * time.Minute)
	require.NoError(t, p.Pass(t.Context()))

	assert.Empty(t, p.turns.stopped)
	assert.Equal(t, "run-3", p.of(t, "mira", "m1"))
	assert.Equal(t, "run-2", p.garam.begun[2].After)
}

func TestOutside_IsNotTakenInByATurnWithNoRun(t *testing.T) {
	p := newPC(t)
	require.NoError(t, p.Begin(t.Context(), "mira", "m1", message.RunStart{Outside: true}))
	p.turns.at("m1", message.WorkRunning)
	// The control: garam knows already that the run read outside words.
	require.NoError(t, p.Outside(t.Context(), "mira", "m1"))
	p.garam.unheld["run-1"] = botrun.ErrOver
	p.garam.lost = 1
	p.clock = p.clock.Add(5 * time.Minute)
	require.NoError(t, p.Pass(t.Context()))
	require.Empty(t, p.of(t, "mira", "m1"))

	assert.Error(t, p.Outside(t.Context(), "mira", "m1"))
}

// apart runs f apart as the bot and answers the run it named.
func (p *pc) apart(t *testing.T, bot string, outside bool, during func(), failed error) (string, error) {
	t.Helper()
	named := "not run"
	err := p.Apart(t.Context(), bot, outside, func(ctx context.Context) error {
		named = botrun.Of(ctx)
		if during != nil {
			during()
		}
		return failed
	})
	return named, err
}

func TestApart_IsARunOfItsOwnThatIsNoPersons(t *testing.T) {
	p := newPC(t)
	require.NoError(t, p.Begin(t.Context(), "mira", "m1", message.RunStart{ByPerson: true}))
	p.turns.at("m1", message.WorkRunning)

	named, err := p.apart(t, "mira", true, func() {
		assert.Equal(t, "run-1", p.inHand(t, "mira"), "the turn's requests go on naming its own")
		p.clock = p.clock.Add(time.Minute)
		require.NoError(t, p.Pass(t.Context()))
		assert.Contains(t, p.garam.renewed, "run-2")
		assert.Empty(t, p.garam.ended)
	}, nil)
	require.NoError(t, err)
	require.NoError(t, p.Pass(t.Context()))

	assert.Equal(t, "run-2", named)
	assert.Equal(t, []any{"", false, true},
		[]any{p.garam.begun[1].After, p.garam.begun[1].ByPerson, p.garam.begun[1].Outside})
	assert.Equal(t, map[string]botrun.Ending{"run-2": botrun.EndedDone}, p.garam.ended)
	assert.Empty(t, p.registered.answered, "no turn of the bot's ended")
	assert.Empty(t, p.turns.stopped)
	assert.Len(t, p.runs(t), 1)
}

func TestApart_EndsAsItWent(t *testing.T) {
	p := newPC(t)
	failed := errors.New("the page is gone")

	_, err := p.apart(t, "mira", false, nil, failed)
	require.ErrorIs(t, err, failed)
	require.NotErrorIs(t, err, botrun.ErrApart)
	require.NoError(t, p.Pass(t.Context()))
	_, err = p.apart(t, "noor", false, func() {
		p.restart(t)
		require.NoError(t, p.Pass(t.Context()))
	}, nil)
	require.NoError(t, err)

	assert.Equal(t, map[string]botrun.Ending{"run-1": botrun.EndedFailed, "run-2": botrun.EndedStopped}, p.garam.ended)
	assert.Empty(t, p.runs(t))
}

func TestApart_DoesNothingWhereGaramBeginsNone(t *testing.T) {
	for name, c := range map[string]struct {
		refused error
		kind    errorx.Kind
	}{
		"its rule":   {errRefused, errorx.KindUnavailable},
		"unreached":  {errUnreached, errorx.KindUnavailable},
		"bot gone":   {botrun.ErrUnknown, errorx.KindUnavailable},
		"signed out": {errSignedOut, errorx.KindUnauthenticated},
	} {
		t.Run(name, func(t *testing.T) {
			p := newPC(t)
			p.garam.refused = c.refused

			named, err := p.apart(t, "mira", false, nil, nil)

			require.ErrorIs(t, err, botrun.ErrApart)
			assert.Equal(t, c.kind, errorx.KindOf(err))
			assert.Equal(t, "not run", named)
			assert.Empty(t, p.runs(t))
		})
	}
}

func TestApart_NamesNoRunOfAPersonalBotNorAtAnOldGaram(t *testing.T) {
	p := newPC(t)
	named, err := p.apart(t, "jin", false, nil, nil)
	require.NoError(t, err)
	assert.Empty(t, named)

	p.garam.refused = botrun.ErrUnsupported
	named, err = p.apart(t, "mira", false, nil, nil)

	require.NoError(t, err)
	assert.Empty(t, named)
	assert.Empty(t, p.runs(t))
}
