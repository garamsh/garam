package errand

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/lib/errorx"
)

// The pace of the errands.
const (
	// roundEvery is how often garam is asked without being told to, and
	// what is due is removed.
	roundEvery = time.Hour
	// retryAfter is how long a call garam did not answer waits for the
	// next.
	retryAfter = 30 * time.Second
	// keepEvery is how often a run says that it goes on.
	keepEvery = 30 * time.Second
	// readEvery is how often a run looks at its Bot.
	readEvery = 2 * time.Second
	// startLimit is how long a Bot may take to begin, waitLimit one that
	// says it cannot, and silentLimit a place that does not answer.
	startLimit  = 10 * time.Minute
	waitLimit   = 2 * time.Minute
	silentLimit = 2 * time.Minute
	// endLimit is how long a Bot whose run is over may take to end its
	// turn.
	endLimit = 2 * time.Minute
	// settleLimit bounds stopping a Bot, and quitLimit that while the
	// app quits.
	settleLimit = time.Minute
	// lookEvery is how often a bot whose errand is held back here is
	// looked at again.
	lookEvery = 10 * time.Second
	// checkLimit is how long an engine may take to say what the daemon
	// asks of it before it counts as one that does not answer.
	checkLimit = 2 * time.Minute
	// pausedLimit is how long a bot at work may be stopped before that
	// is a pause: a change of its settings stops it for a moment.
	pausedLimit = 30 * time.Second
	quitLimit   = 5 * time.Second
)

// How long a workspace is kept: after its task is over, and after the
// last run of one nobody ends.
const (
	keptClosed = 7 * 24 * time.Hour
	keptIdle   = 90 * 24 * time.Hour
)

// goesOnFor is how long after its run ended an errand goes on by itself,
// as long as one its owner gave waits at garam (ADR-0398 decision 14).
const goesOnFor = 7 * 24 * time.Hour

// Service takes the errands that wait for this PC, runs each in a Bot
// of its own and answers its bot's calls.
type Service struct {
	garam      Garam
	place      Place
	keys       Keys
	repository Repository
	// name draws the name of a new errand Bot.
	name  func() string
	touch chan struct{}

	// tidied says that what an earlier process left running was stopped.
	// The loop alone reads it.
	tidied bool
	// held are the bots an errand waits for that could do none in the
	// last round. The loop alone uses it.
	held []string

	mu sync.Mutex
	// checking is since when each bot's engine has not answered.
	checking map[string]time.Time
	// swept is when what is due was last removed.
	swept time.Time
	// live are the runs at work by their bot's GRN: a bot does one
	// errand at a time.
	live map[string]*run
	// done is the last run of each errand that ended here, which garam
	// may still list as at work.
	done map[string]int
}

// NewService returns the Service over its parts, naming its Bots by
// name.
func NewService(garam Garam, place Place, keys Keys, repository Repository, name func() string) *Service {
	return &Service{
		garam: garam, place: place, keys: keys, repository: repository, name: name,
		touch: make(chan struct{}, 1), live: map[string]*run{}, done: map[string]int{}, checking: map[string]time.Time{},
	}
}

// Touch has garam asked now whether an errand waits.
func (s *Service) Touch() {
	select {
	case s.touch <- struct{}{}:
	default:
	}
}

// Run takes and runs errands until ctx ends, and reports each failure
// once by failed. The runs at work end with it, and garam is told of
// them when the app next runs.
func (s *Service) Run(ctx context.Context, failed func(error)) {
	var running sync.WaitGroup
	defer running.Wait()
	last := ""
	for {
		wait := roundEvery
		err := errors.Join(s.round(ctx, &running), s.sweep(ctx))
		switch {
		case ctx.Err() != nil:
			return
		case err == nil:
			last = ""
		// A PC signed out, or a garam of before errands, has none.
		case errorx.IsKind(err, errorx.KindUnauthenticated), errors.Is(err, ErrUnserved):
		default:
			if wait = retryAfter; err.Error() != last {
				last = err.Error()
				failed(err)
			}
		}
		if !s.wait(ctx, wait) {
			return
		}
	}
}

