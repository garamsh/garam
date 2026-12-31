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
)

// SwitchOutcome says what turning bots' isolation off, or on, came to.
type SwitchOutcome string

// The outcomes of a switch.
const (
	Switched SwitchOutcome = "switched"
	// SwitchNotAllowed is a bot that may not run without isolation
	// (ADR-0451 decision 7).
	SwitchNotAllowed SwitchOutcome = "notAllowed"
	// SwitchNeedsSignIn is a bot with no login of its own and no key,
	// and SwitchNoOwnSignIn one whose engine takes no login of a bot's
	// own, so that only a key would do.
	SwitchNeedsSignIn SwitchOutcome = "needsSignIn"
	SwitchNoOwnSignIn SwitchOutcome = "noOwnSignIn"
	// SwitchReady is a bot nothing but the password holds.
	SwitchReady SwitchOutcome = "ready"
	// SwitchBusy is a bot with a task in hand that was not to be stopped.
	SwitchBusy SwitchOutcome = "busy"
	// SwitchNoPkexec is a PC without pkexec, so nothing was asked.
	SwitchNoPkexec SwitchOutcome = "noPkexec"
	// SwitchRefused is a password not given or not accepted.
	SwitchRefused SwitchOutcome = "refused"
	SwitchFailed  SwitchOutcome = "failed"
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
	// Stops are the names of the seats' bots that run now, which a
	// switch off stops. Preview alone says them.
	Stops []string `json:"stops,omitempty"`
}

// Why a bot is SwitchNotAllowed, in Detail.
const (
	notAllowedRegistered = "registered"
	notAllowedConfined   = "confined"
)

