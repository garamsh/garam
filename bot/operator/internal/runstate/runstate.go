package runstate

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"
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
	// lookEvery is how often the runs left are looked at, and so how often a stop that failed is tried again.
	lookEvery = 5 * time.Second
	// stoppedKept is how long the processes of stopped workspaces may take to end.
	stoppedKept = time.Minute
)

// Bot is a Bot as the cluster and garam name it.
type Bot struct {
	Namespace, Name, UID string
	// GRN is garam's name of it.
	GRN string
}

// Garam answers whether a run of a bot stands. Its error is garam answering nothing that says so.
type Garam interface {
	Stands(ctx context.Context, bot, run string) (bool, error)
}

// Config is what a Runs is made from.
type Config struct {
	Garam Garam
	// End ends the ways open for run of the Bot of uid, and answers whether one was.
	End func(uid, run string) bool
	// Dropped is told of the Bot of uid once End ended a way of it.
	Dropped func(uid string)
	// Stop stops the workspaces of bot, and so every process in them.
	Stop func(ctx context.Context, bot Bot) error
	Log  *slog.Logger
}

// Runs is what is known of the runs the Bots are at. It is the connector's memory alone: one that starts again asks
// garam anew.
type Runs struct {
	cfg Config

	mu sync.Mutex
	// Each is by the Bot's uid: the run garam last said stands, the last it said does not, the question on its way,
	// and the run whose way was ended here and that the Bot's process has not ended.
	stood  map[string]standing
	over   map[string]string
	asking map[string]*question
	left   map[string]leftRun
}

type standing struct {
	run   string
	until time.Time
}

// question is one asking of garam, whose answer every use meanwhile waits for.
type question struct {
	run    string
	done   chan struct{}
	stands bool
}

// leftRun is a run whose processes are stopped at due, and forgotten once they were and forget has passed.
type leftRun struct {
	bot         Bot
	run         string
	due, forget time.Time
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
		left: map[string]leftRun{},
	}, nil
}

// Stands is whether run of bot stands, by a word of garam's of at most answerKept ago. Of a run of which garam says
// anything else, or nothing in time, the way is ended, and then its processes where the Bot's own process does not
// end them. Where ctx ends first it answers false, and ends nothing for that.
func (r *Runs) Stands(ctx context.Context, bot Bot, run string) bool {
	for {
		r.mu.Lock()
		stood, q := r.stood[bot.UID], r.asking[bot.UID]
		switch {
		case r.over[bot.UID] == run:
			r.mu.Unlock()
			return false
		case stood.run == run && time.Now().Before(stood.until):
			r.mu.Unlock()
			return true
		case q == nil:
			q = &question{run: run, done: make(chan struct{})}
			r.asking[bot.UID] = q
			// The uses that wait for the answer are others' too, so it is not this one's to give up.
			go r.settle(context.WithoutCancel(ctx), bot, q)
		}
		r.mu.Unlock()
		select {
		case <-ctx.Done():
			return false
		case <-q.done:
		}
		if q.run == run {
			return q.stands
		}
	}
}

// settle asks garam q and keeps what it says.
func (r *Runs) settle(ctx context.Context, bot Bot, q *question) {
	asked, stands, err := r.word(ctx, bot.GRN, q.run)
	r.mu.Lock()
	delete(r.asking, bot.UID)
	q.stands = err == nil && stands
	ended := false
	switch {
	case q.stands:
		r.stood[bot.UID] = standing{run: q.run, until: asked.Add(answerKept)}
	default:
		if err == nil {
			r.over[bot.UID] = q.run
		}
		// A run the Bot's process ended itself meanwhile has no way, and nothing is left of it.
		if ended = r.cfg.End(bot.UID, q.run); ended {
			r.left[bot.UID] = leftRun{bot: bot, run: q.run, due: time.Now().Add(processEnds)}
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
func (r *Runs) word(ctx context.Context, grn, run string) (asked time.Time, stands bool, err error) {
	ctx, cancel := context.WithTimeout(ctx, askWithin)
	defer cancel()
	for wait := firstWait; ; wait *= 2 {
		asked = time.Now()
		attempt, end := context.WithTimeout(ctx, attemptWithin)
		stands, err = r.cfg.Garam.Stands(attempt, grn, run)
		end()
		if err == nil {
			return asked, stands, nil
		}
		select {
		case <-ctx.Done():
			return asked, false, err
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

// ProcessEnded is the Bot of uid's own process saying that its run has ended, or that it begins another: nothing of
// one ended here is left.
func (r *Runs) ProcessEnded(uid string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.left, uid)
}

// Run stops the processes of each run that was ended here and that the Bot's process did not end in time, until ctx
// ends.
func (r *Runs) Run(ctx context.Context) error {
	tick := time.NewTicker(lookEvery)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
			r.stopLeft(ctx)
		}
	}
}

func (r *Runs) stopLeft(ctx context.Context) {
	now := time.Now()
	var due []leftRun
	r.mu.Lock()
	for uid, run := range r.left {
		switch {
		case !run.forget.IsZero() && !now.Before(run.forget):
			delete(r.left, uid)
		case run.forget.IsZero() && !now.Before(run.due):
			due = append(due, run)
		}
	}
	r.mu.Unlock()
	for _, run := range due {
		log := r.cfg.Log.With("namespace", run.bot.Namespace, "bot", run.bot.Name, "run", run.run)
		if err := r.cfg.Stop(ctx, run.bot); err != nil {
			log.Warn("the workspaces of a run that does not stand are not stopped yet", "error", err)
			continue
		}
		log.Warn("the workspaces of a run that does not stand are stopped: its process did not end it")
		r.mu.Lock()
		if held, ok := r.left[run.bot.UID]; ok && held.run == run.run {
			held.forget = time.Now().Add(stoppedKept)
			r.left[run.bot.UID] = held
		}
		r.mu.Unlock()
	}
}