// wait waits for d, for a touch, or for a bot that was held back to be
// able to do its errand, and is false once ctx ends.
func (s *Service) wait(ctx context.Context, d time.Duration) bool {
	timer, look := time.NewTimer(d), time.NewTicker(lookEvery)
	defer timer.Stop()
	defer look.Stop()
	for {
		select {
		case <-ctx.Done():
			return false
		case <-s.touch:
			return true
		case <-timer.C:
			return true
		case <-look.C:
			for _, bot := range s.held {
				if reason, err := s.Unable(ctx, bot); err == nil && reason == "" {
					return true
				}
			}
		}
	}
}

// round ends the runs garam holds that no process has the key of, and
// takes what waits only once garam answered every one of them.
func (s *Service) round(ctx context.Context, running *sync.WaitGroup) error {
	s.held = nil
	if err := s.tidy(ctx); err != nil {
		return err
	}
	all, err := s.garam.List(ctx)
	if err != nil {
		return err
	}
	for _, e := range all {
		if e.State != StateWorking || s.holds(e) {
			continue
		}
		if err := s.garam.End(ctx, e.ID, e.Run, WhyCutOff); err != nil && !answered(err) {
			return fmt.Errorf("tell garam that a run was cut off: %w", err)
		}
	}
	resumed, failed := s.resume(ctx)
	if resumed {
		if all, err = s.garam.List(ctx); err != nil {
			return errors.Join(failed, err)
		}
	}
	return errors.Join(failed, s.take(ctx, all, running))
}

// resume has the errands whose run ended for what has passed since wait
// again, and says whether one does. They are then taken in turn as any
// other. A bot made anew under its name is another by its GRN.
func (s *Service) resume(ctx context.Context) (bool, error) {
	kept, err := s.repository.Workspaces(ctx)
	if err != nil {
		return false, err
	}
	kept = slices.DeleteFunc(kept, func(w Workspace) bool { return !w.goesOn() || s.busy(w.Bot) })
	if len(kept) == 0 {
		return false, nil
	}
	bots, err := s.garam.Bots(ctx)
	if err != nil {
		return false, err
	}
	resumed := false
	var failures []error
	for _, w := range kept {
		at := slices.IndexFunc(bots, func(b OwnBot) bool { return b.GRN == w.Bot && !b.Off })
		if at < 0 {
			continue
		}
		switch reason, err := s.Unable(ctx, bots[at].Name); {
		case errors.Is(err, ErrGone):
			continue
		case err != nil:
			failures = append(failures, fmt.Errorf("read whether the bot can go on: %w", err))
			continue
		case reason != "":
			s.held = append(s.held, bots[at].Name)
			continue
		}
		err := s.garam.Restart(ctx, w.Errand, w.Run)
		if err != nil && !answered(err) {
			failures = append(failures, fmt.Errorf("go on with an errand: %w", err))
			continue
		}
		// One that garam does not have go on is over, or was started again
		// by its owner.
		resumed = resumed || err == nil
		w.Why = ""
		failures = append(failures, s.repository.Keep(ctx, w))
	}
	return resumed, errors.Join(failures...)
}

// answered says whether err is garam's word that there is no such run to
// end.
func answered(err error) bool { return errors.Is(err, ErrOver) || errors.Is(err, ErrUnknown) }

// tidy stops the Bots an earlier process left at work, whose runs
// nobody can go on with.
func (s *Service) tidy(ctx context.Context) error {
	if s.tidied {
		return nil
	}
	kept, err := s.repository.Workspaces(ctx)
	if err != nil {
		return err
	}
	for _, w := range kept {
		if w.Message == "" {
			continue
		}
		if _, err := s.settle(ctx, w); err != nil {
			return err
		}
	}
	s.tidied = true
	return nil
}

// settle stops w's Bot and takes its message, and answers w as it then
// is: a message the Bot holds still is the next run's.
func (s *Service) settle(ctx context.Context, w Workspace) (Workspace, error) {
	held, err := s.place.Settle(ctx, w.Name, w.Message)
	if err != nil && !errors.Is(err, ErrGone) {
		return w, fmt.Errorf("stop an errand's bot: %w", err)
	}
	if held && err == nil || w.Message == "" {
		return w, nil
	}
	w.Message = ""
	return w, s.repository.Keep(ctx, w)
}

