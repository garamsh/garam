package permission

import (
	"context"
	"fmt"

	"github.com/garamsh/garam/garam-desktop/internal/orgpolicy"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

func (s *service) Check(
	ctx context.Context, principal string, action Action, resource string, about About,
) (Answer, error) {
	answer, err := s.check(ctx, principal, action, resource, about)
	if err != nil || answer == AnswerDeny || s.organizations == nil {
		return answer, err
	}
	denied, _, err := s.organizationDenies(ctx, principal, action, resource)
	if err != nil {
		return "", err
	}
	if denied {
		return AnswerDeny, nil
	}
	return answer, nil
}

// Denial implements Checker.
func (s *service) Denial(ctx context.Context, principal string, action Action, resource string) (string, error) {
	_, reason, err := s.organizationDenies(ctx, principal, action, resource)
	return reason, err
}

// organizationDenies asks the organization the principal is registered with,
// and answers whether one denies, with its reason.
func (s *service) organizationDenies(ctx context.Context, principal string, action Action, resource string) (bool, string, error) {
	kind, ok := organizationAction(action)
	if !ok || s.organizations == nil {
		return false, "", nil
	}
	from, err := s.participants.Resolve(ctx, principal)
	if err != nil {
		return false, "", fmt.Errorf("check %q: %w", principal, err)
	}
	d, err := s.organizations.Decide(ctx, from.ID, kind, resource)
	if err != nil {
		return false, "", fmt.Errorf("check the organization's decision on %q: %w", principal, err)
	}
	return d.Covered && !d.Allow, d.Reason, nil
}

// organizationAction is the action an organization decides for action,
// and false for one it decides none of.
func organizationAction(a Action) (orgpolicy.Action, bool) {
	switch a {
	case ActionToolCall:
		return orgpolicy.ToolCall, true
	case ActionSiteReach:
		return orgpolicy.SiteReach, true
	case ActionSecretUse:
		return orgpolicy.SecretUse, true
	}
	return "", false
}

// check applies the PC's own rules.
func (s *service) check(
	ctx context.Context, principal string, action Action, resource string, about About,
) (Answer, error) {
	if !action.valid() {
		return "", ErrAction
	}
	from, err := s.participants.Resolve(ctx, principal)
	if err != nil {
		return "", fmt.Errorf("check %q: %w", principal, err)
	}
	if action == ActionSiteReach {
		return AnswerAllow, nil
	}
	if action == ActionToolCall || action == ActionSecretUse {
		return s.granted(ctx, Grant{Principal: from.ID, Action: action, Resource: resource})
	}
	to, err := s.participants.Resolve(ctx, resource)
	if err != nil {
		return "", fmt.Errorf("check %q: %w", resource, err)
	}
	return s.send(ctx, from, action, to, about)
}

// send applies the rules of decision 12 to a chat, a mail or a wake, in
// their order: the first that matches decides.
func (s *service) send(
	ctx context.Context, from participant.Participant, action Action, to participant.Participant, about About,
) (Answer, error) {
	refused, err := s.registeredRefuses(ctx, from, to)
	if err != nil {
		return "", err
	}
	if refused {
		return AnswerDeny, nil
	}
	// 1
	if from.ID == participant.OwnerID {
		return AnswerAllow, nil
	}
	settings, err := s.repository.Settings(ctx)
	if err != nil {
		return "", err
	}
	// 2
	over, err := s.over(ctx, settings, from, action, to, about.Chain)
	if err != nil {
		return "", err
	}
	if over {
		return AnswerDeny, nil
	}
	// 3
	if to.ID == participant.OwnerID {
		return AnswerAllow, nil
	}
	// 4
	if !settings.BotToBot && from.Kind == participant.KindBot && to.Kind == participant.KindBot {
		return AnswerDeny, nil
	}
	// 5, 6 and 7
	for _, rule := range []func() (bool, error){
		func() (bool, error) { return s.replies(ctx, from.ID, to.ID, about.RepliedTo) },
		func() (bool, error) { return s.handsOn(ctx, from.ID, to.ID, about.HandOff) },
		func() (bool, error) { return s.inGroup(ctx, from.ID, to.ID) },
	} {
		allowed, err := rule()
		if err != nil {
			return "", err
		}
		if allowed {
			return AnswerAllow, nil
		}
	}
	// 8 and 9
	return s.granted(ctx, Grant{Principal: from.ID, Action: action, Resource: to.ID})
}

// over reports whether a mail is over its sender's limit, or a chat or
// a wake to a bot over its chain's.
func (s *service) over(
	ctx context.Context, settings Settings, from participant.Participant, action Action,
	to participant.Participant, chain Chain,
) (bool, error) {
	if action == ActionMailSend {
		sent, err := s.history.MailsSince(ctx, from.ID, s.now().Add(-mailWindow))
		if err != nil {
			return false, fmt.Errorf("count the mails of %q: %w", from.ID, err)
		}
		return sent >= settings.MailsPerHour, nil
	}
	if to.Kind != participant.KindBot {
		return false, nil
	}
	return chain.Depth+1 > settings.WakeDepth || chain.Wakes+1 > settings.Wakes, nil
}

func (s *service) replies(ctx context.Context, from, to, message string) (bool, error) {
	if message == "" {
		return false, nil
	}
	sender, replied, err := s.history.Received(ctx, from, message)
	if err != nil {
		return false, fmt.Errorf("read the message %q: %w", message, err)
	}
	return sender == to && !replied, nil
}

func (s *service) handsOn(ctx context.Context, from, to string, handOff HandOff) (bool, error) {
	if handOff.Owner == "" || handOff.NextOwner == "" {
		return false, nil
	}
	owner, err := s.participants.Resolve(ctx, handOff.Owner)
	if err != nil {
		return false, fmt.Errorf("check the owner %q: %w", handOff.Owner, err)
	}
	next, err := s.participants.Resolve(ctx, handOff.NextOwner)
	if err != nil {
		return false, fmt.Errorf("check the owner %q: %w", handOff.NextOwner, err)
	}
	return owner.ID == from && next.ID == to, nil
}

func (s *service) inGroup(ctx context.Context, from, to string) (bool, error) {
	// A lead is a member of its own group, which allows it nothing to
	// itself.
	if from == to {
		return false, nil
	}
	leads, err := s.participants.Leads(ctx, from, to)
	if err != nil || leads {
		return leads, err
	}
	return s.participants.Leads(ctx, to, from)
}

func (s *service) granted(ctx context.Context, g Grant) (Answer, error) {
	granted, err := s.repository.Granted(ctx, g)
	if err != nil {
		return "", err
	}
	if granted {
		return AnswerAllow, nil
	}
	return AnswerNeedsGrant, nil
}
