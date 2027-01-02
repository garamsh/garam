package botrun

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/lib/errorx"
)

const (
	// renewEvery is how often a run is renewed. garam takes one for cut
	// off that it heard nothing of for two minutes, and asks for a
	// renewal a minute.
	renewEvery = 40 * time.Second
	// askAgain is how long garam is not asked of a bot's runs after it
	// could not be.
	askAgain = 15 * time.Second
	// askWithin is the longest one question to garam takes.
	askWithin = 10 * time.Second
	// turnWithin is how long a run of given work has no turn before it is
	// ended. garam hears nothing of it so long.
	turnWithin = renewEvery
	// beginWithin is how long a turn that is to begin waits for garam's
	// answer with the turns of every other bot behind it. One that came to
	// nothing by then is waited for without them.
	beginWithin = time.Second
)

type service struct {
	repository    Repository
	platform      Platform
	registrations Registrations
	turns         Turns
	now           func() time.Time

	// asking holds a lane's runs while garam is asked of them: a lane to
	// its *sync.Mutex. Nothing of Turns is called under it, since a
	// turn being given waits for it with its bot's delivery held.
	asking sync.Map
	// failed holds why garam could not be asked of a bot's runs, until it
	// could: a bot's id to its failure.
	failed sync.Map
	// beginnings holds the turn garam was asked to begin: a lane to its
	// *beginning.
	beginnings sync.Map
	// apart holds the runs this PC began apart since it started: a run's
	// Turn to its Ending, empty while what is done in it is not.
	apart sync.Map
}

// beginning is garam being asked to begin a turn. err is set once done
// is closed.
type beginning struct {
	turn string
	done chan struct{}
	err  error
}

type failure struct {
	at  time.Time
	err error
}

var _ Service = (*service)(nil)

// NewService returns the Service over its parts, which tells the time by
// now.
func NewService(repository Repository, platform Platform, registrations Registrations, turns Turns, now func() time.Time) Service {
	return &service{repository: repository, platform: platform, registrations: registrations, turns: turns, now: now}
}

// ReadTurns implements Service.
func (s *service) ReadTurns(wrap func(Turns) Turns) { s.turns = wrap(s.turns) }

// Leave implements Service.
func (s *service) Leave(ctx context.Context, bot, turn string) error {
	return s.repository.Leave(ctx, bot, turn)
}

// SplitOf implements Service.
func (s *service) SplitOf(ctx context.Context, bot, turn string) (string, error) {
	r, kept, err := s.repository.Of(ctx, bot, turn)
	switch {
	case err != nil || !kept:
		return "", err
	case r.SplitFrom != "":
		return r.SplitFrom, nil
	case r.given():
		return r.ID, nil
	}
	return "", nil
}

// lane names the turns of which a bot is at one at a time: the side
// Bot's, and else the bot's own.
func lane(bot, side string) string { return cmp.Or(side, bot) }

func (s *service) hold(lane string) (release func()) {
	held, _ := s.asking.LoadOrStore(lane, &sync.Mutex{})
	mu := held.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

// waits says err is garam not to be asked now, so that the same may be
// asked again later.
func waits(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return true
	}
	return slices.ContainsFunc([]errorx.Kind{
		errorx.KindUnavailable, errorx.KindUnauthenticated, errorx.KindResourceExhausted, errorx.KindAborted,
	}, func(k errorx.Kind) bool { return errorx.IsKind(err, k) })
}

// resting answers why garam could not be asked of bot's runs a moment
// ago, and nil where it may be asked now.
func (s *service) resting(bot string) error {
	f, ok := s.failed.Load(bot)
	if !ok || s.now().Sub(f.(failure).at) >= askAgain {
		return nil
	}
	return f.(failure).err
}

// asked keeps whether garam could be asked of bot's runs, and is err.
func (s *service) asked(bot string, err error) error {
	if err != nil && waits(err) {
		s.failed.Store(bot, failure{at: s.now(), err: err})
	} else {
		s.failed.Delete(bot)
	}
	return err
}