// holds says whether e's last run is one of this process.
func (s *Service) holds(e Errand) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.live[e.Bot]
	return r != nil && r.errand.ID == e.ID && r.number == e.Run || s.done[e.ID] == e.Run && e.Run > 0
}

func (s *Service) busy(bot string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.live[bot] != nil
}

// take begins the errands that wait for a bot of this PC that can do
// one and does none.
func (s *Service) take(ctx context.Context, all []Errand, running *sync.WaitGroup) error {
	if !slices.ContainsFunc(all, func(e Errand) bool { return e.State == StateWaiting }) {
		return nil
	}
	if err := s.forgetWhy(ctx, all); err != nil {
		return err
	}
	bots, err := s.garam.Bots(ctx)
	if err != nil {
		return err
	}
	var failures []error
	for _, e := range all {
		at := slices.IndexFunc(bots, func(b OwnBot) bool { return b.GRN == e.Bot && !b.Off })
		if e.State != StateWaiting || at < 0 || s.busy(e.Bot) {
			continue
		}
		r, err := s.begin(ctx, e, bots[at].Name)
		if err != nil {
			failures = append(failures, err)
		}
		if r != nil {
			running.Go(func() { r.work(ctx) })
		}
	}
	return errors.Join(failures...)
}

// forgetWhy forgets why the last run of each errand that waits again
// ended: one that then waits too long is stopped for no such reason.
func (s *Service) forgetWhy(ctx context.Context, all []Errand) error {
	kept, err := s.repository.Workspaces(ctx)
	if err != nil {
		return err
	}
	for _, w := range kept {
		waits := func(e Errand) bool { return e.ID == w.Errand && e.State == StateWaiting }
		if w.Why == "" || !slices.ContainsFunc(all, waits) {
			continue
		}
		w.Why = ""
		if err := s.repository.Keep(ctx, w); err != nil {
			return err
		}
	}
	return nil
}

// clean says whether nothing e's run could go on with may hold outside
// words: every Bot kept for its task and bot is clean, or none is kept.
func (s *Service) clean(ctx context.Context, e Errand) (bool, error) {
	kept, err := s.repository.Workspaces(ctx)
	if err != nil {
		return false, err
	}
	return !slices.ContainsFunc(kept, func(w Workspace) bool {
		return w.Org == e.Org && w.Page == e.Page && w.Bot == e.Bot && !w.Clean
	}), nil
}

// begin takes e for bot, and answers no run where it is not this PC's
// to do now.
func (s *Service) begin(ctx context.Context, e Errand, bot string) (*run, error) {
	switch reason, err := s.Unable(ctx, bot); {
	case errors.Is(err, ErrGone):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("read whether the bot can do an errand: %w", err)
	case reason != "":
		s.held = append(s.held, bot)
		return nil, nil
	}
	persona, err := s.place.Persona(ctx, bot)
	if err != nil {
		return nil, fmt.Errorf("read the errand's bot: %w", err)
	}
	clean, err := s.clean(ctx, e)
	if err != nil {
		return nil, err
	}
	taken, err := s.garam.Take(ctx, e, clean)
	if err != nil && answered(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("take an errand: %w", err)
	}
	r := &run{
		service: s, errand: e, number: taken.Run, cowork: taken.Cowork, persona: persona,
		sources: persona.sources(), conversation: taken.Conversation, fresh: taken.Fresh, bot: bot,
		settled: make(chan struct{}), stopped: make(chan struct{}),
	}
	for _, o := range r.sources {
		r.plain = append(r.plain, plainOf(o.text))
	}
	s.mu.Lock()
	s.live[e.Bot] = r
	s.mu.Unlock()
	return r, nil
}

// left takes r out of the runs at work.
func (s *Service) left(r *run) {
	s.mu.Lock()
	delete(s.live, r.errand.Bot)
	s.done[r.errand.ID] = r.number
	if r.orphaned {
		s.swept = time.Time{}
	}
	s.mu.Unlock()
	s.Touch()
}

