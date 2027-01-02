package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/garam-desktop/internal/stopped"
	"github.com/garamsh/garam/garam-desktop/internal/worker"
)

// SwitchOutcome says what turning bots' isolation off, or on, came to.
type SwitchOutcome string

// The outcomes of a switch.
const (
	Switched SwitchOutcome = "switched"
	// SwitchNotAllowed is a bot that may not run without isolation
	// (ADR-0451 decision 7).
	SwitchNotAllowed SwitchOutcome = "notAllowed"
	// SwitchNeedsSignIn is a bot with no login of its own and no key.
	SwitchNeedsSignIn SwitchOutcome = "needsSignIn"
	// SwitchReady is a bot nothing but the password holds.
	SwitchReady SwitchOutcome = "ready"
	// SwitchBusy is a bot with a task in hand that was not to be stopped.
	SwitchBusy SwitchOutcome = "busy"
	// SwitchNoPkexec is a PC without pkexec, so nothing was asked.
	SwitchNoPkexec SwitchOutcome = "noPkexec"
	// SwitchRefused is a password not given or not accepted.
	SwitchRefused SwitchOutcome = "refused"
	SwitchFailed  SwitchOutcome = "failed"
	// SwitchMayBeOff is a switch off that failed and could not be taken
	// back, so the bot may run without isolation.
	SwitchMayBeOff SwitchOutcome = "mayBeOff"
)

// IsolationSwitch is the answer of a switch.
type IsolationSwitch struct {
	Outcome SwitchOutcome `json:"outcome"`
	// Bot is the one the outcome is about, where it is about one.
	Bot string `json:"bot,omitempty"`
	// Detail is what failed, where Outcome is failed.
	Detail string `json:"detail,omitempty"`
	// LoginLeft are the bots isolated again whose own login could not be
	// removed. Turning them on again removes it.
	LoginLeft []string `json:"loginLeft,omitempty"`
	// WorkersLeft are the bots isolated again with a worker that would
	// not stop. It goes on, isolated as every worker is.
	WorkersLeft []string `json:"workersLeft,omitempty"`
	// Stops are the names of the seats' bots that run now, which a
	// switch off stops. Preview alone says them.
	Stops []string `json:"stops,omitempty"`
	// APIKey says the bot runs on a key and so signs in with none of its
	// own, and KeptOff that the choice to turn its isolation off is kept.
	// Preview alone says them.
	APIKey  bool `json:"apiKey,omitempty"`
	KeptOff bool `json:"keptOff,omitempty"`
	// Changes are the latest recorded changes of the bot, for reference
	// alone (CHG-3), ByBot naming a bot as the person knows it. Preview
	// alone says them.
	Changes []place.BotChange `json:"changes,omitempty"`
	// Record says whether the record of them was read, which an empty
	// Changes alone does not. Preview alone says it.
	Record RecordState `json:"record,omitempty"`
}

// RecordState says whether a bot's recorded changes were read.
type RecordState string

// The states of the record.
const (
	RecordRead RecordState = "read"
	// RecordUnsupported is a daemon that keeps no record.
	RecordUnsupported RecordState = "unsupported"
	RecordFailed      RecordState = "failed"
)

// Why a bot is SwitchNotAllowed, in Detail.
const (
	notAllowedRegistered = "registered"
	notAllowedConfined   = "confined"
)

// changesShown is how many of a bot's recorded changes a preview says.
const changesShown = 5

// The waits of a switch.
const (
	// daemonTakes is the longest the daemon is given to read an entry.
	daemonTakes = time.Minute
	daemonLooks = 500 * time.Millisecond
	// The looks of an app that starts for a daemon not yet up.
	resumeTries = 20
	resumeEvery = 3 * time.Second
	// How often the daemon is looked at for a choice to turn isolation
	// off that takes no effect, and the longest a failing one waits.
	keptEvery  = 5 * time.Second
	keptAtMost = 5 * time.Minute
	// shownName is the most of a bot's name the system's window shows.
	shownName = 64
)

// earlierModeFile started an earlier release's daemon in developer
// mode (ADR-0451 decision 27). Only root writes it, and every switch of
// the new program removes it.
const earlierModeFile = "/etc/garam-bot/developer-mode"