// Begin implements message.Runs. garam is asked aside, so that one slow
// to answer holds up no other bot's turn, and the next call for the turn
// hears what it said.
func (s *service) Begin(ctx context.Context, bot, turn string, start message.RunStart) error {
	late := time.NewTimer(beginWithin)
	defer late.Stop()
	for {
		b := &beginning{turn: turn, done: make(chan struct{})}
		asked, before := s.beginnings.LoadOrStore(lane(bot, start.Lane), b)
		if before {
			b = asked.(*beginning)
		} else {
			go func(ctx context.Context) {
				defer close(b.done)
				b.err = s.beginTurn(ctx, bot, turn, start)
			}(context.WithoutCancel(ctx))
		}
		select {
		case <-b.done:
			s.beginnings.CompareAndDelete(lane(bot, start.Lane), b)
		case <-late.C:
			return message.ErrRunAsked
		case <-ctx.Done():
			return message.ErrRunAsked
		}
		// What an earlier call left is heard where it is the turn's refusal.
		// A run it began may have changed since, and is asked of anew.
		if !before || b.turn == turn && b.err != nil {
			return b.err
		}
	}
}

// beginTurn is Begin until garam answered.
func (s *service) beginTurn(ctx context.Context, bot, turn string, start message.RunStart) error {
	acting, err := s.registrations.Acting(ctx, bot)
	if errors.Is(err, registeredbot.ErrNotRegistered) {
		if start.Given || start.SplitFrom != "" {
			return message.ErrRunStopped
		}
		return nil
	}
	if err != nil {
		return err
	}
	defer s.hold(lane(bot, start.Lane))()
	r, kept, err := s.repository.Of(ctx, bot, turn)
	if err != nil {
		return err
	}
	if !kept && start.Given {
		// garam heard nothing of it for too long.
		return message.ErrRunStopped
	}
	if kept && r.Leaving && !r.Stopping {
		// The turn was taken back since, and begins anew.
		if err := s.end(ctx, r, EndedStopped); err != nil {
			return began(err)
		}
		kept = false
	}
	if kept && r.ID != "" {
		// An earlier pass began it and could not give the turn.
		if r.Stopping {
			return message.ErrRunStopped
		}
		// It took outside words since, which garam is told of first.
		if start.Outside && !r.Outside {
			stop, err := s.renew(ctx, r, true)
			if err != nil {
				return began(err)
			}
			if stop {
				return message.ErrRunStopped
			}
		}
		// One of given work began before its turn was there, and another
		// turn may have come between.
		if r.given() {
			return began(s.endOthers(ctx, bot, r.Lane, turn))
		}
		return nil
	}
	if err := s.resting(bot); err != nil {
		return began(err)
	}
	// What the bot answered in its last turn goes out under that one's
	// run, so its run ends before another begins.
	if err := s.endOthers(ctx, bot, start.Lane, turn); err != nil {
		return began(err)
	}
	if !kept {
		r = Run{
			Turn: turn, Bot: bot, Lane: start.Lane, Organization: acting.Organization, Slug: acting.Slug, Request: uuid.NewString(),
			ByPerson: start.ByPerson, Outside: start.Outside, SplitFrom: start.SplitFrom,
		}
		if err := s.repository.Keep(ctx, r); err != nil {
			return err
		}
	}
	r, err = s.start(ctx, r)
	switch {
	case errors.Is(err, ErrUnsupported):
		// What is split from given work is not done without garam's word.
		if r.SplitFrom != "" {
			return errors.Join(message.ErrRunRefused, s.repository.Drop(ctx, turn))
		}
		return s.repository.Drop(ctx, turn)
	case err != nil && !waits(err) && !errorx.IsKind(err, errorx.KindInternal):
		return errors.Join(began(err), s.repository.Drop(ctx, turn))
	case err != nil:
		return began(err)
	case r.Stopping:
		return message.ErrRunStopped
	}
	return nil
}

// began is err as a turn that does not start is told of it.
func began(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrOver):
		return fmt.Errorf("%w: %w", message.ErrRunStopped, err)
	case errorx.IsKind(err, errorx.KindUnauthenticated):
		return fmt.Errorf("%w: %w", message.ErrRunSignedOut, err)
	case waits(err):
		return fmt.Errorf("%w: %w", message.ErrRunWaits, err)
	case errorx.IsKind(err, errorx.KindInternal):
		// Of this PC's own records.
		return err
	}
	return fmt.Errorf("%w: %w", message.ErrRunRefused, err)
}