// sweep removes the workspaces that are due. An errand Bot none is kept
// for may be of another profile of the app, or of records since made
// anew, so it goes only once it has been stopped and undeclared as long
// as an idle workspace is kept. A run at work is left alone, and so is
// what garam or the place does not answer about.
func (s *Service) sweep(ctx context.Context) error {
	s.mu.Lock()
	recent := time.Since(s.swept) < roundEvery
	s.mu.Unlock()
	if recent {
		return nil
	}
	began := time.Now()
	idle, err := s.place.Idle(ctx, began.Add(-keptIdle))
	if err != nil {
		return fmt.Errorf("list the errands' bots: %w", err)
	}
	kept, err := s.repository.Workspaces(ctx)
	if err != nil {
		return err
	}
	var failures []error
	// Bots that are not known say nothing of a workspace.
	var bots []OwnBot
	if len(kept) > 0 {
		bots, _ = s.garam.Bots(ctx)
	}
	for _, w := range kept {
		if s.busy(w.Bot) {
			continue
		}
		due, err := s.due(ctx, w, bots)
		if err == nil && due {
			err = s.remove(ctx, w.Name)
		}
		failures = append(failures, err)
	}
	for _, name := range idle {
		if !slices.ContainsFunc(kept, func(w Workspace) bool { return w.Name == name }) && !s.runs(name) {
			failures = append(failures, s.place.RemoveIdle(ctx, name, began.Add(-keptIdle)))
		}
	}
	if err := errors.Join(failures...); err != nil {
		return fmt.Errorf("remove what is left of errands: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.swept = began
	return nil
}

// due says whether w is to go: at once with its owner's bot, one made
// anew under its name being another, and else some time after its task
// is over or was last worked on.
func (s *Service) due(ctx context.Context, w Workspace, bots []OwnBot) (bool, error) {
	if slices.ContainsFunc(bots, func(b OwnBot) bool { return b.Name == w.BotName && b.GRN != w.Bot && ownerOf(b.GRN) == ownerOf(w.Bot) }) &&
		!slices.ContainsFunc(bots, func(b OwnBot) bool { return b.GRN == w.Bot }) {
		return true, nil
	}
	switch _, err := s.place.Persona(ctx, w.BotName); {
	case errors.Is(err, ErrGone):
		return true, nil
	case err != nil:
		return false, err
	}
	if time.Since(w.LastRun) >= keptIdle {
		return true, nil
	}
	at, err := s.garam.ClosedAt(ctx, w.Errand)
	if errors.Is(err, ErrUnknown) {
		return false, nil
	}
	return err == nil && !at.IsZero() && time.Since(at) >= keptClosed, err
}

// ownerOf is the part of a bot's GRN that names whose it is. Another
// person who signs in here has bots of their own by the same names.
func ownerOf(grn string) string {
	owner, _, _ := strings.Cut(grn, "/")
	return owner
}

// remove deletes the errand Bot name and then its record, which is what
// a removal cut short is tried again from.
func (s *Service) remove(ctx context.Context, name string) error {
	if err := s.place.Remove(ctx, name); err != nil {
		return err
	}
	return s.repository.Forget(ctx, name)
}

// runs says whether the errand Bot name has a run at work.
func (s *Service) runs(name string) bool { return s.at(name) != nil }

// AtWork answers how many errands are at work.
func (s *Service) AtWork() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.live)
}

func (s *Service) at(name string) *run {
	s.mu.Lock()
	defer s.mu.Unlock()
	for r := range maps.Values(s.live) {
		if r.workspace.Name == name {
			return r
		}
	}
	return nil
}

// Removed ends what the deleted bot does, and has all that was its
// errands' removed now.
func (s *Service) Removed(bot string) {
	s.mu.Lock()
	s.swept = time.Time{}
	s.mu.Unlock()
	if r := s.does(bot); r != nil {
		r.orphan()
	}
	s.Touch()
}

