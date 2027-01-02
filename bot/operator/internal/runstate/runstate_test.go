package runstate_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/bot/operator/internal/runstate"
)

const (
	runOne = "run-1"
	runTwo = "run-2"
	// named is the Bot of most tests, and another the one beside it.
	named   = "mira"
	another = "ada"
)

var mira = runstate.Bot{Namespace: "bots", Name: named, UID: "uid-1", GRN: "grn:acme/iam/bot/mira"}

// world is garam, and a place with the ways and the workspaces of Bots.
type world struct {
	mu sync.Mutex
	// says is garam's word on each run, and fails how many askings more it answers nothing to.
	says map[string]bool
	// allows is what it lets each run use, where anything bounds it.
	allows map[string]*hubtool.Allow
	fails  int
	takes  time.Duration
	asked  []string
	// open are the runs that have a way open, dropped and stopped what was told of whom.
	open             map[string]bool
	dropped, stopped []string
	stopFails        int
	// hangs is the Bot whose stop never answers, and looks what each stop was told of whether to go on, by the Bot.
	hangs    string
	hangings int
	looks    map[string]func() bool
}

func (w *world) State(ctx context.Context, bot, run string) (runstate.State, error) {
	select {
	case <-ctx.Done():
		return runstate.State{}, ctx.Err()
	case <-time.After(w.takes):
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.asked = append(w.asked, bot+" "+run)
	if w.fails != 0 {
		w.fails--
		return runstate.State{}, assert.AnError
	}
	return runstate.State{Stands: w.says[run], Allow: w.allows[run]}, nil
}

// runs is the Runs over w, which look at what is left until the test ends.
func (w *world) runs(t *testing.T) *runstate.Runs {
	t.Helper()
	runs, err := runstate.New(runstate.Config{
		Garam: w,
		End: func(_, run string) bool {
			was := w.open[run]
			delete(w.open, run)
			return was
		},
		Dropped: func(uid string) { w.dropped = append(w.dropped, uid) },
		Stop: func(ctx context.Context, bot runstate.Bot, still func() bool) error {
			w.mu.Lock()
			if w.looks != nil {
				w.looks[bot.Name] = still
			}
			hangs := w.hangs == bot.Name
			if hangs {
				w.hangings++
			}
			w.mu.Unlock()
			if hangs {
				<-ctx.Done()
				return ctx.Err()
			}
			if !still() {
				return nil
			}
			w.mu.Lock()
			defer w.mu.Unlock()
			if w.stopFails > 0 {
				w.stopFails--
				return assert.AnError
			}
			w.stopped = append(w.stopped, bot.Name)
			return nil
		},
	})
	require.NoError(t, err)
	ctx, end := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- runs.Run(ctx) }()
	t.Cleanup(func() {
		end()
		assert.NoError(t, <-done)
	})
	return runs
}

// stops are the Bots whose workspaces were stopped, and how many stops still fail.
func (w *world) stops() (stopped []string, fail int) {
	synctest.Wait()
	w.mu.Lock()
	defer w.mu.Unlock()
	return slices.Clone(w.stopped), w.stopFails
}

func TestRuns_AskOnceForTheUsesOfTenSeconds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := &world{says: map[string]bool{runOne: true}, open: map[string]bool{runOne: true}, takes: time.Second}
		runs := w.runs(t)
		var uses sync.WaitGroup
		for range 5 {
			uses.Go(func() { assert.True(t, runs.Stands(t.Context(), mira, runOne)) })
		}
		uses.Wait()
		assert.Equal(t, []string{mira.GRN + " run-1"}, w.asked)

		// The ten seconds are from the asking and not from the answer, a second later.
		time.Sleep(9*time.Second - time.Millisecond)
		assert.True(t, runs.Stands(t.Context(), mira, runOne))
		assert.Len(t, w.asked, 1)
		time.Sleep(time.Millisecond)
		w.says[runOne] = false
		assert.False(t, runs.Stands(t.Context(), mira, runOne), "a run told to stop meanwhile")
		assert.Len(t, w.asked, 2)
	})
}