// begin asks garam for r, which is kept, and keeps what it answers. The
// caller holds the bot.
func (s *service) begin(ctx context.Context, r Run) (Run, error) {
	r, _, err := s.beginHeld(ctx, r)
	return r, err
}

// beginHeld is begin with the whole of garam's answer.
func (s *service) beginHeld(ctx context.Context, r Run) (Run, Held, error) {
	ctx, cancel := context.WithTimeout(ctx, askWithin)
	defer cancel()
	held, err := s.platform.BeginRun(ctx, r)
	if _, limited := errors.AsType[*LimitError](err); limited {
		// It is of given work alone: the bot's other turns are asked for.
		return r, held, err
	}
	if err = s.asked(r.Bot, err); err != nil {
		return r, held, err
	}
	r.ID, r.Stopping, r.Renewed = held.ID, held.Stop, s.now()
	if err := s.repository.Keep(context.WithoutCancel(ctx), r); err != nil {
		return r, held, err
	}
	if !r.knows(held.Kind) {
		return r, held, errors.Join(errorx.New(errorx.KindUnknown, "garam began a run of a kind this PC does not know"),
			s.platform.EndRun(ctx, r, EndedNotBegun))
	}
	return r, held, nil
}

// BeginGiven implements Service.
func (s *service) BeginGiven(ctx context.Context, bot string, rows []string, outside bool) (string, Held, error) {
	acting, err := s.registrations.Acting(ctx, bot)
	if err != nil {
		return "", Held{}, err
	}
	defer s.hold(bot)()
	if err := s.resting(bot); err != nil {
		return "", Held{}, err
	}
	// What the bot answered last goes out under the run of that turn.
	if err := s.endOthers(ctx, bot, "", ""); err != nil {
		return "", Held{}, err
	}
	r, unanswered, err := s.unanswered(ctx, bot)
	if err != nil {
		return "", Held{}, err
	}
	if !unanswered {
		r = Run{
			Turn: uuid.NewString(), Bot: bot, Organization: acting.Organization, Slug: acting.Slug,
			Request: uuid.NewString(), Rows: rows, Outside: outside, Renewed: s.now(),
		}
		if err := s.repository.Keep(ctx, r); err != nil {
			return "", Held{}, err
		}
	}
	r, held, err := s.beginHeld(ctx, r)
	_, limited := errors.AsType[*LimitError](err)
	switch {
	case err != nil && !limited && (waits(err) || errorx.IsKind(err, errorx.KindInternal)):
		return "", Held{}, err
	case err != nil:
		// Bare where the run is forgotten: who asked reads the error's
		// kind, which a joined one does not show.
		if dropped := s.drop(ctx, r); dropped != nil {
			return "", Held{}, errors.Join(err, dropped)
		}
		return "", Held{}, err
	case held.Stop:
		// It was asked for before, and is over or is to stop.
		return "", Held{}, errors.Join(ErrOver, s.end(ctx, r, EndedNotBegun))
	}
	if held.Rows == nil {
		held.Rows = r.Rows
	}
	held.Outside = held.Outside || r.Outside
	return r.Turn, held, nil
}

// unanswered is the run of given work that garam was asked to begin for
// bot and answered nothing of.
func (s *service) unanswered(ctx context.Context, bot string) (Run, bool, error) {
	open, err := s.repository.Open(ctx)
	if err != nil {
		return Run{}, false, err
	}
	i := slices.IndexFunc(open, func(r Run) bool { return r.Bot == bot && r.given() && r.ID == "" && r.After == "" })
	if i < 0 {
		return Run{}, false, nil
	}
	return open[i], true, nil
}

// EndGiven implements Service.
func (s *service) EndGiven(ctx context.Context, bot, turn string, how Ending) error {
	defer s.hold(bot)()
	r, kept, err := s.repository.Of(ctx, bot, turn)
	if err != nil || !kept {
		return err
	}
	return s.end(ctx, r, how)
}

// start is begin of a request that may have been sent before and not
// heard of. Where garam cut that run off, nothing was done in it and
// another follows it. Where somebody stopped it, garam lets none follow.
// The caller holds the bot.
func (s *service) start(ctx context.Context, r Run) (Run, error) {
	r, err := s.begin(ctx, r)
	if err != nil || !r.Stopping {
		return r, err
	}
	return s.follow(ctx, r, r.ID)
}