// Paused ends what the bot does, which its owner paused. What it wrote
// stays, and it goes on from there once it is started again.
func (s *Service) Paused(bot string) {
	if r := s.does(bot); r != nil {
		r.cut(ReasonPaused)
	}
}

// does is the run at work of the bot by its name on this PC.
func (s *Service) does(bot string) *run {
	s.mu.Lock()
	defer s.mu.Unlock()
	for r := range maps.Values(s.live) {
		if r.bot == bot {
			return r
		}
	}
	return nil
}

// Holds says whether bot is an errand's, whose calls are Call's alone.
func (s *Service) Holds(ctx context.Context, bot string) (bool, error) {
	_, found, err := s.repository.Workspace(ctx, bot)
	return found, err
}

// Call answers the call of the tool name that bot, an errand's, made
// while it worked on task.
func (s *Service) Call(ctx context.Context, bot, task, name string, arguments json.RawMessage) (hubtool.Answer, error) {
	r := s.at(bot)
	if r == nil || task != r.workspace.Message {
		return hubtool.Answer{}, errRunOver
	}
	return r.Call(ctx, name, arguments)
}

// Passage answers the passage of the owner's own words that question
// asks the owner of the bot of the task at page to let it write, and
// false where this PC does not know it.
func (s *Service) Passage(ctx context.Context, org, page, bot, question string) (Passage, bool, error) {
	kept, err := s.repository.Workspaces(ctx)
	if err != nil {
		return Passage{}, false, err
	}
	for _, w := range kept {
		if w.Org != org || w.Page != page || w.Bot != bot {
			continue
		}
		all, err := s.repository.Passages(ctx, w.Name)
		if err != nil {
			return Passage{}, false, err
		}
		for _, p := range all {
			if p.Question != "" && p.Question == question {
				return p, true, nil
			}
		}
	}
	return Passage{}, false, nil
}

// Stopped answers why the errand's last run, run, ended without a word
// of its bot's, empty where this PC does not know it.
func (s *Service) Stopped(ctx context.Context, id string, run int) (Reason, error) {
	kept, err := s.repository.Workspaces(ctx)
	if err != nil {
		return "", err
	}
	for _, w := range kept {
		if w.Errand == id && w.Run == run {
			return w.Why, nil
		}
	}
	return "", nil
}

// Unable answers why the bot can do no errand on this PC now.
func (s *Service) Unable(ctx context.Context, bot string) (Reason, error) {
	reason, err := s.place.Unable(ctx, bot)
	if err != nil {
		return "", err
	}
	if s.begins(bot, reason == ReasonUnanswered) {
		return ReasonChecking, nil
	}
	if reason != "" {
		return reason, nil
	}
	spent, err := s.keys.Spent(ctx, bot)
	if err != nil {
		return "", fmt.Errorf("read what the bot used of its key: %w", err)
	}
	if !spent {
		spent, err = s.spentBefore(ctx, bot)
	}
	if err != nil || !spent {
		return "", err
	}
	return ReasonKeyLimit, nil
}

// spentBefore says whether a run of the bot's errands ended today for a
// limit its owner has not changed since.
func (s *Service) spentBefore(ctx context.Context, bot string) (bool, error) {
	kept, err := s.repository.Workspaces(ctx)
	if err != nil {
		return false, err
	}
	kept = slices.DeleteFunc(kept, func(w Workspace) bool { return w.BotName != bot || w.DayLimits == "" })
	if len(kept) == 0 {
		return false, nil
	}
	limits, err := s.keys.DayLimits(ctx, bot)
	if err != nil {
		return false, fmt.Errorf("read the limits of the bot's keys: %w", err)
	}
	return slices.ContainsFunc(kept, func(w Workspace) bool { return w.spent(limits) }), nil
}

// begins says whether the bot's engine, where it has not answered, was
// asked just now.
func (s *Service) begins(bot string, unanswered bool) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !unanswered {
		delete(s.checking, bot)
		return false
	}
	if s.checking[bot].IsZero() {
		s.checking[bot] = time.Now()
	}
	return time.Since(s.checking[bot]) < checkLimit
}