// ownLoginEngines are the engines the daemon keeps logins of.
var ownLoginEngines = []string{"claude-code", "codex", "opencode", "antigravity"}

// switchedPlace is what the switch asks of the daemon.
type switchedPlace interface {
	SwitchFacts(ctx context.Context, bot string) (place.SwitchFacts, error)
	Daemon(ctx context.Context) (place.DaemonStatus, error)
	Stop(ctx context.Context, bot string, mode place.StopMode) (place.Bot, error)
	Start(ctx context.Context, bot string) (place.Bot, error)
	OwnAccounts(ctx context.Context, harness string) ([]place.EngineAccount, error)
	RemoveEngineAccount(ctx context.Context, harness, id string) ([]place.EngineAccount, error)
	KeptWithoutEffect(ctx context.Context) ([]string, error)
	BotChanges(ctx context.Context, bot string) ([]place.BotChange, error)
}

// switchedSeats is what the switch asks of the registrations.
type switchedSeats interface {
	Standing(ctx context.Context, bot string) (string, registeredbot.State, bool, error)
	List(ctx context.Context) ([]registeredbot.Registration, error)
	HoldSeats(ctx context.Context) (release func(resume bool) error, err error)
}

// switchedTurns is what the switch asks of the hub's tasks.
type switchedTurns interface {
	HoldTurns(bots []string) (release func())
	Turns(ctx context.Context, bot string) ([]string, error)
	StopWork(ctx context.Context, id string) error
}

// switchedWorkers is what the switch asks of the workers, whose Bots
// are none of the ones it switches: they are stopped before a switch and
// none begins during it.
type switchedWorkers interface {
	HoldBots(bots []string) (release func())
	Unfinished(ctx context.Context, bot string) (bool, error)
	StopBot(ctx context.Context, bot string, by worker.Why) error
}

// IsolationSwitchService turns bots' isolation off and on, in the order
// of ADR-0451 decisions 21 and 22. Every way of switching goes through
// it.
type IsolationSwitchService struct {
	runner Runner
	place  switchedPlace
	seats  switchedSeats
	turns  switchedTurns
	// workers is nil where the app runs none.
	workers switchedWorkers
	// name is what the system's window shows of a bot.
	name func(ctx context.Context, bot string) (string, error)
	// purge ends what a bot without isolation may not have, webhooks
	// among it.
	purge func()
	// earlierFile is where an earlier release kept its developer mode.
	earlierFile string
	wait, look  time.Duration
	// stops keeps the bots stopped here until they are started again.
	stops stopped.Repository
	// off holds one password window at a time. switching holds each bot's
	// own switches apart, and restarting the starts of the stopped ones.
	off, restarting sync.Mutex
	mu              sync.Mutex
	switching       map[string]*sync.Mutex
	// inHand are the bots a switch under way stopped, which it starts.
	inHand map[string]bool
}

// NewIsolationSwitchService returns the switch over runner and the
// daemon. names gives a bot's name, and purge ends what a bot without
// isolation may not have.
func NewIsolationSwitchService(
	runner Runner, client *place.Client, registered registeredbot.Service,
	participants participant.Service, messages message.Service, purge func(), stops stopped.Repository,
	workers switchedWorkers,
) *IsolationSwitchService {
	return &IsolationSwitchService{
		workers: workers, runner: runner, place: client, seats: registered, turns: messages, purge: purge, stops: stops,
		name: func(ctx context.Context, bot string) (string, error) {
			one, err := participants.Resolve(ctx, bot)
			return one.Name, err
		},
		wait: daemonTakes, look: daemonLooks, earlierFile: earlierModeFile,
	}
}