func TestRuns_EndARunGaramSaysDoesNotStand(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := &world{says: map[string]bool{runTwo: true}, open: map[string]bool{runOne: true}}
		runs := w.runs(t)
		assert.False(t, runs.Over(mira.UID, runOne))

		assert.False(t, runs.Stands(t.Context(), mira, runOne))

		assert.Empty(t, w.open)
		assert.Equal(t, []string{mira.UID}, w.dropped)
		assert.True(t, runs.Over(mira.UID, runOne))
		assert.True(t, runs.Left(mira.UID))
		assert.False(t, runs.Stands(t.Context(), mira, runOne))
		assert.Len(t, w.asked, 1, "garam's word on a run that ended does not change")

		// Its process ends it, and begins another.
		runs.ProcessEnded(mira.UID)
		w.open[runTwo] = true
		assert.False(t, runs.Left(mira.UID))
		assert.True(t, runs.Stands(t.Context(), mira, runTwo))
		assert.False(t, runs.Over(mira.UID, runTwo))
		time.Sleep(2 * time.Minute)
		stopped, _ := w.stops()
		assert.Empty(t, stopped)
	})
}

func TestRuns_StopTheWorkspacesOfARunItsProcessDoesNotEnd(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := &world{open: map[string]bool{runOne: true}, stopFails: 1}
		runs := w.runs(t)
		assert.False(t, runs.Stands(t.Context(), mira, runOne))

		time.Sleep(30*time.Second - time.Millisecond)
		_, fail := w.stops()
		assert.Equal(t, 1, fail, "its process has thirty seconds")
		time.Sleep(time.Millisecond)
		stopped, fail := w.stops()
		assert.Zero(t, fail)
		assert.Empty(t, stopped)
		time.Sleep(5 * time.Second)
		stopped, _ = w.stops()
		assert.Equal(t, []string{named}, stopped, "a stop that failed is tried again")
		assert.True(t, runs.Left(mira.UID), "what is stopped may take a while to end")

		time.Sleep(2 * time.Minute)
		stopped, _ = w.stops()
		assert.Len(t, stopped, 1)
		assert.False(t, runs.Left(mira.UID))
	})
}

// One Bot's workspaces that do not stop keep nobody waiting, and are tried again.
func TestRuns_AskAndStopBesideAStopThatHangs(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ada := runstate.Bot{Namespace: "bots", Name: another, UID: "uid-2", GRN: "grn:acme/iam/bot/ada"}
		w := &world{says: map[string]bool{}, open: map[string]bool{runOne: true, runTwo: true}, hangs: named}
		runs := w.runs(t)
		assert.False(t, runs.Stands(t.Context(), mira, runOne))
		time.Sleep(time.Second)
		assert.False(t, runs.Stands(t.Context(), ada, runTwo))
		time.Sleep(40 * time.Second)
		stopped, _ := w.stops()
		assert.Equal(t, []string{another}, stopped)
		w.mu.Lock()
		assert.Equal(t, 1, w.hangings, "a stop that goes on is not made beside itself")
		w.mu.Unlock()
		w.mu.Lock()
		w.says["run-3"] = true
		asked := len(w.asked)
		w.mu.Unlock()
		runs.Held(ada, "run-3", time.Now().Add(time.Minute))
		time.Sleep(5 * time.Second)
		synctest.Wait()
		w.mu.Lock()
		assert.Len(t, w.asked, asked+1)
		w.hangs = ""
		w.mu.Unlock()
		time.Sleep(25 * time.Second)
		stopped, _ = w.stops()
		assert.Equal(t, []string{another, named}, stopped)
	})
}

// A stop is of the run that was ended alone: its Bot's process may have ended it meanwhile and be at the next.
func TestRuns_StopNoWorkspaceOfTheRunAfter(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := &world{says: map[string]bool{runTwo: true}, open: map[string]bool{runOne: true}, hangs: named, looks: map[string]func() bool{}}
		runs := w.runs(t)
		assert.False(t, runs.Stands(t.Context(), mira, runOne))
		time.Sleep(31 * time.Second)
		synctest.Wait()
		w.mu.Lock()
		still := w.looks[named]
		w.mu.Unlock()
		require.True(t, still())
		assert.True(t, runs.Began(mira.UID, runTwo))
		assert.False(t, still())
		// The next one that is ended is another.
		w.open[runTwo] = true
		w.says[runTwo] = false
		assert.False(t, runs.Stands(t.Context(), mira, runTwo))
		assert.False(t, still())
	})
}

