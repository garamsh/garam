package runstate

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/garamsh/garam/bot/api/hubtool"
)

const (
	// answerKept is how long garam's word that a run stands is taken for the uses after the one it was asked for.
	answerKept = 10 * time.Second
	// askWithin bounds asking about a run, and attemptWithin one attempt at it. An attempt garam did not answer is
	// made again after firstWait, which doubles.
	askWithin     = 8 * time.Second
	attemptWithin = 3 * time.Second
	firstWait     = 250 * time.Millisecond
	// processEnds is how long a run that does not stand is left to the Bot's process to end. It is garam's own
	// bound of what follows its word to stop.
	processEnds = 30 * time.Second
	// lookEvery is how often the runs left and those of a token held are looked at, and so how often a stop that
	// failed is tried again.
	lookEvery = 5 * time.Second
	// unsaidKept is how long garam having said nothing of a run is taken for what it allows, so that not each call
	// waits for it.
	unsaidKept = 5 * time.Second
	// stopWithin bounds stopping the workspaces of one Bot, which is tried again after.
	stopWithin = 30 * time.Second
	// stoppedKept is how long the processes of stopped workspaces may take to end.
	stoppedKept = time.Minute
)

// Bot is a Bot as the cluster and garam name it.
type Bot struct {
	Namespace, Name, UID string
	// GRN is garam's name of it.
	GRN string
}

// State is what garam says of a run.
type State struct {
	Stands bool
	// Allow is what a run that an automation began may use of garam's tools, and nil for any other run, which it
	// does not bound.
	Allow *hubtool.Allow
}

// Garam answers how a run of a bot stands. Its error is garam answering nothing that says so.
type Garam interface {
	State(ctx context.Context, bot, run string) (State, error)
}

// ErrOver is garam saying that a run stands no more, and ErrUnsaid garam saying nothing of it in time.
var (
	ErrOver   = errors.New("the run stands no more")
	ErrUnsaid = errors.New("garam says nothing of the run")
)

// Config is what a Runs is made from.
type Config struct {
	Garam Garam
	// End ends the ways open for run of the Bot of uid, and answers whether one was.
	End func(uid, run string) bool
	// Dropped is told of the Bot of uid once End ended a way of it.
	Dropped func(uid string)
	// Stop stops the workspaces of bot, and so every process in them. It asks still before each, and stops none
	// once that is false: the Bot's process has ended the run, and may be at the next.
	Stop func(ctx context.Context, bot Bot, still func() bool) error
	Log  *slog.Logger
}

// Runs is what is known of the runs the Bots are at. It is the connector's memory alone: one that starts again asks
// garam anew.
type Runs struct {
	cfg Config

	mu sync.Mutex
	// Each is by the Bot's uid: the run garam last said stands or said nothing of, the last it said does not, the question on its way,
	// the run whose way was ended here and that the Bot's process has not ended, and the run a token is held of.
	stood  map[string]standing
	over   map[string]string
	asking map[string]*question
	left   map[string]*leftRun
	held   map[string]heldRun
}

// standing is what is taken of run until until: garam's word that it stands, or where unsaid that it says nothing.
type standing struct {
	run    string
	until  time.Time
	allow  *hubtool.Allow
	unsaid bool
}

// question is one asking of garam, whose answer every use meanwhile waits for.
type question struct {
	run  string
	done chan struct{}
	// ends is whether the run is ended where garam says nothing: a use waits for the answer that needs the run
	// to stand.
	ends  bool
	state State
	err   error
}

// leftRun is a run whose processes are stopped at due, and forgotten once they were and forget has passed.
type leftRun struct {
	bot         Bot
	run         string
	due, forget time.Time
	// stopping is whether its workspaces are being stopped now.
	stopping bool
}

// heldRun is a run of which something given holds until until, as a token at a gateway.
type heldRun struct {
	bot   Bot
	run   string
	until time.Time
}

// New returns the Runs under cfg.
func New(cfg Config) (*Runs, error) {
	if cfg.Garam == nil || cfg.End == nil || cfg.Dropped == nil || cfg.Stop == nil {
		return nil, errors.New("the runs of the Bots need garam, and what ends a run")
	}
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.DiscardHandler)
	}

	return &Runs{
		cfg: cfg, stood: map[string]standing{}, over: map[string]string{}, asking: map[string]*question{},
		left: map[string]*leftRun{}, held: map[string]heldRun{},
	}, nil
}

