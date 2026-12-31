package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"strings"

	"github.com/garamsh/garam/garam-desktop/internal/engine"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/lib/errorx"
)

// SeatPlace is what a seat's bot asks of the place.
type SeatPlace interface {
	Describe(ctx context.Context, name string) (place.Described, error)
	SetSoul(ctx context.Context, name, soul string) error
	EngineAccounts(ctx context.Context, harness string) ([]place.EngineAccount, error)
	SetAccounts(ctx context.Context, name string, accounts []string) error
	Daemon(ctx context.Context) (place.DaemonStatus, error)
	StartOwed(ctx context.Context, name string) error
	RequireSandbox(ctx context.Context, name string) error
	Isolation(ctx context.Context, name string) (string, error)
}

var _ SeatPlace = (*place.Client)(nil)

// seatEngines are the engines a seat's bot runs on: those whose login
// lies apart from their records, in a folder the PC's daemon keeps for
// each account (ADR-0394 decision 8).
var seatEngines = []string{"claude-code", "codex"}

// seatPC is this PC as a seat names it.
func seatPC(id string) registeredbot.PC {
	name, err := os.Hostname()
	if err != nil || name == "" {
		name = "PC"
	}
	if r := []rune(name); len(r) > 128 {
		name = string(r[:128])
	}
	return registeredbot.PC{ID: id, Name: name}
}

// RequireSandbox implements registeredbot.Hub. A bot the daemon holds no
// more runs nowhere.
func (h registeredHub) RequireSandbox(ctx context.Context, bot string) error {
	if h.seats == nil {
		return nil
	}
	err := h.seats.RequireSandbox(ctx, bot)
	if errors.Is(err, place.ErrNotFound) {
		return nil
	}
	if errors.Is(err, place.ErrBotBusy) {
		return fmt.Errorf("%w: %w", registeredbot.ErrBotBusy, err)
	}
	return err
}

// DeveloperMode implements registeredbot.Hub. A daemon that cannot be
// read leaves it unknown.
func (h registeredHub) DeveloperMode(ctx context.Context) (on, known bool) {
	daemon, known := h.daemon(ctx)
	return daemon.DeveloperMode, known
}

// daemon is what the daemon says, and whether it says how it runs bots.
func (h registeredHub) daemon(ctx context.Context) (place.DaemonStatus, bool) {
	if h.seats == nil {
		return place.DaemonStatus{}, false
	}
	ctx, cancel := context.WithTimeout(ctx, listWait)
	defer cancel()
	daemon, err := h.seats.Daemon(ctx)
	if err != nil {
		slog.WarnContext(ctx, "the daemon did not say whether it runs bots with no sandbox", "error", err)
		return place.DaemonStatus{}, false
	}
	return daemon, daemon.DeveloperModeKnown
}

// unisolatedBots says whether a bot of this PC runs with no sandbox, and
// is an error where that cannot be told. It is nil on a PC with no daemon.
func unisolatedBots(seats SeatPlace) func(ctx context.Context, bot string) (bool, error) {
	if seats == nil {
		return nil
	}
	isolated := isolatedBots(seats)
	return func(ctx context.Context, bot string) (bool, error) {
		on, known := isolated(ctx, bot)
		if !known {
			return false, errIsolationUnknown
		}
		return !on, nil
	}
}

// namedUnisolated is unisolatedBots that also says whether the daemon
// names the bot itself, and does not only run every bot so in developer
// mode.
func namedUnisolated(seats SeatPlace) func(ctx context.Context, bot string) (unisolated, named bool, err error) {
	if seats == nil {
		return nil
	}
	return func(ctx context.Context, bot string) (bool, bool, error) {
		daemon, known := registeredHub{seats: seats}.daemon(ctx)
		if !known {
			return false, false, errIsolationUnknown
		}
		return daemon.Unsandboxed(bot), slices.Contains(daemon.Unisolated, bot), nil
	}
}

// isolationOf says how a bot's isolation stands. It is nil on a PC with
// no daemon.
func isolationOf(seats SeatPlace) func(ctx context.Context, bot string) (string, error) {
	if seats == nil {
		return nil
	}
	return func(ctx context.Context, bot string) (string, error) {
		ctx, cancel := context.WithTimeout(ctx, listWait)
		defer cancel()
		now, err := seats.Isolation(ctx, bot)
		if errors.Is(err, place.ErrSwitchUnstated) {
			err = fmt.Errorf("%w: %w", message.ErrIsolationUnstated, err)
		}
		return now, err
	}
}

// isolatedBots says whether a bot of this PC runs isolated now, each by
// its own (ADR-0451 decision 26). A daemon that cannot be read, or that
// does not say, leaves it unknown, which counts as not (ADR-0453).
func isolatedBots(seats SeatPlace) func(ctx context.Context, bot string) (on, known bool) {
	return func(ctx context.Context, bot string) (bool, bool) {
		daemon, known := registeredHub{seats: seats}.daemon(ctx)
		return known && !daemon.Unsandboxed(bot), known
	}
}

