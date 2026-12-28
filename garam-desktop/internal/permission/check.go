package permission

import (
	"context"
	"fmt"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/orgpolicy"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

func (s *service) Check(
	ctx context.Context, principal string, action Action, resource string, about About,
) (Answer, error) {
	answer, _, err := s.CheckUntil(ctx, principal, action, resource, about)
	return answer, err
}

// CheckUntil implements Checker.
func (s *service) CheckUntil(
	ctx context.Context, principal string, action Action, resource string, about About,
) (Answer, time.Time, error) {
	answer, err := s.check(ctx, principal, action, resource, about)
	if err != nil || answer == AnswerDeny || s.organizations == nil {
		return answer, time.Time{}, err
	}
	d, err := s.organizationDecides(ctx, principal, action, resource)
	if err != nil {
		return "", time.Time{}, err
	}
	if d.Covered && !d.Allow {
		return AnswerDeny, time.Time{}, nil
	}
	return answer, d.Until, nil
}

// Denial implements Checker.
func (s *service) Denial(ctx context.Context, principal string, action Action, resource string) (string, error) {
	d, err := s.organizationDecides(ctx, principal, action, resource)
	return d.Reason, err
}

// organizationDecides asks the organization the principal is registered
// with, and answers a Decision that covers nothing where there is none.
func (s *service) organizationDecides(ctx context.Context, principal string, action Action, resource string) (orgpolicy.Decision, error) {
	kind, ok := organizationAction(action)
	if !ok || s.organizations == nil {
		return orgpolicy.Decision{}, nil
	}
	from, err := s.participants.Resolve(ctx, principal)
	if err != nil {
		return orgpolicy.Decision{}, fmt.Errorf("check %q: %w", principal, err)
	}
	d, err := s.organizations.Decide(ctx, from.ID, kind, resource)
	if err != nil {
		return orgpolicy.Decision{}, fmt.Errorf("check the organization's decision on %q: %w", principal, err)
	}
	return d, nil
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
		refused, err := s.withheld(ctx, from.ID, action, resource)
		if err != nil {
			return "", err
		}
		if refused {
			return AnswerDeny, nil
		}
		return s.granted(ctx, Grant{Principal: from.ID, Action: action, Resource: resource})
	}
	to, err := s.participants.Resolve(ctx, resource)
	if err != nil {
		return "", fmt.Errorf("check %q: %w", resource, err)
	}
	return s.send(ctx, from, action, to, about)
}

// send applies the rules of decision 12 to a chat, a mail or a wake, in
// their order: the first that matches decides. A chat is between a
// person and a bot and bots message each other, so a bot's chat or wake
// to a bot is denied. Its letter to another bot of the owner's on this
// PC goes with no allow (ADR-0453), and what else it sends one is the
// owner's grant alone.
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
	// A letter from a bot to a bot has its own limit, at rule 4, which
	// keeps it and does not deny it.
	letter := about.Letter && action == ActionMailSend &&
		from.Kind == participant.KindBot && to.Kind == participant.KindBot
	if !letter {
		over, err := s.over(ctx, settings, from, action, to, about.Chain)
		if err != nil {
			return "", err
		}
		if over {
			return AnswerDeny, nil
		}
	}
	// 3
	if to.ID == participant.OwnerID {
		return AnswerAllow, nil
	}
	// 4
	if from.Kind == participant.KindBot && to.Kind == participant.KindBot {
		if action != ActionMailSend {
			return AnswerDeny, nil
		}
		free, unsure, err := s.letterGoes(ctx, from.ID, to.ID, about)
		if err != nil {
			return "", err
		}
		answer := AnswerAllow
		if !free {
			answer, err = s.granted(ctx, Grant{Principal: from.ID, Action: action, Resource: to.ID})
		}
		// The list of who may ask the recipient stands for the grant.
		if err == nil && answer == AnswerNeedsGrant {
			chosen, failed := s.asker(ctx, from.ID, to.ID, about)
			if failed != nil {
				return "", failed
			}
			if chosen {
				return s.letterPaced(ctx, from.ID, letter, AnswerAllow)
			}
		}
		if err == nil && answer == AnswerNeedsGrant && unsure && about.Waited {
			return AnswerWait, nil
		}
		if err != nil {
			return answer, err
		}
		return s.letterPaced(ctx, from.ID, letter, answer)
	}
	// 5 and 7, which allow only what goes to a person; the hand-off
	// rule, 6, retired with the hub's products (ADR-0275)
	for _, rule := range []func() (bool, error){
		func() (bool, error) { return s.replies(ctx, from.ID, to.ID, about.RepliedTo) },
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

// letterPaced is answer of what a bot sends another: a letter is paced,
// one that asks the owner too, so that no bot piles requests on them past
// its hour.
func (s *service) letterPaced(ctx context.Context, from string, letter bool, answer Answer) (Answer, error) {
	if !letter {
		return answer, nil
	}
	return s.paced(ctx, from, answer)
}

// paced is answer, and AnswerWait where the bot from has sent the
// owner's other bots as many letters as an hour takes.
func (s *service) paced(ctx context.Context, from string, answer Answer) (Answer, error) {
	sent, err := s.history.LettersSince(ctx, from, s.now().Add(-mailWindow))
	if err != nil {
		return "", fmt.Errorf("count the letters of %q: %w", from, err)
	}
	if sent >= LettersPerHour {
		return AnswerWait, nil
	}
	return answer, nil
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