// Stands is whether run of bot stands, by a word of garam's of at most answerKept ago. Of a run of which garam says
// anything else, or nothing in time, the way is ended, and then its processes where the Bot's own process does not
// end them. Where ctx ends first it answers false, and ends nothing for that.
func (r *Runs) Stands(ctx context.Context, bot Bot, run string) bool {
	state, err := r.state(ctx, bot, run, true)

	return err == nil && state.Stands
}

// Allow is what run of bot may use of garam's tools, by the word that Stands goes by, and nil where nothing bounds
// it. It is ErrOver of a run that does not stand, and ErrUnsaid where garam says nothing, for which alone it ends no
// run.
func (r *Runs) Allow(ctx context.Context, bot Bot, run string) (*hubtool.Allow, error) {
	state, err := r.state(ctx, bot, run, false)
	if err == nil && !state.Stands {
		err = ErrOver
	}

	return state.Allow, err
}

// state is garam's word on run of bot of at most answerKept ago. ends is that the run is ended where garam says
// nothing.
func (r *Runs) state(ctx context.Context, bot Bot, run string, ends bool) (State, error) {
	for {
		r.mu.Lock()
		stood, q := r.stood[bot.UID], r.asking[bot.UID]
		kept := stood.run == run && time.Now().Before(stood.until)
		switch {
		case r.over[bot.UID] == run:
			r.mu.Unlock()
			return State{}, nil
		case kept && !stood.unsaid:
			r.mu.Unlock()
			return State{Stands: true, Allow: stood.allow}, nil
		case kept && !ends:
			r.mu.Unlock()
			return State{}, ErrUnsaid
		case q == nil:
			q = r.question(ctx, bot, run)
		}
		if q.run == run {
			q.ends = q.ends || ends
		}
		r.mu.Unlock()
		select {
		case <-ctx.Done():
			return State{}, ErrUnsaid
		case <-q.done:
		}
		if q.run == run {
			return q.state, q.err
		}
	}
}

// question begins asking garam about run of bot, which goes on past ctx: the uses that wait for the answer are
// others' too, and an asking given up would end the run. Its caller holds mu.
func (r *Runs) question(ctx context.Context, bot Bot, run string) *question {
	q := &question{run: run, done: make(chan struct{})}
	r.asking[bot.UID] = q
	go r.settle(context.WithoutCancel(ctx), bot, q)

	return q
}

// settle asks garam q and keeps what it says.
func (r *Runs) settle(ctx context.Context, bot Bot, q *question) {
	asked, state, err := r.word(ctx, bot.GRN, q.run)
	r.mu.Lock()
	delete(r.asking, bot.UID)
	q.state = state
	ended := false
	switch {
	case err == nil && state.Stands:
		r.stood[bot.UID] = standing{run: q.run, until: asked.Add(answerKept), allow: state.Allow}
	case err != nil && !q.ends:
		q.err = ErrUnsaid
		r.stood[bot.UID] = standing{run: q.run, until: time.Now().Add(unsaidKept), unsaid: true}
	default:
		q.state = State{}
		if err == nil {
			r.over[bot.UID] = q.run
		}
		// A run the Bot's process ended itself meanwhile has no way, and nothing is left of it.
		if ended = r.cfg.End(bot.UID, q.run); ended {
			r.left[bot.UID] = &leftRun{bot: bot, run: q.run, due: time.Now().Add(processEnds)}
		}
	}
	r.mu.Unlock()
	if ended {
		r.cfg.Dropped(bot.UID)
		r.cfg.Log.Warn("a run that does not stand is ended", "namespace", bot.Namespace, "bot", bot.Name, "run", q.run,
			"error", err)
	}
	close(q.done)
}

