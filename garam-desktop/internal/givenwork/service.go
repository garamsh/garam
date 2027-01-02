package givenwork

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/botrun"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/lib/errorx"
)

const (
	// lateAfter is how long work waits before it goes before what came
	// after it (ADR-0481 decision 15).
	lateAfter = 30 * time.Minute
	// againAfter is how long a piece of work that did not start rests. It
	// doubles for each time to againMost.
	againAfter = time.Minute
	againMost  = time.Hour
	// partsAtOnce is how many runs are asked for one piece of work in one
	// pass.
	partsAtOnce = 5
)

// Service starts bots on what they were given.
type Service struct {
	settings Repository
	bots     Bots
	platform Platform
	runs     Runs
	turns    Turns
	now      func() time.Time

	// passing holds one pass at a time.
	passing sync.Mutex
	// changing holds from a setting's read to its write.
	changing sync.Mutex

	mu sync.Mutex
	// rests are the pieces of work that did not start, and waits the bots
	// that have one to start once they are free, with whether it is late.
	// wanted are the bots that somebody else's work waits for while their
	// owner lets none start them.
	rests map[rested]rest
	// askers are the bots' askers whose work garam takes no more of for
	// now.
	askers map[rested]time.Time
	// waits holds since when the work that waits for a bot did, zero
	// where it is not late.
	waits  map[string]time.Time
	wanted map[string]bool
}

// rested is a piece of work of a bot, or all of the bot's with no key.
type rested struct{ bot, key string }

type rest struct {
	// rows are those it had. With another it is tried again.
	rows  []string
	until time.Time
	times int
}

// NewService returns the service.
func NewService(settings Repository, bots Bots, platform Platform, runs Runs, turns Turns, now func() time.Time) *Service {
	return &Service{
		settings: settings, bots: bots, platform: platform, runs: runs, turns: turns, now: now,
		rests: map[rested]rest{}, askers: map[rested]time.Time{}, waits: map[string]time.Time{},
		wanted: map[string]bool{},
	}
}

// Setting is whose work starts bot. One that reaches its model another
// way than when it was turned on is off again.
func (s *Service) Setting(ctx context.Context, bot string) (Setting, error) {
	kept, err := s.kept(ctx, bot)
	return kept.Setting, err
}

// Isolated says whether bot runs isolated, without which nobody's work
// starts it (ADR-0451 decision 7).
func (s *Service) Isolated(ctx context.Context, bot string) bool { return s.bots.Isolated(ctx, bot) }

func (s *Service) kept(ctx context.Context, bot string) (Kept, error) {
	s.changing.Lock()
	defer s.changing.Unlock()
	kept, err := s.settings.Of(ctx, bot)
	if err != nil || !kept.On {
		return kept, err
	}
	basis, err := s.bots.Basis(ctx, bot)
	if err != nil || basis == kept.Basis {
		return kept, err
	}
	kept.On, kept.Told = false, false
	return kept, s.settings.Save(ctx, bot, kept)
}

// Set keeps whose work starts bot.
func (s *Service) Set(ctx context.Context, bot string, to Setting) error {
	if err := to.valid(); err != nil {
		return err
	}
	s.changing.Lock()
	defer s.changing.Unlock()
	kept := Kept{Setting: to, Told: true}
	if to.On {
		var err error
		if kept.Basis, err = s.bots.Basis(ctx, bot); err != nil {
			return err
		}
	}
	if err := s.settings.Save(ctx, bot, kept); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.wanted, bot)
	for of := range s.rests {
		if of.bot == bot && of.key != "" {
			delete(s.rests, of)
		}
	}
	return nil
}

// Waiting says whether bot is to be started on work once it is free, and
// since when it did where that is late.
func (s *Service) Waiting(bot string) (waits bool, lateSince time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	lateSince, waits = s.waits[bot]
	return waits, lateSince
}