// follow begins another run for the turn of r, which stands at garam no
// more: one that goes on in place of the run after, or of none where
// that is empty. The caller holds the bot.
func (s *service) follow(ctx context.Context, r Run, after string) (Run, error) {
	s.platform.ForgetRun(r)
	next := r
	if r.SplitFrom != "" {
		after = ""
	}
	next.Request, next.After, next.ID, next.Stopping, next.Renewed = uuid.NewString(), after, "", false, time.Time{}
	if err := s.repository.Keep(ctx, next); err != nil {
		return r, err
	}
	return s.begin(ctx, next)
}

// Outside implements message.Runs.
func (s *service) Outside(ctx context.Context, bot, turn string) error {
	stop, err := s.outside(ctx, bot, turn)
	if stop {
		return errors.Join(message.ErrRunStopped, err, s.stop(ctx, turn))
	}
	return err
}

func (s *service) outside(ctx context.Context, bot, turn string) (stop bool, err error) {
	release, r, kept, err := s.holdOf(ctx, bot, turn)
	defer release()
	if err != nil || !kept {
		return false, err
	}
	if r.ID == "" {
		return false, message.ErrRunWaits
	}
	if r.Outside {
		return false, nil
	}
	return s.renew(ctx, r, true)
}

// holdOf holds the lane of the run of bot's turn and reads the run under
// it. Of a turn with no run kept it holds the bot's own lane.
func (s *service) holdOf(ctx context.Context, bot, turn string) (release func(), r Run, kept bool, err error) {
	r, _, err = s.repository.Of(ctx, bot, turn)
	if err != nil {
		return func() {}, r, false, err
	}
	release = s.hold(lane(bot, r.Lane))
	r, kept, err = s.repository.Of(ctx, bot, turn)
	return release, r, kept, err
}

// renew tells garam that r goes on, with outside words in it where
// outside is set, and answers whether it is to stop. A run that garam
// ended though it was not told to is followed by another. The caller
// holds the bot.
func (s *service) renew(ctx context.Context, r Run, outside bool) (stop bool, err error) {
	askCtx, cancel := context.WithTimeout(ctx, askWithin)
	defer cancel()
	stop, err = s.platform.RenewRun(askCtx, r, outside)
	err = s.asked(r.Bot, err)
	r.Outside = r.Outside || outside
	switch {
	case err == nil:
		r.Stopping, r.Renewed = r.Stopping || stop, s.now()
		return r.Stopping, s.repository.Keep(ctx, r)
	case errors.Is(err, ErrUnsupported):
		return false, s.drop(ctx, r)
	case waits(err):
		return false, err
	case r.Stopping:
		return true, nil
	case errors.Is(err, ErrOver), errors.Is(err, ErrUnknown):
		after := r.ID
		if errors.Is(err, ErrUnknown) {
			// Another session had it, as where the person signed in anew.
			after = ""
		}
		if after == "" && r.given() {
			// What began it is garam's to answer for that session.
			return true, s.refused(ctx, r)
		}
		next, err := s.follow(ctx, r, after)
		if err == nil {
			return next.Stopping, nil
		}
		if waits(err) {
			return false, err
		}
		return true, errors.Join(err, s.refused(ctx, next))
	}
	return true, errors.Join(err, s.refused(ctx, r))
}

// refused keeps that the turn of r may not go on.
func (s *service) refused(ctx context.Context, r Run) error {
	r.Stopping, r.Renewed = true, s.now()
	return s.repository.Keep(ctx, r)
}

func (s *service) drop(ctx context.Context, r Run) error {
	s.platform.ForgetRun(r)
	if err := s.repository.Drop(ctx, r.Turn); err != nil {
		return err
	}
	s.apart.Delete(r.Turn)
	return nil
}

// stop stops the turn. One that ended meanwhile needs none.
func (s *service) stop(ctx context.Context, turn string) error {
	err := s.turns.StopWork(ctx, turn)
	if errors.Is(err, message.ErrEnded) || errors.Is(err, message.ErrUnknown) {
		return nil
	}
	return err
}

