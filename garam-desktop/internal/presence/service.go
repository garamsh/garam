package presence

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/lib/errorx"
)

const (
	// every is the shortest time between two reports of changes.
	every = 2 * time.Second
	// kept is how often garam hears that the PC is there.
	kept = 30 * time.Second
	// rosterEvery is how often the bots garam knows of are listed.
	rosterEvery = 30 * time.Second
	// readWait is how long one read of the daemon is waited for.
	readWait = 5 * time.Second
	// retryAfter is how long a report that failed waits.
	retryAfter = 10 * time.Second
	// garamWait is how long one call to garam is waited for: a connection
	// that stalled, as after a sleep, ends here and does not stop the
	// reports.
	garamWait = 10 * time.Second
	// quitWait is how long quitting the app waits for garam.
	quitWait = 3 * time.Second
	// limit is the most bots one report holds.
	limit = 1000
)

// Service tells garam what the bots of this PC are doing.
type Service interface {
	// Run reports until ctx ends, and passes what failed to failed.
	Run(ctx context.Context, failed func(error))
	// Quit says the PC runs no bot any more, and reports nothing after.
	Quit(ctx context.Context) error
	// Again asks garam anew, which a sign-in calls for.
	Again()
}

type service struct {
	daemon Daemon
	roster Roster
	work   Work
	runner Runner
	each   Each
	sleep  place.Sleep
	now    func() time.Time

	again atomic.Bool

	// mu holds one report at a time, and what follows it.
	mu   sync.Mutex
	quit bool
	// unserved says garam answered that it takes no PC's report, so
	// each registered bot is reported by itself, last at presented.
	unserved  bool
	presented time.Time
	// bots is the daemon's last answer, given at answered. heard says
	// it answered at all.
	bots     []place.Bot
	answered time.Time
	heard    bool
	members  []Member
	listed   time.Time
	// told is what garam holds, at revision. all says the next report
	// replaces it.
	told map[string]State
	// denied names the bots garam refused since the roster was listed,
	// which are sent again after it is listed next.
	denied   map[string]bool
	revision int64
	all      bool
	sent     time.Time
	retry    time.Time
	// failure is what the report waiting for retry failed with.
	failure error
	refused string
}

// NewService returns the Service over its parts, which waits by sleep
// and tells the time by now.
func NewService(
	daemon Daemon, roster Roster, work Work, runner Runner, each Each,
	sleep place.Sleep, now func() time.Time,
) Service {
	return &service{
		daemon: daemon, roster: roster, work: work, runner: runner, each: each,
		sleep: sleep, now: now, answered: now(), all: true,
	}
}

func (s *service) Again() { s.again.Store(true) }

func (s *service) Run(ctx context.Context, failed func(error)) {
	last := ""
	for ctx.Err() == nil {
		err := s.round(ctx)
		switch {
		case err == nil:
			last = ""
		// A PC signed out of garam has nothing to be told of, and an
		// outage is told once.
		case ctx.Err() == nil && !errorx.IsKind(err, errorx.KindUnauthenticated) && err.Error() != last:
			last = err.Error()
			failed(err)
		}
		if s.sleep(ctx, every) != nil {
			return
		}
	}
}

// round reads the bots and reports what changed, or that the PC is
// still there.
func (s *service) round(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.again.Swap(false) {
		s.unserved = false
		s.all, s.listed, s.retry = true, time.Time{}, time.Time{}
	}
	now := s.now()
	if s.quit {
		return nil
	}
	if s.unserved {
		return s.present(ctx, now)
	}
	if now.Before(s.retry) {
		return s.failure
	}

	readCtx, cancel := context.WithTimeout(ctx, readWait)
	defer cancel()
	bots, err := s.daemon.Bots(readCtx)
	if err == nil {
		s.bots, s.answered, s.heard = bots, now, true
	}
	silent := now.Sub(s.answered) >= Silence
	// Before the daemon's first answer nothing is known of a bot.
	if !s.heard && !silent {
		return nil
	}

	var failed []error
	if s.listed.IsZero() || now.Sub(s.listed) >= rosterEvery {
		listCtx, cancel := context.WithTimeout(ctx, garamWait)
		defer cancel()
		members, err := s.roster.Members(listCtx)
		if err == nil || members != nil {
			s.members, s.listed, s.denied = members, now, nil
		}
		failed = append(failed, err)
	}
	states, err := s.states(ctx, silent)
	failed = append(failed, err, s.send(ctx, states, now))
	return errors.Join(failed...)
}