// Still says whether the turn of work may begin bot now. Where it may
// not, its run ends and its rows wait again.
func (s *Service) Still(ctx context.Context, bot, turn string, work message.GivenWork) (bool, error) {
	bots, err := s.bots.Working(ctx)
	if err != nil {
		return false, err
	}
	var at Bot
	if i := slices.IndexFunc(bots, func(b Bot) bool { return b.ID == bot }); i >= 0 {
		at = bots[i]
	}
	if s.still(ctx, bot, at, work) {
		return true, nil
	}
	return false, s.runs.EndGiven(ctx, bot, turn, botrun.EndedNotChosen)
}

// still is Still's answer. at is the zero Bot where bot is at work at no
// organization now. What cannot be read lets nothing begin.
func (s *Service) still(ctx context.Context, bot string, at Bot, work message.GivenWork) bool {
	if !s.Isolated(ctx, bot) {
		return false
	}
	if len(work.From) == 0 {
		return true
	}
	setting, err := s.Setting(ctx, bot)
	if err != nil || !setting.On || at.ID == "" {
		return false
	}
	askers := make([]botrun.Asker, len(work.From))
	for i, id := range work.From {
		askers[i] = botrun.Asker{ID: id}
	}
	lets, err := s.lets(ctx, at, setting, askers)
	return err == nil && lets
}

// recall takes back the turns of at that have not started and may not
// begin any more.
func (s *Service) recall(ctx context.Context, at Bot) error {
	unbegun, err := s.turns.UnbegunGiven(ctx, at.ID)
	if err != nil {
		return err
	}
	for _, u := range unbegun {
		if s.still(ctx, at.ID, at, u.Work) {
			continue
		}
		// The run ends first, so that a stopped turn does not end it as
		// stopped, which leaves its rows started.
		if err := s.runs.EndGiven(ctx, at.ID, u.Turn, botrun.EndedNotChosen); err != nil {
			return err
		}
		if err := s.turns.StopWork(ctx, u.Turn); err != nil && !errors.Is(err, message.ErrEnded) {
			return err
		}
	}
	return nil
}

// KeepCall keeps that turn of bot asked for the call, so that what goes
// on with it is bound as that turn was.
func (s *Service) KeepCall(ctx context.Context, bot, call, turn string) error {
	return s.settings.KeepCall(ctx, bot, call, turn)
}

// Forget drops what is kept of a bot that is gone.
func (s *Service) Forget(ctx context.Context, bot string) error {
	s.changing.Lock()
	defer s.changing.Unlock()
	return s.settings.Forget(ctx, bot)
}

// TellWanted tells of each bot that somebody else's work waits for while
// its owner lets none start it, once until they set it.
func (s *Service) TellWanted(ctx context.Context, tell func(bot string) error) error {
	s.mu.Lock()
	wanted := make([]string, 0, len(s.wanted))
	for bot := range s.wanted {
		wanted = append(wanted, bot)
	}
	s.mu.Unlock()
	slices.Sort(wanted)
	var errs []error
	for _, bot := range wanted {
		errs = append(errs, s.tellWanted(ctx, bot, tell))
	}
	return errors.Join(errs...)
}