// EarlierMode says whether an earlier release's developer mode is still
// set on this PC, where an earlier release put back would read it.
func (s *IsolationSwitchService) EarlierMode() (bool, error) {
	_, err := os.Stat(s.earlierFile)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// Preview says what holds turning bot's isolation off, before anything
// is done.
func (s *IsolationSwitchService) Preview(ctx context.Context, bot string) IsolationSwitch {
	facts, err := s.facts(ctx, bot)
	if err != nil {
		return IsolationSwitch{Outcome: SwitchFailed, Bot: bot, Detail: err.Error()}
	}
	said := func(answer IsolationSwitch) IsolationSwitch {
		answer.APIKey, answer.KeptOff = facts.APIKey, facts.KeptOff
		answer.Changes, answer.Record = s.changes(ctx, bot)
		return answer
	}
	_, busy, refused := s.check(ctx, []string{bot})
	if refused != nil && refused.Outcome != SwitchNeedsSignIn {
		return said(*refused)
	}
	unended, err := s.unended(ctx, []string{bot})
	if err != nil {
		return IsolationSwitch{Outcome: SwitchFailed, Bot: bot, Detail: err.Error()}
	}
	working, err := s.working(ctx, []string{bot})
	if err != nil {
		return IsolationSwitch{Outcome: SwitchFailed, Bot: bot, Detail: err.Error()}
	}
	running, err := s.runningSeats(ctx)
	if err != nil {
		return IsolationSwitch{Outcome: SwitchFailed, Bot: bot, Detail: err.Error()}
	}
	answer := IsolationSwitch{Outcome: SwitchReady, Bot: bot}
	switch {
	case refused != nil:
		answer = *refused
	case len(busy) > 0 || len(unended) > 0 || working != "":
		answer.Outcome = SwitchBusy
	}
	for _, one := range running {
		name, err := s.name(ctx, one.Name)
		if err != nil {
			return IsolationSwitch{Outcome: SwitchFailed, Bot: bot, Detail: err.Error()}
		}
		answer.Stops = append(answer.Stops, name)
	}
	return said(answer)
}

// changes is the latest recorded changes of bot, and whether they were
// read. The record holds up nothing.
func (s *IsolationSwitchService) changes(ctx context.Context, bot string) ([]place.BotChange, RecordState) {
	all, err := s.place.BotChanges(ctx, bot)
	if err != nil {
		if errors.Is(err, place.ErrUnsupported) {
			return nil, RecordUnsupported
		}
		slog.Warn("the changes of a bot are not read", "bot", bot, "error", err)
		return nil, RecordFailed
	}
	all = all[:min(len(all), changesShown)]
	for i, one := range all {
		if one.ByBot == "" {
			continue
		}
		if name, err := s.name(ctx, one.ByBot); err == nil && name != "" {
			all[i].ByBot = name
		}
	}
	return all, RecordRead
}

// Off turns the isolation of bots off behind one password, once no turn
// of theirs is given or waits. A bot with such a turn is stopped only
// where stop says the owner chose so, and none is given one until the
// switch is over. Where a step fails each bot goes on as it was.
func (s *IsolationSwitchService) Off(ctx context.Context, bots []string, stop bool) IsolationSwitch {
	if len(bots) == 0 {
		return IsolationSwitch{Outcome: SwitchFailed, Detail: "no bot was named"}
	}
	s.off.Lock()
	defer s.off.Unlock()
	defer s.lock(bots)()
	daemon, err := s.place.Daemon(ctx)
	if err != nil {
		return IsolationSwitch{Outcome: SwitchFailed, Detail: err.Error()}
	}
	// A bot already without isolation has nothing stopped and nothing asked.
	bots = slices.DeleteFunc(slices.Clone(bots), func(bot string) bool {
		return slices.Contains(daemon.Unisolated, bot)
	})
	if len(bots) == 0 {
		return IsolationSwitch{Outcome: Switched}
	}
	args, busy, refused := s.check(ctx, bots)
	if refused != nil {
		return *refused
	}
	release := s.turns.HoldTurns(bots)
	defer release()
	defer s.holdWorkers(bots)()
	unended, err := s.unended(ctx, bots)
	if err != nil {
		return IsolationSwitch{Outcome: SwitchFailed, Detail: err.Error()}
	}
	if !stop {
		working, err := s.working(ctx, bots)
		if err != nil {
			return IsolationSwitch{Outcome: SwitchFailed, Detail: err.Error()}
		}
		if working != "" {
			return IsolationSwitch{Outcome: SwitchBusy, Bot: working}
		}
		for _, bot := range bots {
			if slices.Contains(busy, bot) || len(unended[bot]) > 0 {
				return IsolationSwitch{Outcome: SwitchBusy, Bot: bot}
			}
		}
	}
	if err := s.endTurns(ctx, bots, unended); err != nil {
		return IsolationSwitch{Outcome: SwitchFailed, Detail: err.Error()}
	}
	if err := s.stopWorkers(ctx, bots); err != nil {
		return IsolationSwitch{Outcome: SwitchFailed, Detail: err.Error()}
	}
	running, err := s.runningSeats(ctx)
	if err != nil {
		return IsolationSwitch{Outcome: SwitchFailed, Detail: err.Error()}
	}
	stops := slices.Clone(running)
	for _, bot := range busy {
		stops = append(stops, stopped.Bot{Name: bot})
	}
	// They are kept before anything stops, so that an app that ends here
	// starts them later.
	mine := make([]string, len(stops))
	for i, one := range stops {
		mine[i] = one.Name
	}
	s.hand(mine, true)
	defer s.hand(mine, false)
	if err := s.stops.Keep(ctx, stops); err != nil {
		return IsolationSwitch{Outcome: SwitchFailed, Detail: err.Error()}
	}
	// What was stopped here is started again, however this ends; a seat's
	// bot waits until every bot is isolated.
	defer func() {
		ctx := context.WithoutCancel(ctx)
		if err := s.restart(ctx, mine); err != nil {
			slog.ErrorContext(ctx, "the bots stopped to switch isolation were not all started again", "error", err)
		}
	}()
	for _, bot := range busy {
		if _, err := s.place.Stop(ctx, bot, place.StopNow); err != nil {
			return IsolationSwitch{Outcome: SwitchFailed, Bot: bot, Detail: err.Error()}
		}
	}
	resume, err := s.seats.HoldSeats(ctx)
	if err != nil {
		return IsolationSwitch{Outcome: SwitchFailed, Detail: err.Error()}
	}
	// The daemon's own word keeps the seats' bots stopped from when it
	// has read the entries, so the hold ends with this call. This is
	// deferred last, to end before what was stopped is started.
	switched := false
	defer func() {
		if err := resume(!switched); err != nil {
			slog.ErrorContext(ctx, "the seats' bots were not all taken off their pause", "error", err)
		}
	}()
	if answer := s.run(ctx, "isolation-off", args); answer.Outcome != Switched {
		// A command that failed, or whose caller left, may have written.
		if answer.Outcome == SwitchFailed {
			if err := s.takeBack(ctx, bots, args); err != nil {
				return mayBeOff(errors.Join(errors.New(answer.Detail), err))
			}
		}
		return answer
	}
	if err := s.await(ctx, bots, true); err != nil {
		// The entries are written and the daemon has not taken them.
		if undo := s.takeBack(ctx, bots, args); undo != nil {
			return mayBeOff(errors.Join(err, undo))
		}
		return IsolationSwitch{Outcome: SwitchFailed, Detail: err.Error()}
	}
	switched = true
	s.purge()
	return IsolationSwitch{Outcome: Switched}
}

// On isolates bots again, which asks for no password, and signs out and
// removes each one's own login (decision 23). Naming none only ends the
// old developer mode (decision 27). It waits for no other bot's switch,
// and a bot whose name cannot be read is switched all the same.
func (s *IsolationSwitchService) On(ctx context.Context, bots []string) IsolationSwitch {
	defer s.lock(bots)()
	facts := make([]place.SwitchFacts, len(bots))
	args := make([]string, len(bots))
	for i, bot := range bots {
		var err error
		if facts[i], err = s.facts(ctx, bot); err != nil {
			return IsolationSwitch{Outcome: SwitchFailed, Bot: bot, Detail: err.Error()}
		}
		name, err := s.name(ctx, bot)
		if err != nil {
			name = ""
		}
		args[i] = argument(name, facts[i])
	}
	defer s.holdWorkers(bots)()
	// Isolating a bot again is not held up by a worker that would not
	// stop: a worker runs isolated whatever its lead does.
	var unstopped []string
	for _, bot := range bots {
		if err := s.stopWorkers(ctx, []string{bot}); err != nil {
			slog.WarnContext(ctx, "the workers were not all stopped to switch isolation", "bot", bot, "error", err)
			unstopped = append(unstopped, bot)
		}
	}
	if answer := s.run(ctx, "isolation-on", args); answer.Outcome != Switched {
		return answer
	}
	// The entries are gone, so what follows is done though the caller
	// left.
	ctx = context.WithoutCancel(ctx)
	answer := IsolationSwitch{Outcome: Switched}
	// Naming none ended the old developer mode alone, which the daemon
	// reads at its next start.
	if len(bots) > 0 {
		if err := s.await(ctx, bots, false); err != nil {
			answer = IsolationSwitch{Outcome: SwitchFailed, Detail: err.Error()}
		}
	}
	answer.WorkersLeft = unstopped
	for i, bot := range bots {
		if err := s.removeLogin(ctx, facts[i].Identity); err != nil {
			slog.ErrorContext(ctx, "a bot's own login was not removed", "bot", bot, "error", err)
			answer.LoginLeft = append(answer.LoginLeft, bot)
		}
	}
	if err := s.restart(ctx, nil); err != nil {
		slog.ErrorContext(ctx, "the bots stopped to switch isolation were not all started again", "error", err)
	}
	return answer
}

// takeBackKept turns on every bot whose choice to turn isolation off is
// kept though it takes no effect, so that a later change of the bot does
// not turn its isolation off by itself. It answers those turned on, those
// whose window was refused or that have none to ask, and the failure of
// the rest.
func (s *IsolationSwitchService) takeBackKept(ctx context.Context, skip map[string]bool) (refused []string, err error) {
	daemon, err := s.place.Daemon(ctx)
	if err != nil {
		return nil, err
	}
	// Under the old developer mode no bot can run so, and turning one on
	// would end that mode unasked.
	if daemon.DeveloperMode && len(daemon.Unisolated) == 0 {
		return nil, nil
	}
	bots, err := s.place.KeptWithoutEffect(ctx)
	if err != nil {
		return nil, err
	}
	var failed []error
	for _, bot := range bots {
		if skip[bot] {
			continue
		}
		switch answer := s.On(ctx, []string{bot}); answer.Outcome {
		case Switched:
		case SwitchRefused, SwitchNoPkexec:
			refused = append(refused, bot)
		default:
			failed = append(failed, fmt.Errorf("turn on the bot %q: %s", bot, answer.Detail))
		}
	}
	return refused, errors.Join(failed...)
}

// WatchKept takes back such choices until ctx ends. A bot whose turning on was
// refused is not tried again by this run of the app, so that no window
// comes back by itself, and a failure is tried later and later.
func WatchKept(ctx context.Context, s *IsolationSwitchService) {
	skip := map[string]bool{}
	every := keptEvery
	for {
		refused, err := s.takeBackKept(ctx, skip)
		for _, bot := range refused {
			skip[bot] = true
		}
		every = nextKept(every, err)
		if err != nil {
			slog.WarnContext(ctx, "a kept choice to turn isolation off was not taken back", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(every):
		}
	}
}

func nextKept(every time.Duration, err error) time.Duration {
	if err == nil {
		return keptEvery
	}
	return min(2*every, keptAtMost)
}

// mayBeOff is the answer of a switch off that was not taken back.
func mayBeOff(err error) IsolationSwitch {
	return IsolationSwitch{Outcome: SwitchMayBeOff, Detail: err.Error()}
}

// DropOwnLogin removes the own login of bot under the engine it has now,
// for a switch that was given up after its bot signed in.
func (s *IsolationSwitchService) DropOwnLogin(ctx context.Context, bot string) error {
	defer s.lock([]string{bot})()
	daemon, err := s.place.Daemon(ctx)
	if err != nil {
		return err
	}
	// A bot without isolation runs on it.
	if slices.Contains(daemon.Unisolated, bot) {
		return nil
	}
	facts, err := s.facts(ctx, bot)
	if err != nil {
		return err
	}
	return s.removeLogins(ctx, facts.Identity, []string{facts.Harness})
}

// holdWorkers has no worker of bots begin until release.
func (s *IsolationSwitchService) holdWorkers(bots []string) (release func()) {
	if s.workers == nil {
		return func() {}
	}
	return s.workers.HoldBots(bots)
}

// working answers a bot of bots with a worker not yet finished, empty
// for none.
func (s *IsolationSwitchService) working(ctx context.Context, bots []string) (string, error) {
	if s.workers == nil {
		return "", nil
	}
	for _, bot := range bots {
		unfinished, err := s.workers.Unfinished(ctx, bot)
		if err != nil || unfinished {
			return bot, err
		}
	}
	return "", nil
}

// stopWorkers stops every worker of bots, as their owner.
func (s *IsolationSwitchService) stopWorkers(ctx context.Context, bots []string) error {
	if s.workers == nil {
		return nil
	}
	var failed []error
	for _, bot := range bots {
		failed = append(failed, s.workers.StopBot(ctx, bot, worker.WhyByPerson))
	}
	return errors.Join(failed...)
}

// lock holds the switches of bots, in one order for every caller.
func (s *IsolationSwitchService) lock(bots []string) (unlock func()) {
	names := slices.Compact(slices.Sorted(slices.Values(bots)))
	held := make([]*sync.Mutex, len(names))
	s.mu.Lock()
	if s.switching == nil {
		s.switching = map[string]*sync.Mutex{}
	}
	for i, name := range names {
		if s.switching[name] == nil {
			s.switching[name] = &sync.Mutex{}
		}
		held[i] = s.switching[name]
	}
	s.mu.Unlock()
	for _, one := range held {
		one.Lock()
	}
	return func() {
		for _, one := range held {
			one.Unlock()
		}
	}
}

// hand says whether a switch under way has bots in hand.
func (s *IsolationSwitchService) hand(bots []string, in bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.inHand == nil {
		s.inHand = map[string]bool{}
	}
	for _, bot := range bots {
		s.inHand[bot] = in
	}
}

func (s *IsolationSwitchService) taken(bot string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.inHand[bot]
}

// takeBack removes the entries a switch off may have written, which asks
// for nothing, though its caller left.
func (s *IsolationSwitchService) takeBack(ctx context.Context, bots, args []string) error {
	ctx = context.WithoutCancel(ctx)
	if undone := s.run(ctx, "isolation-on", args); undone.Outcome != Switched {
		return fmt.Errorf("the setting could not be taken back: %s %s", undone.Outcome, undone.Detail)
	}
	return s.await(ctx, bots, false)
}

// ResumeStopped starts what a switch of an earlier run of the app left
// stopped, looking again for a while for a daemon not yet up.
func ResumeStopped(ctx context.Context, s *IsolationSwitchService) {
	for range resumeTries {
		err := s.restart(ctx, nil)
		if err == nil {
			return
		}
		slog.WarnContext(ctx, "a bot stopped to switch isolation is not started yet", "error", err)
		select {
		case <-ctx.Done():
			return
		case <-time.After(resumeEvery):
		}
	}
}

// restart starts the bots kept as stopped, but those another switch has
// in hand than mine. A seat's bot moved or cut off since is forgotten,
// and one of a PC where some bot still runs without isolation waits. One
// its owner started or stopped since is no longer kept.
func (s *IsolationSwitchService) restart(ctx context.Context, mine []string) error {
	s.restarting.Lock()
	defer s.restarting.Unlock()
	all, err := s.stops.List(ctx)
	if err != nil {
		return err
	}
	var failed []error
	for _, one := range all {
		if s.taken(one.Name) && !slices.Contains(mine, one.Name) {
			continue
		}
		if one.Seat != "" {
			sits, open, err := s.seatStanding(ctx, one)
			switch {
			case err != nil:
				failed = append(failed, err)
				continue
			case !sits:
				failed = append(failed, s.stops.Forget(ctx, one.Name))
				continue
			case open:
				continue
			}
		}
		if _, err := s.place.Start(ctx, one.Name); err != nil && !errors.Is(err, place.ErrNotFound) {
			failed = append(failed, fmt.Errorf("start the bot %q: %w", one.Name, err))
			continue
		}
		failed = append(failed, s.stops.Forget(ctx, one.Name))
	}
	return errors.Join(failed...)
}

// seatStanding says whether one still fills its seat on this PC, and
// whether some bot of the PC runs without isolation.
func (s *IsolationSwitchService) seatStanding(ctx context.Context, one stopped.Bot) (sits, open bool, err error) {
	all, err := s.seats.List(ctx)
	if err != nil {
		return false, false, err
	}
	sits = slices.ContainsFunc(all, func(r registeredbot.Registration) bool {
		return r.Bot == one.Name && r.Seat == one.Seat && r.State != registeredbot.StateEnded &&
			!r.Disconnected && !r.Halted && !r.Aside && r.Paused != registeredbot.PausedElsewhere
	})
	daemon, err := s.place.Daemon(ctx)
	if err != nil {
		return false, false, err
	}
	return sits, len(daemon.Unisolated) > 0 || daemon.DeveloperMode, nil
}

// unended are the turns of each of bots that have not ended.
func (s *IsolationSwitchService) unended(ctx context.Context, bots []string) (map[string][]string, error) {
	turns := map[string][]string{}
	for _, bot := range bots {
		ids, err := s.turns.Turns(ctx, bot)
		if err != nil {
			return nil, err
		}
		if len(ids) > 0 {
			turns[bot] = ids
		}
	}
	return turns, nil
}

// endTurns stops turns and waits until no turn of bots has not ended.
func (s *IsolationSwitchService) endTurns(ctx context.Context, bots []string, turns map[string][]string) error {
	for _, ids := range turns {
		for _, id := range ids {
			if err := s.turns.StopWork(ctx, id); err != nil && !errors.Is(err, message.ErrEnded) {
				return fmt.Errorf("stop a turn: %w", err)
			}
		}
	}
	ctx, cancel := context.WithTimeout(ctx, s.wait)
	defer cancel()
	for {
		// Those stopped here alone: one that arrived since is held, and
		// judged again when it is given.
		left, err := s.unended(ctx, bots)
		if err == nil && !slices.ContainsFunc(bots, func(bot string) bool {
			return slices.ContainsFunc(left[bot], func(id string) bool { return slices.Contains(turns[bot], id) })
		}) {
			return nil
		}
		select {
		case <-ctx.Done():
			return errors.Join(errors.New("a turn of the bot has not ended"), err)
		case <-time.After(s.look):
		}
	}
}

// runningSeats are the seats' bots that run now.
func (s *IsolationSwitchService) runningSeats(ctx context.Context) ([]stopped.Bot, error) {
	all, err := s.seats.List(ctx)
	if err != nil {
		return nil, err
	}
	var running []stopped.Bot
	for _, r := range all {
		if r.Seat == "" || r.Bot == "" || r.State == registeredbot.StateEnded || r.Paused != "" {
			continue
		}
		ctx, cancel := context.WithTimeout(ctx, listWait)
		facts, err := s.place.SwitchFacts(ctx, r.Bot)
		cancel()
		switch {
		case errors.Is(err, place.ErrNotFound):
		case err != nil:
			return nil, err
		case !facts.Stopped:
			running = append(running, stopped.Bot{Name: r.Bot, Seat: r.Seat})
		}
	}
	return running, nil
}

// check answers the program's argument for each bot and the bots with a
// task in hand, or what refuses the switch.
func (s *IsolationSwitchService) check(ctx context.Context, bots []string) (args, busy []string, refused *IsolationSwitch) {
	for _, bot := range bots {
		facts, err := s.facts(ctx, bot)
		if err != nil {
			return nil, nil, &IsolationSwitch{Outcome: SwitchFailed, Bot: bot, Detail: err.Error()}
		}
		name, err := s.name(ctx, bot)
		if err != nil {
			return nil, nil, &IsolationSwitch{Outcome: SwitchFailed, Bot: bot, Detail: err.Error()}
		}
		_, state, registered, err := s.seats.Standing(ctx, bot)
		if err != nil {
			return nil, nil, &IsolationSwitch{Outcome: SwitchFailed, Bot: bot, Detail: err.Error()}
		}
		if registered && state != registeredbot.StateEnded {
			return nil, nil, &IsolationSwitch{Outcome: SwitchNotAllowed, Bot: bot, Detail: notAllowedRegistered}
		}
		if !facts.Unisolatable {
			return nil, nil, &IsolationSwitch{Outcome: SwitchNotAllowed, Bot: bot, Detail: notAllowedConfined}
		}
		if !facts.APIKey {
			signedIn, err := s.signedIn(ctx, facts)
			if err != nil {
				return nil, nil, &IsolationSwitch{Outcome: SwitchFailed, Bot: bot, Detail: err.Error()}
			}
			if !signedIn {
				return nil, nil, &IsolationSwitch{Outcome: SwitchNeedsSignIn, Bot: bot}
			}
		}
		args = append(args, argument(name, facts))
		if facts.Busy {
			busy = append(busy, bot)
		}
	}
	return args, busy, nil
}

func (s *IsolationSwitchService) facts(ctx context.Context, bot string) (place.SwitchFacts, error) {
	ctx, cancel := context.WithTimeout(ctx, listWait)
	defer cancel()
	facts, err := s.place.SwitchFacts(ctx, bot)
	if err == nil && facts.Identity == "" {
		err = errors.New("the daemon of this PC is too old to switch a bot's isolation")
	}
	return facts, err
}

// argument is the program's of the bot of facts.
func argument(name string, facts place.SwitchFacts) string {
	return shown(name) + "=" + facts.Identity
}

// shown is name as the program takes it: what prints, cut to what the
// window shows.
func shown(name string) string {
	r := []rune(strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return -1
	}, strings.ToValidUTF8(name, "")))
	if len(r) == 0 {
		return "?"
	}
	return string(r[:min(len(r), shownName)])
}