// The waits of a switch.
const (
	// daemonTakes is the longest the daemon is given to read an entry.
	daemonTakes = time.Minute
	daemonLooks = 500 * time.Millisecond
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

// IsolationSwitchService turns bots' isolation off and on, in the order
// of ADR-0451 decisions 21 and 22. Every way of switching goes through
// it.
type IsolationSwitchService struct {
	runner Runner
	place  switchedPlace
	seats  switchedSeats
	turns  switchedTurns
	// name is what the system's window shows of a bot.
	name func(ctx context.Context, bot string) (string, error)
	// purge ends what a bot without isolation may not have, webhooks
	// among it.
	purge func()
	// earlierFile is where an earlier release kept its developer mode.
	earlierFile string
	wait, look  time.Duration
	one         sync.Mutex
}

// NewIsolationSwitchService returns the switch over runner and the
// daemon. names gives a bot's name, and purge ends what a bot without
// isolation may not have.
func NewIsolationSwitchService(
	runner Runner, client *place.Client, registered registeredbot.Service,
	participants participant.Service, messages message.Service, purge func(),
) *IsolationSwitchService {
	return &IsolationSwitchService{
		runner: runner, place: client, seats: registered, turns: messages, purge: purge,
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
	_, busy, refused := s.check(ctx, []string{bot})
	if refused != nil && refused.Outcome != SwitchNeedsSignIn {
		return *refused
	}
	unended, err := s.unended(ctx, []string{bot})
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
	case len(busy) > 0 || len(unended) > 0:
		answer.Outcome = SwitchBusy
	}
	for _, one := range running {
		name, err := s.name(ctx, one)
		if err != nil {
			return IsolationSwitch{Outcome: SwitchFailed, Bot: bot, Detail: err.Error()}
		}
		answer.Stops = append(answer.Stops, name)
	}
	return answer
}

// Off turns the isolation of bots off behind one password, once no turn
// of theirs is given or waits. A bot with such a turn is stopped only
// where stop says the owner chose so, and none is given one until the
// switch is over. Where a step fails each bot goes on as it was.
func (s *IsolationSwitchService) Off(ctx context.Context, bots []string, stop bool) IsolationSwitch {
	s.one.Lock()
	defer s.one.Unlock()
	if len(bots) == 0 {
		return IsolationSwitch{Outcome: SwitchFailed, Detail: "no bot was named"}
	}
	args, busy, refused := s.check(ctx, bots)
	if refused != nil {
		return *refused
	}
	release := s.turns.HoldTurns(bots)
	defer release()
	unended, err := s.unended(ctx, bots)
	if err != nil {
		return IsolationSwitch{Outcome: SwitchFailed, Detail: err.Error()}
	}
	if !stop {
		for _, bot := range bots {
			if slices.Contains(busy, bot) || len(unended[bot]) > 0 {
				return IsolationSwitch{Outcome: SwitchBusy, Bot: bot}
			}
		}
	}
	if err := s.endTurns(ctx, bots, unended); err != nil {
		return IsolationSwitch{Outcome: SwitchFailed, Detail: err.Error()}
	}
	running, err := s.runningSeats(ctx)
	if err != nil {
		return IsolationSwitch{Outcome: SwitchFailed, Detail: err.Error()}
	}
	// What was stopped here is started again, however this ends, and a
	// seat's bot where the switch did not happen.
	var stopped []string
	defer func() {
		for _, bot := range stopped {
			if _, err := s.place.Start(context.WithoutCancel(ctx), bot); err != nil {
				slog.ErrorContext(ctx, "a bot stopped to switch its isolation was not started again", "bot", bot, "error", err)
			}
		}
	}()
	for _, bot := range busy {
		if _, err := s.place.Stop(ctx, bot, place.StopNow); err != nil {
			return IsolationSwitch{Outcome: SwitchFailed, Bot: bot, Detail: err.Error()}
		}
		stopped = append(stopped, bot)
	}
	resume, err := s.seats.HoldSeats(ctx)
	if err != nil {
		stopped = append(stopped, running...)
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
		if !switched {
			stopped = append(stopped, running...)
		}
	}()
	if answer := s.run(ctx, "isolation-off", args); answer.Outcome != Switched {
		return answer
	}
	if err := s.await(ctx, bots, true); err != nil {
		// The entries are written and the daemon has not taken them:
		// they are removed, which asks for nothing.
		if undone := s.run(context.WithoutCancel(ctx), "isolation-on", args); undone.Outcome != Switched {
			err = errors.Join(err, fmt.Errorf("the setting could not be taken back: %s %s", undone.Outcome, undone.Detail))
		}
		return IsolationSwitch{Outcome: SwitchFailed, Detail: err.Error()}
	}
	switched = true
	s.purge()
	return IsolationSwitch{Outcome: Switched}
}

// On isolates bots again, which asks for no password, and signs out and
// removes each one's own login (decision 23). Naming none only ends the
// old developer mode (decision 27).
func (s *IsolationSwitchService) On(ctx context.Context, bots []string) IsolationSwitch {
	s.one.Lock()
	defer s.one.Unlock()
	facts := make([]place.SwitchFacts, len(bots))
	args := make([]string, len(bots))
	for i, bot := range bots {
		var err error
		if facts[i], args[i], err = s.facts(ctx, bot); err != nil {
			return IsolationSwitch{Outcome: SwitchFailed, Bot: bot, Detail: err.Error()}
		}
	}
	if answer := s.run(ctx, "isolation-on", args); answer.Outcome != Switched {
		return answer
	}
	// The entries are gone, so what follows is done though the caller
	// left.
	ctx = context.WithoutCancel(ctx)
	answer := IsolationSwitch{Outcome: Switched}
	if err := s.await(ctx, bots, false); err != nil {
		answer = IsolationSwitch{Outcome: SwitchFailed, Detail: err.Error()}
	}
	for i, bot := range bots {
		if err := s.removeLogin(ctx, facts[i].Identity); err != nil {
			slog.ErrorContext(ctx, "a bot's own login was not removed", "bot", bot, "error", err)
			answer.LoginLeft = append(answer.LoginLeft, bot)
		}
	}
	return answer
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
		left, err := s.unended(ctx, bots)
		if err == nil && len(left) == 0 {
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
func (s *IsolationSwitchService) runningSeats(ctx context.Context) ([]string, error) {
	all, err := s.seats.List(ctx)
	if err != nil {
		return nil, err
	}
	var running []string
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
			running = append(running, r.Bot)
		}
	}
	return running, nil
}

// check answers the program's argument for each bot and the bots with a
// task in hand, or what refuses the switch.
func (s *IsolationSwitchService) check(ctx context.Context, bots []string) (args, busy []string, refused *IsolationSwitch) {
	for _, bot := range bots {
		facts, arg, err := s.facts(ctx, bot)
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
		if facts.Confined {
			return nil, nil, &IsolationSwitch{Outcome: SwitchNotAllowed, Bot: bot, Detail: notAllowedConfined}
		}
		if !facts.APIKey {
			signedIn, err := s.signedIn(ctx, facts)
			if err != nil {
				return nil, nil, &IsolationSwitch{Outcome: SwitchFailed, Bot: bot, Detail: err.Error()}
			}
			if !signedIn && facts.Harness != place.ClaudeCode {
				return nil, nil, &IsolationSwitch{Outcome: SwitchNoOwnSignIn, Bot: bot}
			}
			if !signedIn {
				return nil, nil, &IsolationSwitch{Outcome: SwitchNeedsSignIn, Bot: bot}
			}
		}
		args = append(args, arg)
		if facts.Busy {
			busy = append(busy, bot)
		}
	}
	return args, busy, nil
}

func (s *IsolationSwitchService) facts(ctx context.Context, bot string) (place.SwitchFacts, string, error) {
	ctx, cancel := context.WithTimeout(ctx, listWait)
	defer cancel()
	facts, err := s.place.SwitchFacts(ctx, bot)
	if err != nil {
		return facts, "", err
	}
	if facts.Identity == "" {
		return facts, "", errors.New("the daemon of this PC is too old to switch a bot's isolation")
	}
	name, err := s.name(ctx, bot)
	if err != nil {
		return facts, "", err
	}
	return facts, shown(name) + "=" + facts.Identity, nil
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
	ctx, cancel := context.WithTimeout(ctx, accountsWait)
	defer cancel()
	var failed []error
	for _, harness := range ownLoginEngines {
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
			return nil
		}
		select {
		case <-ctx.Done():
			return errors.Join(errors.New("the daemon has not switched the bot"), err)
		case <-time.After(s.look):
		}
	}
}