func (s *Service) tellWanted(ctx context.Context, bot string, tell func(bot string) error) error {
	s.changing.Lock()
	defer s.changing.Unlock()
	kept, err := s.settings.Of(ctx, bot)
	if err != nil {
		return err
	}
	if !kept.On && !kept.Told {
		if err := tell(bot); err != nil {
			return err
		}
		kept.Told = true
		if err := s.settings.Save(ctx, bot, kept); err != nil {
			return err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.wanted, bot)
	return nil
}

// Pass starts each free bot on the work that waited longest for it.
func (s *Service) Pass(ctx context.Context) error {
	s.passing.Lock()
	defer s.passing.Unlock()
	bots, err := s.bots.Working(ctx)
	if err != nil {
		return err
	}
	s.keepOnly(bots)
	if len(bots) == 0 {
		return nil
	}
	owner, err := s.platform.Owner(ctx)
	if err != nil {
		return err
	}
	var errs []error
	for _, bot := range bots {
		errs = append(errs, s.recall(ctx, bot), s.pass(ctx, bot, owner))
	}
	return errors.Join(errs...)
}

// keepOnly forgets what is known of the bots that are not among bots.
func (s *Service) keepOnly(bots []Bot) {
	gone := func(id string) bool { return !slices.ContainsFunc(bots, func(b Bot) bool { return b.ID == id }) }
	s.mu.Lock()
	defer s.mu.Unlock()
	for of := range s.rests {
		if gone(of.bot) {
			delete(s.rests, of)
		}
	}
	for id := range s.waits {
		if gone(id) {
			delete(s.waits, id)
		}
	}
	for of := range s.askers {
		if gone(of.bot) {
			delete(s.askers, of)
		}
	}
	for id := range s.wanted {
		if gone(id) {
			delete(s.wanted, id)
		}
	}
}

func (s *Service) pass(ctx context.Context, bot Bot, owner string) error {
	waits, lateSince, err := s.start(ctx, bot, owner)
	s.mu.Lock()
	defer s.mu.Unlock()
	if waits {
		s.waits[bot.ID] = lateSince
	} else {
		delete(s.waits, bot.ID)
	}
	return err
}

// start starts bot on one piece of work, and says whether one waits that
// the bot is not free for, and since when it did where that is late.
func (s *Service) start(ctx context.Context, bot Bot, owner string) (waits bool, lateSince time.Time, err error) {
	if s.resting(bot.ID, thing{}) || !s.Isolated(ctx, bot.ID) {
		return false, time.Time{}, nil
	}
	setting, err := s.Setting(ctx, bot.ID)
	if err != nil {
		return false, time.Time{}, err
	}
	rows, err := s.platform.Given(ctx, bot.Organization, bot.Slug)
	if err != nil {
		return false, time.Time{}, err
	}
	turns, err := s.callTurns(ctx, bot.ID, rows)
	if err != nil {
		return false, time.Time{}, err
	}
	work := things(rows, turns)
	s.forget(bot.ID, work)
	for _, t := range work {
		if s.resting(bot.ID, t) || s.heldBack(bot.ID, t) {
			continue
		}
		if !setting.On && !t.maybeOf(owner) {
			s.want(bot.ID)
			continue
		}
		var since time.Time
		if s.now().Sub(t.rows[0].At) >= lateAfter {
			since = t.rows[0].At
		}
		free, err := s.turns.MayBeginGiven(ctx, bot.ID, since)
		if err != nil || !free {
			return err == nil, since, err
		}
		began, err := s.begin(ctx, bot, owner, t, !since.IsZero())
		if err != nil || began || s.resting(bot.ID, thing{}) {
			return false, time.Time{}, err
		}
	}
	return false, time.Time{}, nil
}

// begin begins a run for t and starts bot in it where its owner lets who
// asked. Rows garam takes no run for, or whose askers the owner lets not,
// wait, and the rest of t is tried without them.
func (s *Service) begin(ctx context.Context, bot Bot, owner string, t thing, late bool) (bool, error) {
	left := t
	for range partsAtOnce {
		if len(left.rows) == 0 {
			break
		}
		began, tried, err := s.beginPart(ctx, bot, owner, left, late)
		if began {
			s.wake(bot.ID, t)
			return true, nil
		}
		if errors.Is(err, errAskerLimit) {
			return false, nil
		}
		if err != nil || tried == nil {
			s.rest(bot.ID, t, 0)
			return false, err
		}
		left = left.without(tried)
	}
	s.rest(bot.ID, t, 0)
	return false, nil
}

// beginPart is begin of what garam takes of t in one run. It answers the
// rows that are not to start, and none where the rest is not to be tried
// now. garam says who asked only as the run begins, so one that is not to
// start ends there, which leaves its rows waiting.
func (s *Service) beginPart(ctx context.Context, bot Bot, owner string, t thing, late bool) (began bool, tried []string, err error) {
	turn, held, err := s.runs.BeginGiven(ctx, bot.ID, t.ids(), t.outside())
	if limit, ok := errors.AsType[*botrun.LimitError](err); ok {
		if limit.Asker {
			s.holdBack(bot.ID, t, limit.After)
			return false, nil, errAskerLimit
		}
		s.rest(bot.ID, thing{}, limit.After)
		return false, nil, nil
	}
	switch {
	case errors.Is(err, registeredbot.ErrNotRegistered):
		return false, nil, nil
	case refused(err) && t.calls():
		// garam takes all of them or none, and may take them later: the
		// run that asked may be open yet.
		return false, nil, nil
	case refused(err):
		return false, t.ids()[:1], nil
	case err != nil:
		return false, nil, err
	}
	// An earlier request that garam did not answer is asked again first.
	// It may be for another piece of work, which the next pass begins.
	t = t.only(held.Rows)
	how, err := s.judge(ctx, bot, owner, t, held)
	if err == nil && how == "" {
		work := t.work(held.Conversation)
		work.Owners, work.Late, work.Since = held.Kind == botrun.KindOwner, late, t.rows[0].At
		work.From, work.OnlyOwner = others(held, owner), onlyOwner(held, owner)
		if work.Owners && t.calls() {
			work.AskedIn, err = s.askedIn(ctx, bot.ID, work.Calls)
		}
		// A turn of the owner's that nothing says what bound is not
		// begun.
		if err == nil && !(work.Owners && work.AskedIn == "") {
			if err = s.turns.StartGiven(ctx, bot.ID, turn, work, held.Outside); err == nil {
				return true, nil, nil
			}
		}
	}
	if how == "" {
		how = botrun.EndedNotBegun
	}
	// The run ends though the app is closing, as its rows wait for that.
	err = errors.Join(err, s.runs.EndGiven(context.WithoutCancel(ctx), bot.ID, turn, how))
	if errors.Is(err, message.ErrStopped) {
		return false, nil, nil
	}
	if how == botrun.EndedNotChosen {
		tried = held.Rows
	}
	return false, tried, err
}

// callTurns are the turns that asked for the calls among rows, by call,
// without those nothing is kept of.
func (s *Service) callTurns(ctx context.Context, bot string, rows []Row) (map[string]string, error) {
	turns := map[string]string{}
	for _, r := range rows {
		if r.Of != OfCall {
			continue
		}
		turn, err := s.settings.CallTurn(ctx, bot, r.Call)
		if err != nil {
			return nil, err
		}
		if turn != "" {
			turns[r.Call] = turn
		}
	}
	return turns, nil
}

// errAskerLimit is garam taking no more of one asker's work for now.
var errAskerLimit = errors.New("an asker is at their limit")

// askedIn is the turn that asked for calls, empty where that is not
// known of each or they are not of one.
func (s *Service) askedIn(ctx context.Context, bot string, calls []string) (string, error) {
	var turn string
	for i, call := range calls {
		of, err := s.settings.CallTurn(ctx, bot, call)
		if err != nil || of == "" || i > 0 && of != turn {
			return "", err
		}
		turn = of
	}
	return turn, nil
}

// others are who asked for held but the owner.
func others(held botrun.Held, owner string) []string {
	var ids []string
	for _, a := range held.Askers {
		if a.ID != owner {
			ids = append(ids, a.ID)
		}
	}
	return ids
}

// onlyOwner says that garam named the owner, and nobody else, as who
// asked for held. Naming nobody is not that.
func onlyOwner(held botrun.Held, owner string) bool {
	return owner != "" && len(held.Askers) > 0 &&
		!slices.ContainsFunc(held.Askers, func(a botrun.Asker) bool { return a.ID != owner })
}

// holdBack has the work of who did t's rows wait for after.
func (s *Service) holdBack(bot string, t thing, after time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	until := s.now().Add(max(after, againAfter))
	for _, r := range t.rows {
		s.askers[rested{bot, r.From}] = until
	}
}

// heldBack says whether t holds a row of one whose work waits.
func (s *Service) heldBack(bot string, t thing) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !t.calls() && slices.ContainsFunc(t.rows, func(r Row) bool {
		return s.now().Before(s.askers[rested{bot, r.From}])
	})
}