// In implements Service.
func (s *service) In(ctx context.Context, bot, turn string) (context.Context, error) {
	r, _, err := s.repository.Of(ctx, bot, turn)
	return WithID(ctx, r.ID), err
}

// InHand implements Service.
func (s *service) InHand(ctx context.Context, bot string) (context.Context, error) {
	all, err := s.repository.Open(ctx)
	if err != nil {
		return ctx, err
	}
	// The last one: an earlier one of the bot's only waits for its end to
	// be told.
	for _, r := range slices.Backward(all) {
		if r.Bot == bot && r.Lane == "" && r.ID != "" && !r.Apart {
			return WithID(ctx, r.ID), nil
		}
	}
	return ctx, nil
}

// Apart implements Service.
func (s *service) Apart(ctx context.Context, bot string, outside bool, f func(ctx context.Context) error) error {
	acting, err := s.registrations.Acting(ctx, bot)
	if errors.Is(err, registeredbot.ErrNotRegistered) {
		return f(ctx)
	}
	if err != nil {
		return err
	}
	r, err := s.beginApart(ctx, Run{
		Turn: "apart-" + uuid.NewString(), Apart: true, Bot: bot, Organization: acting.Organization, Slug: acting.Slug,
		Request: uuid.NewString(), Outside: outside,
	})
	switch {
	case errors.Is(err, ErrUnsupported):
		return f(ctx)
	case errorx.IsKind(err, errorx.KindUnauthenticated):
		return errorx.Wrap(errors.Join(ErrApart, err), "begin a run", errorx.KindUnauthenticated)
	case err != nil:
		return errorx.Wrap(errors.Join(ErrApart, err), "begin a run", errorx.KindUnavailable)
	}
	// Pass tells garam of the end, which nobody waits for.
	how := EndedFailed
	defer func() { s.apart.Store(r.Turn, how) }()
	if err := f(WithID(ctx, r.ID)); err != nil {
		return err
	}
	how = EndedDone
	return nil
}

func (s *service) beginApart(ctx context.Context, r Run) (Run, error) {
	defer s.hold(r.Bot)()
	s.apart.Store(r.Turn, Ending(""))
	err := s.repository.Keep(ctx, r)
	if err == nil {
		r, err = s.begin(ctx, r)
	}
	if err == nil && r.Stopping {
		err = ErrOver
	}
	if err != nil {
		// One that garam began all the same it cuts off.
		if kept := s.drop(context.WithoutCancel(ctx), r); kept != nil {
			return r, errors.Join(err, kept)
		}
		return r, err
	}
	return r, nil
}

// stepApart is step of a run apart. Where garam ended one that is not
// done, what is asked under it is refused. The caller holds the bot.
func (s *service) stepApart(ctx context.Context, r Run) error {
	how, here := s.apart.Load(r.Turn)
	switch {
	case s.resting(r.Bot) != nil:
		return nil
	case !here:
		// The app closed in it.
		return s.end(ctx, r, EndedStopped)
	case how != Ending(""):
		return s.end(ctx, r, how.(Ending))
	case s.now().Sub(r.Renewed) < renewEvery:
		return nil
	}
	askCtx, cancel := context.WithTimeout(ctx, askWithin)
	defer cancel()
	_, err := s.platform.RenewRun(askCtx, r, false)
	if err = s.asked(r.Bot, err); err != nil && waits(err) {
		return err
	}
	r.Renewed = s.now()
	return s.repository.Keep(ctx, r)
}

// Pass implements Service.
func (s *service) Pass(ctx context.Context) error {
	open, err := s.repository.Open(ctx)
	if err != nil {
		return err
	}
	var failed error
	for _, r := range open {
		stop, err := s.step(ctx, r.Bot, r.Turn)
		if stop {
			err = errors.Join(err, s.stop(ctx, r.Turn))
		}
		if err != nil && !waits(err) {
			failed = errors.Join(failed, fmt.Errorf("the run of %s in %s: %w", r.Bot, r.Organization, err))
		}
	}
	return failed
}