// OldDaemon implements registeredbot.Hub.
func (h registeredHub) OldDaemon(ctx context.Context) bool {
	if h.seats == nil {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, listWait)
	defer cancel()
	daemon, err := h.seats.Daemon(ctx)
	return err == nil && !daemon.KeepsSandboxed
}

// StartOwed implements registeredbot.Hub.
func (h registeredHub) StartOwed(ctx context.Context, bot string) error {
	if h.seats == nil {
		return nil
	}
	if err := h.seats.StartOwed(ctx, bot); !errors.Is(err, place.ErrNotFound) {
		return err
	}
	return nil
}

// Settle implements registeredbot.Hub.
func (h registeredHub) Settle(ctx context.Context, c registeredbot.Choice) (registeredbot.Choice, error) {
	if c.Personal != "" {
		personal, err := h.participant(ctx, c.Personal)
		if err != nil {
			return c, err
		}
		if personal.Kind != participant.KindBot {
			return c, registeredbot.ErrPersonal
		}
		if c.Engine == "" {
			c.Engine = personal.Harness
		}
		if c.Model == "" && c.Engine == personal.Harness && h.seats != nil {
			held, err := h.seats.Describe(ctx, c.Personal)
			if err != nil {
				return c, errorx.Wrap(err, "read the engine of your bot")
			}
			c.Model = held.Settings.Definition.Model
		}
	}
	if c.Engine == "" {
		c.Engine = engine.Default
	}
	runsOn, err := engine.Lookup(c.Engine)
	if err != nil {
		return c, err
	}
	if !slices.Contains(seatEngines, c.Engine) {
		return c, registeredbot.ErrSeatEngine
	}
	if !runsOn.HasModel(c.Model) {
		return c, engine.ErrUnknownModel
	}
	// An account the PC does not hold is refused before garam is told
	// anything, since no bot could be made on it.
	if c.Account != "" && h.seats != nil {
		accounts, err := h.seats.EngineAccounts(ctx, c.Engine)
		if err != nil {
			return c, errorx.Wrap(err, "read the accounts of the engine")
		}
		if !slices.ContainsFunc(accounts, func(a place.EngineAccount) bool { return a.ID == c.Account }) {
			return c, errorx.New(errorx.KindNotFound, "this PC has no such account of the engine")
		}
	}
	return c, nil
}

// Chosen implements registeredbot.Hub. The account is not among what
// garam is told.
func (h registeredHub) Chosen(ctx context.Context, c registeredbot.Choice) (registeredbot.AI, string, error) {
	runsOn, err := engine.Lookup(c.Engine)
	if err != nil {
		return registeredbot.AI{}, "", err
	}
	isolation := "on_this_pc"
	if h.isolation != nil {
		kind := participant.WorkspaceKind(c.WorkspaceKind)
		if kind == "" {
			if kind, err = h.participants.WorkspaceDefault(ctx); err != nil {
				return registeredbot.AI{}, "", err
			}
		}
		isolation = h.isolation(ctx, kind)
	}
	return registeredbot.AI{Engine: c.Engine, Company: runsOn.Company, Model: c.Model}, isolation, nil
}

// CreateSeatBot implements registeredbot.Hub.
func (h registeredHub) CreateSeatBot(ctx context.Context, b registeredbot.SeatBot) (string, error) {
	look := ""
	if b.Personal != "" {
		// A personal bot deleted since it was chosen lends no look.
		if personal, err := h.participant(ctx, b.Personal); err == nil {
			look = personal.Look
		}
	}
	id := seatBotID(b.Name, b.Key)
	bot, err := h.participants.CreateBot(ctx, participant.NewBot{
		ID: id, Name: b.Name, Role: RegisteredBotRole, SOUL: b.SOUL, Harness: b.Engine, Model: b.Model,
		WorkspaceKind: participant.WorkspaceKind(b.WorkspaceKind), Look: look, Sandboxed: true,
	})
	if errors.Is(err, participant.ErrTaken) {
		// An earlier try made it and stopped before it was kept.
		bot, err = h.madeBefore(ctx, id)
	}
	if err != nil {
		return "", err
	}
	if h.seats == nil {
		return bot.ID, nil
	}
	err = h.seats.RequireSandbox(ctx, bot.ID)
	if err != nil {
		err = errorx.Wrap(err, "keep the bot in a sandbox")
	} else if b.Account != "" {
		if err = h.seats.SetAccounts(ctx, bot.ID, []string{b.Account}); err != nil {
			err = errorx.Wrap(err, "put the bot on the chosen account")
		}
	}
	if err != nil {
		// A bot that may run with no sandbox, or on another account than
		// the chosen one, is not kept.
		if gone := h.participants.Retire(ctx, bot.ID); gone != nil {
			slog.WarnContext(ctx, "a bot made for a seat could not be removed", "bot", bot.ID, "error", gone)
		} else {
			err = errors.Join(err, registeredbot.ErrBotGone)
		}
		return "", err
	}
	return bot.ID, nil
}