// refused says whether err is garam's answer for the rows named, and no
// failure to ask it.
func refused(err error) bool {
	return slices.ContainsFunc([]errorx.Kind{
		errorx.KindPermissionDenied, errorx.KindNotFound, errorx.KindFailedPrecondition, errorx.KindAlreadyExists,
		errorx.KindAborted, errorx.KindInvalidArgument,
	}, func(k errorx.Kind) bool { return errorx.IsKind(err, k) })
}

// judge answers how the run held for t ends before its bot starts, empty
// where the bot is to start.
func (s *Service) judge(ctx context.Context, bot Bot, owner string, t thing, held botrun.Held) (botrun.Ending, error) {
	if len(t.rows) == 0 || held.Kind == botrun.KindOwner && !t.calls() {
		return botrun.EndedNotBegun, nil
	}
	if held.Kind == botrun.KindOwner {
		return "", nil
	}
	if len(held.Askers) == 0 {
		return botrun.EndedNotChosen, nil
	}
	others := slices.DeleteFunc(slices.Clone(held.Askers), func(a botrun.Asker) bool { return a.ID == owner })
	if len(others) == 0 {
		return "", nil
	}
	// Read after the run began, so that an owner who turned it off
	// meanwhile has nothing more started.
	setting, err := s.Setting(ctx, bot.ID)
	if err != nil {
		return "", err
	}
	if !setting.On {
		s.want(bot.ID)
		return botrun.EndedNotChosen, nil
	}
	lets, err := s.lets(ctx, bot, setting, others)
	if err != nil || lets {
		return "", err
	}
	return botrun.EndedNotChosen, nil
}