// states is what each bot garam knows of is, by its GRN.
func (s *service) states(ctx context.Context, silent bool) (map[string]State, error) {
	named := make(map[string]place.Bot, len(s.bots))
	for _, b := range s.bots {
		named[b.Name] = b
	}
	states := make(map[string]State, len(s.members))
	var failed []error
	for _, m := range s.members {
		bot, here := named[m.Name]
		// garam lists a personal bot of the person's other PCs too, and
		// a bot garam applied reports for itself.
		if !m.Registered && (!here || bot.Garam != nil) {
			continue
		}
		facts := Facts{Silent: silent, Off: m.Off}
		if here && !silent && bot.Activity.Current != nil {
			task, err := s.work.InHand(ctx, m.Name)
			if err != nil {
				failed = append(failed, fmt.Errorf("read the task of %q: %w", m.Name, err))
				task = Task{Owners: true}
			}
			facts.Waiting, facts.Elsewhere = task.Waiting, m.Registered && task.Owners
		}
		if here {
			states[m.GRN] = StateOf(bot, facts)
		} else {
			states[m.GRN] = Offline
		}
	}
	return states, errors.Join(failed...)
}

// send reports states: all of them where garam's own may differ, else
// what changed, else that the PC is there once kept has passed.
func (s *service) send(ctx context.Context, states map[string]State, now time.Time) error {
	var changes []Entry
	for grn, state := range states {
		if told, ok := s.told[grn]; s.all || !s.denied[grn] && (!ok || told != state) {
			changes = append(changes, Entry{GRN: grn, State: state})
		}
	}
	if !s.all {
		for grn, told := range s.told {
			if _, ok := states[grn]; !ok && told != Offline {
				changes = append(changes, Entry{GRN: grn, State: Offline})
			}
		}
	}
	if !s.all && len(changes) == 0 && now.Sub(s.sent) < kept {
		return nil
	}
	slices.SortFunc(changes, func(a, b Entry) int { return strings.Compare(a.GRN, b.GRN) })

	var refused []string
	for first := true; first || len(changes) > 0; first = false {
		n := min(len(changes), limit)
		report := Report{Revision: s.revision, All: first && s.all, Changes: changes[:n]}
		if report.All || n > 0 {
			report.Revision++
		}
		changes = changes[n:]
		answer, err := s.report(ctx, report)
		if errors.Is(err, ErrUnserved) {
			s.unserved = true
			return s.present(ctx, now)
		}
		if err != nil {
			// garam may have kept it, and keeps no second report of one
			// revision: all is sent anew.
			s.all, s.retry, s.failure = true, now.Add(retryAfter), err
			return err
		}
		s.sent = now
		refused = append(refused, answer.Refused...)
		if answer.Revision != report.Revision {
			s.all, s.revision = true, answer.Revision
			return nil
		}
		s.revision = report.Revision
	}
	s.told, s.all = states, false
	// What garam refused it holds nothing of.
	for _, grn := range refused {
		delete(s.told, grn)
		if s.denied == nil {
			s.denied = map[string]bool{}
		}
		s.denied[grn] = true
	}
	return s.refusal(refused)
}

// report gives garam one report.
func (s *service) report(ctx context.Context, r Report) (Answer, error) {
	ctx, cancel := context.WithTimeout(ctx, garamWait)
	defer cancel()
	return s.runner.ReportRunner(ctx, r)
}

// present reports each registered bot by itself, to a garam that takes
// no PC's report: at once, and then as often as the PC's report is sent.
func (s *service) present(ctx context.Context, now time.Time) error {
	if !s.presented.IsZero() && now.Sub(s.presented) < kept {
		return nil
	}
	s.presented = now
	ctx, cancel := context.WithTimeout(ctx, garamWait)
	defer cancel()
	return s.each.Present(ctx)
}

// refusal is an error the first time garam refuses these bots.
func (s *service) refusal(refused []string) error {
	// A report that names no bot refuses none.
	if len(refused) == 0 {
		return nil
	}
	slices.Sort(refused)
	all := strings.Join(refused, ", ")
	if all == s.refused {
		return nil
	}
	s.refused = all
	return errorx.New(errorx.KindPermissionDenied, "garam keeps no state of "+all)
}

func (s *service) Quit(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.quit {
		return nil
	}
	s.quit = true
	if s.unserved || s.sent.IsZero() {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, quitWait)
	defer cancel()
	_, err := s.runner.ReportRunner(ctx, Report{Revision: s.revision + 1, All: true})
	if errorx.IsKind(err, errorx.KindUnauthenticated) {
		return nil
	}
	return err
}