func (s *IsolationSwitchService) signedIn(ctx context.Context, facts place.SwitchFacts) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, accountsWait)
	defer cancel()
	accounts, err := s.place.OwnAccounts(ctx, facts.Harness)
	if errors.Is(err, place.ErrNoAccounts) {
		return false, nil
	}
	return slices.ContainsFunc(accounts, func(a place.EngineAccount) bool { return a.BotIdentity == facts.Identity }), err
}

// removeLogin removes the own login of the bot of identity, under every
// engine: the bot's may have changed since it signed in.
func (s *IsolationSwitchService) removeLogin(ctx context.Context, identity string) error {
	return s.removeLogins(ctx, identity, ownLoginEngines)
}

func (s *IsolationSwitchService) removeLogins(ctx context.Context, identity string, engines []string) error {
	ctx, cancel := context.WithTimeout(ctx, accountsWait)
	defer cancel()
	var failed []error
	for _, harness := range engines {
		accounts, err := s.place.OwnAccounts(ctx, harness)
		if errors.Is(err, place.ErrNoAccounts) {
			continue
		}
		failed = append(failed, err)
		for _, a := range accounts {
			if a.BotIdentity != identity {
				continue
			}
			_, err := s.place.RemoveEngineAccount(ctx, harness, a.ID)
			failed = append(failed, err)
		}
	}
	return errors.Join(failed...)
}