// seatBotID is the identifier of the bot of one choice for a seat.
func seatBotID(name, key string) string {
	suffix := "-" + strings.ToLower(key[:min(len(key), 8)])
	base := participant.Slug(name, "bot")
	base = strings.TrimRight(base[:min(len(base), participant.IDMax-len(suffix))], "-")
	return base + suffix
}

// madeBefore is the bot an earlier try made under id. A creation it cut
// short is finished first, and a bot deleted since is ErrBotGone.
func (h registeredHub) madeBefore(ctx context.Context, id string) (participant.Participant, error) {
	if h.seats == nil {
		return participant.Participant{}, registeredbot.ErrBotGone
	}
	if err := h.participants.Repair(ctx); err != nil {
		return participant.Participant{}, err
	}
	if _, err := h.seats.Describe(ctx, id); errors.Is(err, place.ErrNotFound) {
		return participant.Participant{}, registeredbot.ErrBotGone
	} else if err != nil {
		return participant.Participant{}, err
	}
	return h.participant(ctx, id)
}

// Rename implements registeredbot.Hub.
func (h registeredHub) Rename(ctx context.Context, bot, name string) error {
	return h.participants.Rename(ctx, bot, name)
}

// SetSOUL implements registeredbot.Hub. The write waits for the bot's
// current task to end, so it runs on its own and the next look finds it
// done.
func (h registeredHub) SetSOUL(ctx context.Context, bot, soul string) error {
	if h.seats == nil {
		return nil
	}
	held, err := h.seats.Describe(ctx, bot)
	if err != nil {
		return err
	}
	if held.Settings.Definition.Soul == soul {
		return nil
	}
	if _, running := h.writing.LoadOrStore(bot, true); !running {
		ctx := context.WithoutCancel(ctx)
		go func() {
			defer h.writing.Delete(bot)
			if err := h.seats.SetSoul(ctx, bot, soul); err != nil {
				slog.WarnContext(ctx, "a seat's bot did not take its accepted instructions", "bot", bot, "error", err)
			}
		}()
	}
	return registeredbot.ErrPending
}

func (h registeredHub) participant(ctx context.Context, id string) (participant.Participant, error) {
	all, err := h.participants.List(ctx)
	if err != nil {
		return participant.Participant{}, err
	}
	i := slices.IndexFunc(all, func(p participant.Participant) bool { return p.ID == id })
	if i < 0 {
		return participant.Participant{}, participant.ErrUnknown
	}
	return all[i], nil
}

// SeenWithheld forgets, of what was taken from the bot of the
// registration id, what the owner was shown.
func (s *RegisteredBotService) SeenWithheld(ctx context.Context, id string, shown []registeredbot.Given) error {
	return s.registered.SeenWithheld(ctx, id, shown)
}

// Seats answers the seats that wait on the owner or hold their bot.
func (s *RegisteredBotService) Seats(ctx context.Context) ([]registeredbot.SeatView, error) {
	return s.registered.Seats(ctx)
}

// AcceptSeat fills the seat of the organization's request, read at
// version, on this PC.
func (s *RegisteredBotService) AcceptSeat(ctx context.Context, org, request string, version int, c registeredbot.Choice) error {
	return s.registered.Accept(ctx, org, request, version, c)
}

// DeclineSeat declines the organization's request.
func (s *RegisteredBotService) DeclineSeat(ctx context.Context, org, request string, version int) error {
	return s.registered.Decline(ctx, org, request, version)
}

// ApplyForSeat applies for an open seat, or for a new one.
func (s *RegisteredBotService) ApplyForSeat(ctx context.Context, org string, a registeredbot.Application) error {
	return s.registered.Apply(ctx, org, a)
}

// WithdrawSeatApplication takes an application back.
func (s *RegisteredBotService) WithdrawSeatApplication(ctx context.Context, org, request string, version int) error {
	return s.registered.Withdraw(ctx, org, request, version)
}

// AcceptSeatTerms accepts a filled seat's later instructions.
func (s *RegisteredBotService) AcceptSeatTerms(ctx context.Context, org, seat string, version int) error {
	return s.registered.AcceptTerms(ctx, org, seat, version)
}

// DeclineSeatTerms declines them.
func (s *RegisteredBotService) DeclineSeatTerms(ctx context.Context, org, seat string, version int) error {
	return s.registered.DeclineTerms(ctx, org, seat, version)
}

// BringSeatBot has the bot of a filled seat run on this PC.
func (s *RegisteredBotService) BringSeatBot(ctx context.Context, org, seat string, c registeredbot.Choice) error {
	return s.registered.Bring(ctx, org, seat, c)
}

// RemoveFromSeat takes the bot out of its seat. It stays on this PC.
func (s *RegisteredBotService) RemoveFromSeat(ctx context.Context, org, seat string) error {
	return s.registered.Remove(ctx, org, seat)
}
