package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/garamsh/garam/garam-desktop/internal/connectors"
	"github.com/garamsh/garam/garam-desktop/internal/orgpolicy"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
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
	decisions    orgpolicy.Service
	connectors   connectors.Service
	secrets      secret.Service
}

// NewBotPermissionService returns the service over permissions, naming
// senders by participants and reading what the organization a bot is
// registered with decides of the connectors and secrets it is given from
// decisions.
func NewBotPermissionService(
	permissions permission.Service, participants participant.Service, decisions orgpolicy.Service,
	connected connectors.Service, secrets secret.Service,
) *BotPermissionService {
	return &BotPermissionService{
		permissions: permissions, participants: participants, decisions: decisions, connectors: connected, secrets: secrets,
	}
}

// OrganizationDecisions is what the organization a bot is registered with
// decides of what it does on this PC, over the PC's own rules (bot ADR
// 0080).
type OrganizationDecisions struct {
	orgpolicy.View
	// Labels name a connector or a secret by its identifier, for the
	// tab to show.
	Labels map[string]string `json:"labels"`
}

// Organizations asks the organization bot is registered with what it decides
// for each connector and secret the bot is given, each host of those
// secrets, and each of hosts, the sites its declaration reaches. An
// organization garam.sh cannot reach answers its last decision, with
// the time it was fetched.
func (s *BotPermissionService) Organizations(ctx context.Context, bot string, hosts []string) (OrganizationDecisions, error) {
	self, err := s.participants.Resolve(ctx, bot)
	if err != nil {
		return OrganizationDecisions{}, fmt.Errorf("read the organizations' decisions on %q: %w", bot, err)
	}
	given, err := s.connectors.List(ctx)
	if err != nil {
		return OrganizationDecisions{}, err
	}
	kept, err := s.secrets.List(ctx)
	if err != nil {
		return OrganizationDecisions{}, err
	}
	labels := map[string]string{}
	var checks []orgpolicy.Check
	add := func(action orgpolicy.Action, target string) {
		c := orgpolicy.Check{Action: action, Target: target}
		if !slices.Contains(checks, c) {
			checks = append(checks, c)
		}
	}
	for _, k := range given {
		if slices.Contains(k.Bots, self.ID) {
			add(orgpolicy.ToolCall, k.ID)
			labels[k.ID] = k.Name
		}
	}
	for _, k := range kept {
		if !slices.ContainsFunc(k.Uses, func(u secret.Use) bool { return u.Bot == self.ID }) {
			continue
		}
		add(orgpolicy.SecretUse, k.ID)
		labels[k.ID] = k.Name
		for _, site := range k.Sites {
			if host, _, _ := strings.Cut(site, ":"); host != "" && !strings.HasPrefix(host, "*") {
				add(orgpolicy.SiteReach, strings.ToLower(host))
			}
		}
	}
	for _, host := range hosts {
		add(orgpolicy.SiteReach, strings.ToLower(host))
	}
	view, err := s.decisions.View(ctx, self.ID, checks)
	if err != nil {
		return OrganizationDecisions{}, err
	}
	return OrganizationDecisions{View: view, Labels: labels}, nil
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
	// MailOnly says the sender is a bot, so its allow reaches the bot by
	// message alone: a bot's chat or wake to a bot is denied whatever it
	// holds (ADR-0321).
	MailOnly bool `json:"mailOnly"`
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
			MailOnly: p.Kind == participant.KindBot,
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
// A bot is allowed to mail alone, since its chat or wake to a bot is
// denied whatever it holds (ADR-0321). All are kept or none: a failure
// takes back the ones made.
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
	actions := reaching
	if from.Kind == participant.KindBot {
		actions = []permission.Action{permission.ActionMailSend}
	}
	var made []permission.Grant
	for _, action := range actions {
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