func TestRuns_BeginNoneThatGaramEndedMeanwhile(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := &world{open: map[string]bool{runOne: true}}
		runs := w.runs(t)
		assert.True(t, runs.Began(mira.UID, ""), "one garam gave no name")
		assert.False(t, runs.Stands(t.Context(), mira, runOne))

		assert.False(t, runs.Began(mira.UID, runOne))

		assert.True(t, runs.Left(mira.UID), "its processes may go on")
		assert.True(t, runs.Began(mira.UID, runTwo))
		assert.False(t, runs.Left(mira.UID))
	})
}

func TestRuns_TakeNoAnswerForNo(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := &world{says: map[string]bool{runOne: true}, open: map[string]bool{runOne: true}, fails: 3}
		runs := w.runs(t)
		assert.True(t, runs.Stands(t.Context(), mira, runOne), "garam answers the fourth asking")
		assert.Len(t, w.asked, 4)
		time.Sleep(10 * time.Second)

		w.fails = -1
		from := time.Now()
		assert.False(t, runs.Stands(t.Context(), mira, runOne))
		assert.LessOrEqual(t, time.Since(from), 8*time.Second)
		assert.Empty(t, w.open)
		assert.True(t, runs.Left(mira.UID))

		// garam said nothing of the run, so it is asked again once its process opened a way for it again.
		assert.False(t, runs.Over(mira.UID, runOne))
		runs.ProcessEnded(mira.UID)
		w.fails, w.open[runOne] = 0, true
		assert.True(t, runs.Stands(t.Context(), mira, runOne))
		time.Sleep(2 * time.Minute)
		stopped, _ := w.stops()
		assert.Empty(t, stopped)
	})
}

func TestRuns_SayWhatARunMayUseByTheWordItStandsBy(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		bound := &hubtool.Allow{Tools: []string{hubtool.ReadNode}}
		w := &world{
			says: map[string]bool{runOne: true, runTwo: true}, allows: map[string]*hubtool.Allow{runOne: bound},
			open: map[string]bool{runOne: true, runTwo: true},
		}
		runs := w.runs(t)
		allow, err := runs.Allow(t.Context(), mira, runOne)
		require.NoError(t, err)
		assert.Equal(t, bound, allow)
		assert.True(t, runs.Stands(t.Context(), mira, runOne))
		assert.Len(t, w.asked, 1, "one word for both")

		// What its maker takes back holds ten seconds on.
		w.allows[runOne] = &hubtool.Allow{}
		time.Sleep(10*time.Second - time.Millisecond)
		allow, err = runs.Allow(t.Context(), mira, runOne)
		require.NoError(t, err)
		assert.Equal(t, bound, allow)
		time.Sleep(time.Millisecond)
		allow, err = runs.Allow(t.Context(), mira, runOne)
		require.NoError(t, err)
		assert.Equal(t, &hubtool.Allow{}, allow)

		allow, err = runs.Allow(t.Context(), mira, runTwo)
		require.NoError(t, err)
		assert.Nil(t, allow, "nothing bounds it, and no other run's list does")

		w.says[runTwo] = false
		time.Sleep(10 * time.Second)
		_, err = runs.Allow(t.Context(), mira, runTwo)
		require.ErrorIs(t, err, runstate.ErrOver)
		assert.False(t, w.open[runTwo])
		_, err = runs.Allow(t.Context(), mira, runTwo)
		require.ErrorIs(t, err, runstate.ErrOver)
	})
}

