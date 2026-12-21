package app

import (
	"context"
	"fmt"
	"log/slog"
	"slices"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/lib/errorx"
)

// PersonalBotService is what the page does with the personal bots this
// PC runs: whether garam answers for each, and switching it on or off.
// It also keeps garam's record of them as bots are made and deleted:
// garam holds the GRN, so this PC keeps no record of its own.
type PersonalBotService struct {
	personal personalBots
}

// NewPersonalBotService returns the service over the bots of the
// place, the registrations that make some of them an organization's,
// and garam as the person's account holds their bots.
func NewPersonalBotService(bots localBots, registered registeredbot.Service, identity botIdentity) *PersonalBotService {
	return &PersonalBotService{personal: personalBots{
		bots: bots, registered: registered, account: identity, log: slog.Default().With("component", "personal-bots"),
	}}
}

// PersonalBotSwitch is whether garam answers for a personal bot.
type PersonalBotSwitch struct {
	// Declared says garam holds the bot. A bot made while signed out is
	// declared when the PC next binds the bots.
	Declared bool `json:"declared"`
	// On says garam answers for the bot; false is switched off.
	On bool `json:"on"`
}

var errAmbiguous = errorx.New(errorx.KindFailedPrecondition, "garam holds two bots of this name")

// Switch reads whether garam answers for the personal bot name.
func (s *PersonalBotService) Switch(ctx context.Context, name string) (PersonalBotSwitch, error) {
	held, err := s.personal.account.PersonalBots(ctx)
	if err != nil {
		return PersonalBotSwitch{}, err
	}
	record, found, err := recordOf(held, name)
	if err != nil || !found {
		return PersonalBotSwitch{}, err
	}
	return PersonalBotSwitch{Declared: true, On: !record.Off}, nil
}

// SetOn switches the personal bot name on or off and answers it as
// garam now holds it. A bot garam holds none of is declared first, so
// the switch is never lost.
func (s *PersonalBotService) SetOn(ctx context.Context, name string, on bool) (PersonalBotSwitch, error) {
	held, err := s.personal.account.PersonalBots(ctx)
	if err != nil {
		return PersonalBotSwitch{}, err
	}
	record, found, err := recordOf(held, name)
	if err != nil {
		return PersonalBotSwitch{}, err
	}
	if !found {
		local, err := s.personal.names(ctx)
		if err != nil {
			return PersonalBotSwitch{}, err
		}
		if !slices.Contains(local, name) {
			return PersonalBotSwitch{}, errorx.New(errorx.KindNotFound, "no personal bot of this name")
		}
		grn, err := s.personal.account.DeclarePersonalBot(ctx, name)
		if err != nil {
			return PersonalBotSwitch{}, err
		}
		record = account.PersonalBot{Name: name, GRN: grn}
	}
	switched, err := s.personal.account.SwitchPersonalBot(ctx, record.GRN, on)
	if err != nil {
		return PersonalBotSwitch{}, err
	}
	return PersonalBotSwitch{Declared: true, On: !switched.Off}, nil
}

// recordOf is the record garam holds for name. Two records of one name
// are two bots, so neither is picked.
func recordOf(held []account.PersonalBot, name string) (account.PersonalBot, bool, error) {
	var found []account.PersonalBot
	for _, b := range held {
		if b.Name == name {
			found = append(found, b)
		}
	}
	switch len(found) {
	case 0:
		return account.PersonalBot{}, false, nil
	case 1:
		return found[0], true, nil
	}
	return account.PersonalBot{}, false, fmt.Errorf("%q: %w", name, errAmbiguous)
}

// personalRecord is how the page's services keep garam's record of the
// personal bots as they are made and deleted. A call that fails leaves
// the bot made or deleted: garam's record is put right at the next
// bind, which declares the bots garam holds none for.
type personalRecord interface {
	// made has garam hold the bot name just made, unless it holds one
	// of that name already, whose GRN the bot then takes.
	made(ctx context.Context, name string)
	// isPersonal says whether name is a personal bot, which only a bot
	// not yet deleted can be told by.
	isPersonal(ctx context.Context, name string) bool
	// deleted deletes garam's record of the personal bot name that was
	// deleted.
	deleted(ctx context.Context, name string)
}

var _ personalRecord = (*PersonalBotService)(nil)

func (s *PersonalBotService) made(ctx context.Context, name string) {
	if !s.isPersonal(ctx, name) {
		return
	}
	held, err := s.personal.account.PersonalBots(ctx)
	if err != nil {
		s.warn(ctx, "a personal bot was not declared as it was made", name, err)
		return
	}
	_, found, err := recordOf(held, name)
	if err != nil {
		s.warn(ctx, "a personal bot was not declared as it was made", name, err)
		return
	}
	if found {
		return
	}
	if _, err := s.personal.account.DeclarePersonalBot(ctx, name); err != nil {
		s.warn(ctx, "a personal bot was not declared as it was made", name, err)
	}
}

func (s *PersonalBotService) isPersonal(ctx context.Context, name string) bool {
	names, err := s.personal.names(ctx)
	if err != nil {
		s.warn(ctx, "the personal bots were not read", name, err)
		return false
	}
	return slices.Contains(names, name)
}

func (s *PersonalBotService) deleted(ctx context.Context, name string) {
	held, err := s.personal.account.PersonalBots(ctx)
	if err != nil {
		s.warn(ctx, "a personal bot's declaration was not deleted with it", name, err)
		return
	}
	record, found, err := recordOf(held, name)
	if err != nil {
		s.warn(ctx, "a personal bot's declaration was not deleted with it", name, err)
		return
	}
	if !found {
		return
	}
	if err := s.personal.account.DeletePersonalBot(ctx, record.GRN); err != nil {
		s.warn(ctx, "a personal bot's declaration was not deleted with it", name, err)
	}
}

// warn logs a failure to keep garam's record, except for a PC signed
// out, which holds no record to keep.
func (s *PersonalBotService) warn(ctx context.Context, what, name string, err error) {
	if errorx.IsKind(err, errorx.KindUnauthenticated) {
		return
	}
	s.personal.log.WarnContext(ctx, what, "bot", name, "error", err)
}