// run has the packaged program write, or remove, the entries of args.
func (s *IsolationSwitchService) run(ctx context.Context, verb string, args []string) IsolationSwitch {
	output, err := s.runner.Run(ctx, "pkexec", append([]string{daemonCommand, verb, "--"}, args...)...)
	result, detail := classify(output, err)
	switch result {
	case askRan:
		return IsolationSwitch{Outcome: Switched}
	case askNoPkexec:
		return IsolationSwitch{Outcome: SwitchNoPkexec}
	case askRefused:
		return IsolationSwitch{Outcome: SwitchRefused}
	default:
		return IsolationSwitch{Outcome: SwitchFailed, Detail: detail}
	}
}

// await waits until the daemon names each of bots as running without
// isolation, or names none of them so.
func (s *IsolationSwitchService) await(ctx context.Context, bots []string, off bool) error {
	ctx, cancel := context.WithTimeout(ctx, s.wait)
	defer cancel()
	for {
		daemon, err := s.place.Daemon(ctx)
		if err == nil && !slices.ContainsFunc(bots, func(bot string) bool {
			return slices.Contains(daemon.Unisolated, bot) != off
		}) {
			if off {
				return nil
			}
			// One that takes no effect is in neither list.
			var kept []string
			if kept, err = s.place.KeptWithoutEffect(ctx); err == nil && !slices.ContainsFunc(bots, func(bot string) bool {
				return slices.Contains(kept, bot)
			}) {
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return errors.Join(errors.New("the daemon has not switched the bot"), err)
		case <-time.After(s.look):
		}
	}
}
