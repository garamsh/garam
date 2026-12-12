package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
	"github.com/garamsh/garam/lib/errorx"
)

// BotPermissionService is what one bot's own permissions are on this
// PC: who holds a standing allow to chat with, mail or wake it, and
// which of the PC-wide limits stand over those allows. The hosts it may
// reach are its declaration's, which the Bots screen reads and writes
// through the place (bot ADR 0074).
type BotPermissionService struct {
	permissions  permission.Service
	participants participant.Service
}

// NewBotPermissionService returns the service over permissions, naming
// senders by participants.
func NewBotPermissionService(permissions permission.Service, participants participant.Service) *BotPermissionService {
	return &BotPermissionService{permissions: permissions, participants: participants}
}

// reaching are the actions a standing allow on a bot covers.
var reaching = []permission.Action{permission.ActionChatSend, permission.ActionMailSend, permission.ActionWake}

// Sender is one participant with a standing allow on the bot.
type Sender struct {
	ID   string           `json:"id"`
	Name string           `json:"name"`
	Kind participant.Kind `json:"kind"`
	// Actions are what the allow covers, in the order chat, mail, wake.
	Actions []permission.Action `json:"actions"`
	// BotToBotOff says the PC's bot-to-bot switch is off and the sender
	// is a bot, so none of its allows reaches the bot.
	BotToBotOff bool `json:"botToBotOff"`
}

// BotPermissions is what BotPermissionService answers for one bot.
type BotPermissions struct {
	// Senders hold a standing allow, in identifier order.
	Senders []Sender `json:"senders"`
	// Others are the participants that hold none and may be given one.
	Others []participant.Participant `json:"others"`
	// Limits are the PC-wide settings, which stand over every allow:
	// mails an hour and the wake chain's depth and size apply to a
	// sender whatever it holds.
	Limits permission.Settings `json:"limits"`
}

// Permissions answers who may reach the bot, and the PC-wide limits
// over them.
func (s *BotPermissionService) Permissions(ctx context.Context, bot string) (BotPermissions, error) {
	self, err := s.participants.Resolve(ctx, bot)
	if err != nil {
		return BotPermissions{}, fmt.Errorf("read the permissions of %q: %w", bot, err)
	}
	limits, err := s.permissions.Settings(ctx)
	if err != nil {
		return BotPermissions{}, err
	}
	held := map[string][]permission.Action{}
	for _, action := range reaching {
		principals, err := s.permissions.Principals(ctx, action, self.ID)
		if err != nil {
			return BotPermissions{}, fmt.Errorf("read who may %s %q: %w", action, bot, err)
		}
		for _, id := range principals {
			held[id] = append(held[id], action)
		}
	}
	everyone, err := s.participants.List(ctx)
	if err != nil {
		return BotPermissions{}, err
	}
	answer := BotPermissions{Senders: []Sender{}, Others: []participant.Participant{}, Limits: limits}
	for _, p := range everyone {
		if p.ID == self.ID || p.ID == participant.OwnerID {
			continue
		}
		actions, has := held[p.ID]
		if !has {
			answer.Others = append(answer.Others, p)
			continue
		}
		answer.Senders = append(answer.Senders, Sender{
			ID: p.ID, Name: p.Name, Kind: p.Kind, Actions: actions,
			BotToBotOff: !limits.BotToBot && p.Kind == participant.KindBot,
		})
	}
	slices.SortFunc(answer.Senders, func(a, b Sender) int { return strings.Compare(a.ID, b.ID) })
	return answer, nil
}

// ErrNotAllowable is an allow for the bot itself or for the owner,
// which a check never asks for and the screen could not take back.
var ErrNotAllowable = errorx.NewWithCode(errorx.KindInvalidArgument, "app.not-allowable",
	"the bot itself and the owner are not allowed", nil)

// Allow keeps a standing allow for sender to chat with, mail and wake
// the bot, which a mail waiting for the owner's answer no longer needs.
// All three are kept or none: a failure takes back the ones made.
func (s *BotPermissionService) Allow(ctx context.Context, bot, sender string) error {
	self, err := s.participants.Resolve(ctx, bot)
	if err != nil {
		return fmt.Errorf("allow on %q: %w", bot, err)
	}
	from, err := s.participants.Resolve(ctx, sender)
	if err != nil {
		return fmt.Errorf("allow %q: %w", sender, err)
	}
	if from.ID == self.ID || from.ID == participant.OwnerID {
		return ErrNotAllowable
	}
	var made []permission.Grant
	for _, action := range reaching {
		g := permission.Grant{Principal: from.ID, Action: action, Resource: self.ID}
		if err := s.permissions.Grant(ctx, g); err != nil {
			err = fmt.Errorf("allow %q to %s %q: %w", sender, action, bot, err)
			for _, done := range made {
				if undo := s.permissions.Revoke(ctx, done); undo != nil {
					err = errors.Join(err, fmt.Errorf("take back %s: %w", done.Action, undo))
				}
			}
			return err
		}
		made = append(made, g)
	}
	return nil
}

// TakeBack takes back every standing allow sender holds on the bot.
func (s *BotPermissionService) TakeBack(ctx context.Context, bot, sender string) error {
	for _, action := range reaching {
		if err := s.permissions.Revoke(ctx, permission.Grant{Principal: sender, Action: action, Resource: bot}); err != nil {
			return fmt.Errorf("take back %s of %q on %q: %w", action, sender, bot, err)
		}
	}
	return nil
}
