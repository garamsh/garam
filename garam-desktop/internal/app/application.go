package app

import (
	"context"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/lib/errorx"
)

// A bot of the owner's asks the owner to apply for a seat in an
// organization, and the owner sends it from the Inbox with the
// instructions in view (ADR-0394 decision 5). Nothing reaches the
// organization before the owner's choice: the ask carries the
// application, and the register choice sends it through the page's own
// RegisteredBotService.ApplyForSeat.

// Souls reads the SOUL of one of the place's bots. *place.Client is it.
type Souls interface {
	Describe(ctx context.Context, name string) (place.Described, error)
}

// applicationAsks makes the owner's ask to send an application.
type applicationAsks struct {
	messages      message.Service
	organizations interface {
		IDs(ctx context.Context) ([]string, error)
	}
	registered registeredBots
	souls      Souls
}

var _ bottool.Applications = applicationAsks{}

var (
	errNotJoined = errorx.New(errorx.KindFailedPrecondition, "the owner has not joined that organization")
	errNotOwn    = errorx.New(errorx.KindFailedPrecondition,
		"that bot is registered with an organization, so it is not the owner's to apply with")
	errNoSouls = errorx.New(errorx.KindUnavailable, "the place's daemon is not running on this PC")
)

// Ask implements bottool.Applications.
func (a applicationAsks) Ask(
	ctx context.Context, caller, organization, bot, name, instructions string,
) (message.Ask, error) {
	joined, err := a.organizations.IDs(ctx)
	if err != nil {
		return message.Ask{}, err
	}
	if !slices.Contains(joined, organization) {
		return message.Ask{}, errNotJoined
	}
	registered, err := a.registered.Registered(ctx, bot)
	if err != nil {
		return message.Ask{}, err
	}
	if registered {
		return message.Ask{}, errNotOwn
	}
	if strings.TrimSpace(instructions) == "" {
		if a.souls == nil {
			return message.Ask{}, errNoSouls
		}
		described, err := a.souls.Describe(ctx, bot)
		if err != nil {
			return message.Ask{}, errorx.Wrap(err, "read the bot's SOUL")
		}
		instructions = described.Settings.Definition.Apart(participant.MemoryNote).Soul
	}
	return a.messages.AskToRegister(ctx, caller, message.Offer{
		Organization: organization, Bot: bot, Name: name, SOUL: instructions,
	})
}

// Applications sends the applications the owner confirms in the Inbox
// through the registered bots' service, once the page's service is
// made: until then, an answer that sends one is refused and the ask
// stays open.
type Applications struct {
	through atomic.Pointer[RegisteredBotService]
}

var _ message.Registrar = (*Applications)(nil)

// Through has the applications sent by s.
func (a *Applications) Through(s *RegisteredBotService) { a.through.Store(s) }

// Register implements message.Registrar: it applies for a new seat by
// the name and instructions the owner read.
func (a *Applications) Register(ctx context.Context, o message.Offer) error {
	s := a.through.Load()
	if s == nil {
		return errorx.New(errorx.KindUnavailable, "the registered bots are not ready")
	}
	return s.ApplyForSeat(ctx, o.Organization, registeredbot.Application{Name: o.Name, Instructions: o.SOUL})
}

// soulsOf is the daemon as Souls, or none where no daemon runs, so a
// nil client is never called.
func soulsOf(daemon *place.Client) Souls {
	if daemon == nil {
		return nil
	}
	return daemon
}