// A bot's own tools are refused while garam says nothing, and its run goes on. A use that needs it to stand ends it.
func TestRuns_EndNoRunForWhatItMayUse(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := &world{says: map[string]bool{runOne: true}, open: map[string]bool{runOne: true}, fails: -1}
		runs := w.runs(t)
		from := time.Now()
		_, err := runs.Allow(t.Context(), mira, runOne)
		require.ErrorIs(t, err, runstate.ErrUnsaid)
		assert.LessOrEqual(t, time.Since(from), 8*time.Second)
		assert.True(t, w.open[runOne])
		asked := len(w.asked)
		_, err = runs.Allow(t.Context(), mira, runOne)
		require.ErrorIs(t, err, runstate.ErrUnsaid)
		assert.Len(t, w.asked, asked, "not each call waits for it")

		time.Sleep(5 * time.Second)
		var both sync.WaitGroup
		both.Go(func() {
			_, err := runs.Allow(t.Context(), mira, runOne)
			assert.Error(t, err)
		})
		synctest.Wait()
		both.Go(func() { assert.False(t, runs.Stands(t.Context(), mira, runOne)) })
		both.Wait()
		assert.False(t, w.open[runOne], "a use of a connection waited for the same word")
	})
}

// A token that is held is a use of the run, so garam saying nothing ends it with no use here.
func TestRuns_EndARunWhoseTokenIsHeldWhereGaramSaysNothing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := &world{says: map[string]bool{runOne: true}, open: map[string]bool{runOne: true}, fails: -1}
		runs := w.runs(t)
		_, err := runs.Allow(t.Context(), mira, runOne)
		require.ErrorIs(t, err, runstate.ErrUnsaid)
		runs.Held(mira, runOne, time.Now().Add(time.Minute))
		time.Sleep(14 * time.Second)
		synctest.Wait()
		w.mu.Lock()
		assert.False(t, w.open[runOne])
		w.fails = 0
		w.mu.Unlock()
		time.Sleep(time.Minute)
	})
}

func TestRuns_AskAgainForAUseWhereGaramSaidNothing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := &world{says: map[string]bool{runOne: true}, open: map[string]bool{runOne: true}, fails: -1}
		runs := w.runs(t)
		_, err := runs.Allow(t.Context(), mira, runOne)
		require.ErrorIs(t, err, runstate.ErrUnsaid)
		w.fails = 0
		assert.True(t, runs.Stands(t.Context(), mira, runOne))
		_, err = runs.Allow(t.Context(), mira, runOne)
		require.NoError(t, err)
	})
}

// A garam that hangs is no answer either, and keeps nobody longer.
func TestRuns_BoundAnAskingThatHangs(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := &world{open: map[string]bool{runOne: true}, takes: time.Hour}
		runs := w.runs(t)
		from := time.Now()
		assert.False(t, runs.Stands(t.Context(), mira, runOne))
		assert.Equal(t, 8*time.Second, time.Since(from))
		assert.Empty(t, w.open)
	})
}

func TestRuns_AUseThatIsGivenUpEndsNothing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := &world{says: map[string]bool{runOne: true}, open: map[string]bool{runOne: true}, takes: time.Second}
		runs := w.runs(t)
		ctx, giveUp := context.WithCancel(t.Context())
		go func() {
			time.Sleep(time.Millisecond)
			giveUp()
		}()
		assert.False(t, runs.Stands(ctx, mira, runOne))

		assert.True(t, runs.Stands(t.Context(), mira, runOne))
		assert.Len(t, w.asked, 1, "the asking went on for the next use")
		assert.True(t, w.open[runOne])
	})
}

