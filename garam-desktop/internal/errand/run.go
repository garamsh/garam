package errand

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"
)

// run is one run of an errand on this PC.
type run struct {
	service *Service
	errand  Errand
	number  int
	cowork  Cowork
	// bot is the owner's bot by its name on this PC, and persona what
	// the owner wrote of it, with its texts as copies are compared.
	bot          string
	persona      Persona
	sources      []source
	plain        []plain
	conversation int
	fresh        bool
	// workspace is set once, under the service's lock.
	workspace Workspace

	// calls holds one call of the bot's at a time, so that none is done
	// beside the one that ends the run. It guards letRead, which says
	// that the owner's last answer was read.
	calls   sync.Mutex
	letRead bool
	// settled is closed once the run ended by a word of the bot's or of
	// garam's.
	once    sync.Once
	settled chan struct{}
	// stopped is closed once the bot's owner ended the run, for why, or
	// deleted the bot, which orphaned says, or the run failed. why is
	// written before that. The service's lock guards orphaned.
	stop     sync.Once
	stopped  chan struct{}
	why      Reason
	orphaned bool
}

func (r *run) settle() { r.once.Do(func() { close(r.settled) }) }

func (r *run) isSettled() bool {
	select {
	case <-r.settled:
		return true
	default:
		return false
	}
}

// cut has the run end now, for why.
func (r *run) cut(why Reason) {
	r.stop.Do(func() {
		r.why = why
		close(r.stopped)
	})
}

func (r *run) isCut() bool {
	select {
	case <-r.stopped:
		return true
	default:
		return false
	}
}

// orphan is cut for a bot that was deleted, whose workspaces go once the
// run is over.
func (r *run) orphan() {
	r.service.mu.Lock()
	r.orphaned = true
	r.service.mu.Unlock()
	r.cut("")
}

// waits is a Bot that cannot go on, for the reason it is.
type waits Reason

func (w waits) Error() string { return "the errand's bot cannot go on: " + string(w) }

// errFailed is a run whose bot ended its turn with nothing finished,
// asked, put off or given back.
var errFailed = errors.New("the bot ended its turn with the task as it was")

// work does the run to its end. One that failed is told to garam until
// it answers, and one the app quits in is told when the app next runs.
func (r *run) work(ctx context.Context) {
	defer r.service.left(r)
	// The workspace is opened before all that may be cut, so that why the
	// run ended is kept beside it.
	err := r.open(ctx)
	if err == nil {
		err = r.whileWanted(ctx)
	}
	r.settleBot(ctx)
	// A call that is being answered may be the bot's word that ends the
	// run.
	r.calls.Lock()
	over := r.isSettled()
	if err != nil && ctx.Err() == nil {
		r.settle()
	}
	r.calls.Unlock()
	if err == nil || ctx.Err() != nil || over {
		return
	}
	why := WhyFailed
	if r.isCut() {
		why = WhyCutOff
	} else {
		r.cut(r.reason(ctx, err))
	}
	// The task is named by its ID: a title and an answer are others'.
	slog.WarnContext(ctx, "an errand's run ended", "errand", r.errand.ID, "run", r.number, "why", why, "reason", r.why, "error", err)
	r.keepWhy(ctx)
	for {
		if err := r.service.garam.End(ctx, r.errand.ID, r.number, why); err == nil || answered(err) {
			return
		}
		if pause(ctx, retryAfter) != nil {
			return
		}
	}
}

// errCut is a run its bot's owner ended.
var errCut = errors.New("the bot's owner paused or deleted it")

// whileWanted does the run until its end or a cut.
func (r *run) whileWanted(ctx context.Context) error {
	ctx, end := context.WithCancelCause(ctx)
	defer end(nil)
	go func() {
		select {
		case <-r.stopped:
			end(errCut)
		case <-ctx.Done():
		}
	}()
	err := r.do(ctx)
	if err != nil && context.Cause(ctx) == errCut {
		return errCut
	}
	return err
}

// reason is why the run failed with err, as far as its owner can do
// something about it.
func (r *run) reason(ctx context.Context, err error) Reason {
	var held waits
	if errors.As(err, &held) {
		return Reason(held)
	}
	spent, err := r.service.keys.Spent(ctx, r.bot)
	if err != nil {
		slog.WarnContext(ctx, "what an errand's bot used of its key was not read", "error", err)
	}
	if spent {
		return ReasonKeyLimit
	}
	return ""
}

// keepWhy keeps why the run ended, for the owner to read.
func (r *run) keepWhy(ctx context.Context) {
	if r.workspace.Name == "" || r.why == "" {
		return
	}
	w, found, err := r.service.repository.Workspace(ctx, r.workspace.Name)
	if err == nil && found {
		w.Why, w.Stopped = r.why, time.Now().UTC()
		if r.why == ReasonKeyLimit {
			w.DayLimits, err = r.service.keys.DayLimits(ctx, r.bot)
		}
	}
	if err == nil && found {
		err = r.service.repository.Keep(ctx, w)
	}
	if err != nil {
		slog.WarnContext(ctx, "why an errand's run ended was not kept", "errand", r.errand.ID, "run", r.number, "error", err)
	}
}