// lets says whether setting lets every one of askers start the bot.
func (s *Service) lets(ctx context.Context, bot Bot, setting Setting, askers []botrun.Asker) (bool, error) {
	if setting.Everybody {
		return true, nil
	}
	left := slices.DeleteFunc(slices.Clone(askers), func(a botrun.Asker) bool {
		return slices.ContainsFunc(setting.Chosen, func(c Chosen) bool { return c.Kind != KindTeam && c.ID == a.ID })
	})
	for _, c := range setting.Chosen {
		if len(left) == 0 {
			break
		}
		if c.Kind != KindTeam {
			continue
		}
		in, err := s.platform.InTeam(ctx, bot.Organization, c.ID)
		if errorx.IsKind(err, errorx.KindNotFound) {
			continue
		}
		if err != nil {
			return false, err
		}
		left = slices.DeleteFunc(left, func(a botrun.Asker) bool { return slices.Contains(in, a.ID) })
	}
	return len(left) == 0, nil
}

func (s *Service) want(bot string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.wanted[bot] = true
}

// resting says whether t did not start a moment ago and has no new row.
func (s *Service) resting(bot string, t thing) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.rests[rested{bot, t.key}]
	return ok && slices.Equal(r.rows, t.ids()) && s.now().Before(r.until)
}

// rest has t wait at least for, and longer each time.
func (s *Service) rest(bot string, t thing, least time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	of := rested{bot, t.key}
	r, ids := s.rests[of], t.ids()
	if !slices.Equal(r.rows, ids) {
		r = rest{rows: ids}
	}
	wait := againMost
	if r.times < 6 {
		wait = min(againAfter<<r.times, againMost)
	}
	r.times++
	r.until = s.now().Add(max(wait, least))
	s.rests[of] = r
}

// wake drops what is known of t and of the bot as a whole, which began.
func (s *Service) wake(bot string, t thing) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.rests, rested{bot, t.key})
	delete(s.rests, rested{bot, ""})
}

// forget drops what is known of the bot's work that is not among work.
func (s *Service) forget(bot string, work []thing) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for of := range s.rests {
		if of.bot == bot && of.key != "" && !slices.ContainsFunc(work, func(t thing) bool { return t.key == of.key }) {
			delete(s.rests, of)
		}
	}
}