// A gateway uses the token it holds without a word here, so garam is asked on.
func TestRuns_AskOnWhileATokenOfTheRunIsHeld(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := &world{says: map[string]bool{runOne: true}, open: map[string]bool{runOne: true}}
		runs := w.runs(t)
		asked := func() int {
			synctest.Wait()
			w.mu.Lock()
			defer w.mu.Unlock()
			return len(w.asked)
		}
		require.True(t, runs.Stands(t.Context(), mira, runOne))
		runs.Held(mira, runOne, time.Now().Add(time.Minute))
		runs.Held(mira, runOne, time.Now().Add(time.Second))
		for range 11 {
			before := asked()
			time.Sleep(5 * time.Second)
			assert.LessOrEqual(t, asked()-before, 1)
		}
		assert.GreaterOrEqual(t, asked(), 7, "no word of more than ten seconds ago")
		time.Sleep(10 * time.Second)
		before := asked()
		time.Sleep(time.Minute)
		assert.Equal(t, before, asked(), "nothing is held any more")

		runs.Held(mira, runOne, time.Now().Add(time.Minute))
		w.mu.Lock()
		w.says[runOne] = false
		w.mu.Unlock()
		time.Sleep(10 * time.Second)
		before = asked()
		assert.True(t, runs.Over(mira.UID, runOne))
		assert.Equal(t, []string{mira.UID}, w.dropped)
		time.Sleep(15 * time.Second)
		assert.Equal(t, before, asked(), "garam's word on a run that ended does not change")
	})
}

// A run its process ended while garam was asked leaves nothing to stop.
func TestRuns_LeaveWhatItsProcessEnded(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := &world{says: map[string]bool{runTwo: true}, open: map[string]bool{runTwo: true}}
		runs := w.runs(t)
		assert.False(t, runs.Stands(t.Context(), mira, runOne))
		assert.False(t, runs.Left(mira.UID))
		assert.True(t, w.open[runTwo], "another run's way stays")
		assert.Empty(t, w.dropped)
		time.Sleep(2 * time.Minute)
		stopped, _ := w.stops()
		assert.Empty(t, stopped)
	})
}

func TestHTTPGaram_ReadsAnythingButStandsAsNo(t *testing.T) {
	for name, c := range map[string]struct {
		status         int
		body           string
		stands, silent bool
		allow          *hubtool.Allow
	}{
		"an automation's": {
			status: 200, body: `{"stands":true,"allow":{"tools":["read_node"],"outputs":["mail"]}}`, stands: true,
			allow: &hubtool.Allow{Tools: []string{"read_node"}, Outputs: []string{"mail"}},
		},
		"one that lets nothing": {
			status: 200, body: `{"stands":true,"allow":{"tools":[],"outputs":[]}}`, stands: true,
			allow: &hubtool.Allow{Tools: []string{}, Outputs: []string{}},
		},
		"stands":          {status: 200, body: `{"stands":true}`, stands: true},
		"ended":           {status: 200, body: `{"stands":false}`},
		"no run of its":   {status: 404, body: `{"kind":"not_found","message":"no such run"}`},
		"not its bot":     {status: 403, body: `{"kind":"permission_denied","message":"not its bot"}`},
		"no run's name":   {status: 400, body: `{"kind":"invalid_argument","message":"no run's name"}`},
		"a proxy's 404":   {status: 404, body: `<html>not found</html>`, silent: true},
		"a gateway's 403": {status: 403, silent: true},
		"another's 404":   {status: 404, body: `{"error":"not_found"}`, silent: true},
		"a kind alone":    {status: 400, body: `{"kind":"invalid_argument"}`, silent: true},
		"words alone":     {status: 404, body: `{"message":"not found"}`, silent: true},
		"another answer":  {status: 200, body: `{}`, silent: true},
		"no answer of it": {status: 200, body: `<html>`, silent: true},
		"no content":      {status: 204, silent: true},
		"busy":            {status: 429, silent: true},
		"not signed in":   {status: 401, silent: true},
		"broken":          {status: 500, silent: true},
	} {
		t.Run(name, func(t *testing.T) {
			var asked string
			garam := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				asked = r.Method + " " + r.URL.EscapedPath()
				w.WriteHeader(c.status)
				_, _ = w.Write([]byte(c.body))
			}))
			defer garam.Close()

			said, err := runstate.HTTPGaram{BaseURL: garam.URL + "/", Client: garam.Client()}.State(t.Context(), mira.GRN, runOne)

			assert.Equal(t, runstate.State{Stands: c.stands, Allow: c.allow}, said)
			assert.Equal(t, c.silent, err != nil, "%v", err)
			assert.Equal(t, "GET /bots/grn:acme%2Fiam%2Fbot%2Fmira/runs/run-1", asked)
		})
	}
}