// step ends the run of bot's turn where the turn ended, and renews it
// where that is due. It answers whether the turn is to stop.
func (s *service) step(ctx context.Context, bot, turn string) (stop bool, err error) {
	release, r, kept, err := s.holdOf(ctx, bot, turn)
	defer release()
	if err != nil || !kept {
		return false, err
	}
	if r.Apart {
		return false, s.stepApart(ctx, r)
	}
	if r.Leaving && !r.Stopping {
		if s.resting(bot) != nil {
			return false, nil
		}
		return false, s.end(ctx, r, EndedStopped)
	}
	state, how, err := s.stands(ctx, r)
	if err != nil {
		return false, err
	}
	switch {
	case s.resting(bot) != nil:
		return false, nil
	case how == EndedNotBegun && r.given() && r.ID == "":
		return false, s.settle(ctx, r)
	case how != "":
		return false, s.end(ctx, r, how)
	case r.ID == "" && (state == message.WorkWaiting || state == ""):
		// The next try to give the turn, or to begin the given work, begins
		// it.
		return false, nil
	case s.now().Sub(r.Renewed) < renewEvery:
		return false, nil
	case r.ID != "":
		return s.renew(ctx, r, false)
	case r.Stopping:
		return true, s.refused(ctx, r)
	}
	next, err := s.start(ctx, r)
	if err != nil && !waits(err) {
		return true, errors.Join(err, s.refused(ctx, next))
	}
	return next.Stopping, err
}

// settle ends r, of given work with no turn, which garam may have begun
// without this PC having heard. The caller holds the bot.
func (s *service) settle(ctx context.Context, r Run) error {
	r, err := s.begin(ctx, r)
	_, limited := errors.AsType[*LimitError](err)
	switch {
	case err != nil && waits(err) && !limited, errorx.IsKind(err, errorx.KindInternal):
		return err
	case err != nil:
		return s.drop(ctx, r)
	}
	return s.end(ctx, r, EndedNotBegun)
}

// stands answers how the turn of r stands and how its run ends, which is
// empty while the turn has not ended.
func (s *service) stands(ctx context.Context, r Run) (message.WorkState, Ending, error) {
	works, err := s.turns.WorksOf(ctx, []string{r.Turn})
	if err != nil {
		return "", "", errorx.Wrap(err, "read how the turn stands", errorx.KindInternal)
	}
	if len(works) == 0 && r.given() {
		if s.now().Sub(r.Renewed) < turnWithin {
			return "", "", nil
		}
		// The app closed before the turn was made.
		return "", EndedNotBegun, nil
	}
	// Its chat was deleted with the turn in it.
	if len(works) == 0 {
		return "", EndedStopped, nil
	}
	w := works[0]
	switch w.State {
	case message.WorkDone:
		return w.State, EndedDone, nil
	case message.WorkStopped:
		return w.State, EndedStopped, nil
	case message.WorkFailed:
		if w.StartedAt == nil {
			return w.State, EndedNotBegun, nil
		}
		return w.State, EndedFailed, nil
	}
	return w.State, "", nil
}

// endOthers ends the runs of the ended turns of one lane of bot but turn.
// The caller holds the lane.
func (s *service) endOthers(ctx context.Context, bot, side, turn string) error {
	open, err := s.repository.Open(ctx)
	if err != nil {
		return err
	}
	for _, r := range open {
		if r.Bot != bot || r.Lane != side || r.Turn == turn || r.Apart {
			continue
		}
		_, how, err := s.stands(ctx, r)
		if err != nil {
			return err
		}
		if how == "" {
			continue
		}
		if err := s.end(ctx, r, how); err != nil {
			return err
		}
	}
	return nil
}

// end sends what the bot answered in r and tells garam how r ended. An
// answer garam does not take under r goes with the bot's mail later,
// naming no run. The caller holds the bot.
func (s *service) end(ctx context.Context, r Run, how Ending) error {
	if r.ID == "" {
		return s.drop(ctx, r)
	}
	ctx, cancel := context.WithTimeout(ctx, askWithin)
	defer cancel()
	if !r.Apart && r.Lane == "" {
		if err := s.asked(r.Bot, s.registrations.Answer(ctx, r.Bot)); err != nil && waits(err) {
			return err
		}
	}
	if err := s.asked(r.Bot, s.platform.EndRun(ctx, r, how)); err != nil && waits(err) {
		return err
	}
	return s.drop(context.WithoutCancel(ctx), r)
}