// pause waits for d, or until ctx ends.
func pause(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// settleBot stops the run's Bot and takes its message, though the app
// is quitting. What fails here is done when the app next starts.
func (r *run) settleBot(ctx context.Context) {
	if r.workspace.Name == "" {
		return
	}
	limit := settleLimit
	if ctx.Err() != nil {
		limit = quitLimit
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), limit)
	defer cancel()
	if _, err := r.service.settle(ctx, r.workspace); err != nil {
		slog.WarnContext(ctx, "an errand's bot was not stopped", "error", err)
	}
}

// do starts the run's Bot and stays with it until its turn ends.
func (r *run) do(ctx context.Context) error {
	s := r.service
	// A pause between the look at the bot and the run's being known here
	// was told to nobody.
	switch reason, err := s.place.Unable(ctx, r.bot); {
	case errors.Is(err, ErrGone):
		r.orphan()
		return errCut
	case err != nil:
		return fmt.Errorf("read whether the bot is paused: %w", err)
	case reason == ReasonPaused:
		r.cut(ReasonPaused)
		return errCut
	}
	// The Bot is declared after its key is known: one the place knows of
	// no key for would run on the owner's login.
	if err := s.keys.Follow(ctx); err != nil {
		return fmt.Errorf("give the errand's bot its key: %w", err)
	}
	if err := s.place.Declare(ctx, r.workspace.Name, r.bot, r.persona, Tools()); err != nil {
		return fmt.Errorf("make the errand's bot: %w", err)
	}
	if err := s.place.Give(ctx, r.workspace.Name, r.workspace.Message, start(r.workspace.Page)); err != nil {
		return fmt.Errorf("start the errand's bot: %w", err)
	}
	return r.follow(ctx)
}

// open keeps the workspace the run works in: the one of the task and
// the bot where the conversation goes on, and a new one else. The one
// before goes first, with all its bot knew.
func (r *run) open(ctx context.Context) error {
	s := r.service
	kept, err := s.repository.Workspaces(ctx)
	if err != nil {
		return err
	}
	w := Workspace{
		Name: s.name(), Org: r.errand.Org, Page: r.errand.Page, Bot: r.errand.Bot, Conversation: r.conversation,
		// A new Bot holds nothing from before. All that comes into it is
		// garam's answers, which garam marks itself, and the owner's words.
		Clean: true,
	}
	for _, was := range kept {
		if was.Org != w.Org || was.Page != w.Page || was.Bot != w.Bot {
			continue
		}
		if !r.fresh && was.Conversation == r.conversation {
			// What a run before left the Bot is taken first, or gone on
			// with: a Bot takes every message it holds.
			if was, err = s.settle(ctx, was); err != nil {
				return err
			}
			w.Name, w.Message, w.Clean = was.Name, was.Message, was.Clean
			continue
		}
		if err := s.remove(ctx, was.Name); err != nil {
			return fmt.Errorf("remove the conversation before: %w", err)
		}
	}
	w.BotName, w.Errand, w.Run, w.LastRun = r.bot, r.errand.ID, r.number, time.Now().UTC()
	if w.Message == "" {
		w.Message = "errand-" + drawn()
	}
	if err := s.repository.Keep(ctx, w); err != nil {
		return err
	}
	s.mu.Lock()
	r.workspace = w
	s.mu.Unlock()
	return nil
}

// drawn is a random name part.
func drawn() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// NewName draws the name of an errand Bot, which says nothing of what
// it is for.
func NewName() string { return "errand-" + drawn() }

// follow says to garam that the run goes on and reads its Bot until the
// Bot's turn ends. A run that settled is given endLimit to end it.
func (r *run) follow(ctx context.Context) error {
	keep, read := time.NewTicker(keepEvery), time.NewTicker(readEvery)
	defer keep.Stop()
	defer read.Stop()
	began := time.Now()
	heard, able := began, began
	var stopped time.Time
	settled := r.settled
	var end <-chan time.Time
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-settled:
			settled = nil
			end = time.After(endLimit)
		case <-end:
			return nil
		case <-keep.C:
			if r.isSettled() {
				continue
			}
			// A garam that does not answer is asked again: it ends a run it
			// hears nothing of, and says so then.
			switch err := r.cowork.Keep(ctx); {
			case errors.Is(err, ErrOver):
				r.settle()
				return nil
			case err != nil && ctx.Err() == nil:
				slog.WarnContext(ctx, "garam was not told that an errand goes on",
					"errand", r.errand.ID, "run", r.number, "error", err)
			}
		case <-read.C:
			p, err := r.service.place.Read(ctx, r.workspace.Name, r.workspace.Message)
			switch {
			case errors.Is(err, ErrGone):
				return err
			case err != nil:
				if time.Since(heard) >= silentLimit {
					return err
				}
				continue
			case p.Ended && r.isSettled():
				return nil
			case p.Ended:
				return errFailed
			}
			heard = time.Now()
			if p.Waits == "" {
				able = heard
			}
			if heard.Sub(able) >= waitLimit {
				return waits(p.Waits)
			}
			if !p.Started && heard.Sub(began) >= startLimit {
				return errors.New("the errand's bot could not begin")
			}
			switch now, err := r.service.place.Paused(ctx, r.bot); {
			case errors.Is(err, ErrGone):
				r.orphan()
			case err != nil:
			case !now:
				stopped = time.Time{}
			case stopped.IsZero():
				stopped = heard
			case heard.Sub(stopped) >= pausedLimit:
				r.cut(ReasonPaused)
			}
		}
	}
}