// word is garam's word on run of the bot grn, and when it was asked for. Its error is garam saying nothing of it in
// askWithin.
func (r *Runs) word(ctx context.Context, grn, run string) (asked time.Time, state State, err error) {
	ctx, cancel := context.WithTimeout(ctx, askWithin)
	defer cancel()
	for wait := firstWait; ; wait *= 2 {
		asked = time.Now()
		attempt, end := context.WithTimeout(ctx, attemptWithin)
		state, err = r.cfg.Garam.State(attempt, grn, run)
		end()
		if err == nil {
			return asked, state, nil
		}
		select {
		case <-ctx.Done():
			return asked, State{}, err
		case <-time.After(wait):
		}
	}
}

// Over is whether garam said that run of the Bot of uid stands no more. No way is opened for it again.
func (r *Runs) Over(uid, run string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	return run != "" && r.over[uid] == run
}

// Left is whether processes of a run that was ended here may go on at the Bot of uid, whose requests then are of
// no run that can be told.
func (r *Runs) Left(uid string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, left := r.left[uid]

	return left
}

// Began is a way having been opened of run for the Bot of uid, by its own process, which then has nothing left of one
// ended here before. It answers false where garam said meanwhile that run stands no more: the way is then to be ended.
func (r *Runs) Began(uid, run string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if run != "" && r.over[uid] == run {
		return false
	}
	delete(r.left, uid)

	return true
}

// ProcessEnded is the Bot of uid's own process saying that its run has ended: nothing of it is left.
func (r *Runs) ProcessEnded(uid string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.left, uid)
}

// Held has garam asked about run of bot on and on until until, since what was given for it is used until then
// without a word here.
func (r *Runs) Held(bot Bot, run string, until time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if held := r.held[bot.UID]; held.run != run || held.until.Before(until) {
		r.held[bot.UID] = heldRun{bot: bot, run: run, until: until}
	}
}

// Run asks about each run something given is held of, and stops the processes of each that was ended here and that
// the Bot's process did not end in time, until ctx ends.
func (r *Runs) Run(ctx context.Context) error {
	var stops sync.WaitGroup
	defer stops.Wait()
	tick := time.NewTicker(lookEvery)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
			r.askHeld(ctx)
			for _, run := range r.dueLeft() {
				// Beside the others, whose asking waits for no Bot's stop.
				stops.Go(func() { r.stopLeft(ctx, run) })
			}
		}
	}
}

// askHeld asks about each run something is held of whose word would be older than answerKept by the next look.
func (r *Runs) askHeld(ctx context.Context) {
	now := time.Now()
	r.mu.Lock()
	defer r.mu.Unlock()
	for uid, held := range r.held {
		stood := r.stood[uid]
		switch {
		case !now.Before(held.until) || r.over[uid] == held.run:
			delete(r.held, uid)
		case r.asking[uid] == nil && (stood.run != held.run || stood.unsaid || !now.Add(lookEvery).Before(stood.until)):
			r.question(ctx, held.bot, held.run).ends = true
		}
	}
}

// dueLeft are the runs whose processes are to be stopped now, each marked so until stopLeft has.
func (r *Runs) dueLeft() []*leftRun {
	now := time.Now()
	var due []*leftRun
	r.mu.Lock()
	defer r.mu.Unlock()
	for uid, run := range r.left {
		switch {
		case !run.forget.IsZero() && !now.Before(run.forget):
			delete(r.left, uid)
		case run.forget.IsZero() && !run.stopping && !now.Before(run.due):
			run.stopping = true
			due = append(due, run)
		}
	}

	return due
}

// stopLeft stops the workspaces of run while it is what is left at its Bot.
func (r *Runs) stopLeft(ctx context.Context, run *leftRun) {
	log := r.cfg.Log.With("namespace", run.bot.Namespace, "bot", run.bot.Name, "run", run.run)
	ctx, cancel := context.WithTimeout(ctx, stopWithin)
	defer cancel()
	err := r.cfg.Stop(ctx, run.bot, func() bool {
		r.mu.Lock()
		defer r.mu.Unlock()
		return r.left[run.bot.UID] == run
	})
	r.mu.Lock()
	run.stopping = false
	if err == nil {
		run.forget = time.Now().Add(stoppedKept)
	}
	r.mu.Unlock()
	if err != nil {
		log.Warn("the workspaces of a run that does not stand are not stopped yet", "error", err)
		return
	}
	log.Warn("the workspaces of a run that does not stand are stopped: its process did not end it")
}
