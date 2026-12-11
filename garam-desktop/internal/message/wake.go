package message

import (
	"context"
	"errors"
	"fmt"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
	"github.com/garamsh/garam/lib/errorx"
)

// Wake implements Service. It is checked as permission.ActionWake with
// the hand-off as its context, and kept in the step that decides it, as
// a send is.
func (s *service) Wake(ctx context.Context, w Wake) (Woken, error) {
	s.deciding.Lock()
	defer s.deciding.Unlock()

	kept, err := s.repository.Message(ctx, w.ID)
	if err == nil {
		return s.outcome(ctx, kept)
	}
	if !errors.Is(err, ErrUnknown) {
		return "", err
	}

	if !s.Fits(w.Text) {
		return "", ErrBody
	}
	actor, err := s.participants.Resolve(ctx, w.Actor)
	if err != nil {
		return "", errorx.Wrap(err, fmt.Sprintf("find the actor %q", w.Actor))
	}
	if actor.ID != w.Actor {
		return "", ErrSender
	}
	recipient, err := s.participants.Resolve(ctx, w.To)
	if err != nil {
		return "", errorx.Wrap(err, fmt.Sprintf("find the next owner %q", w.To))
	}
	if recipient.ID == actor.ID {
		return WokenNobody, nil
	}

	m := Message{
		ID: w.ID, Kind: KindChat, Sender: actor.ID, Recipient: recipient.ID, Body: w.Text,
		SentAt: s.now().UTC(), State: StateSent, Chain: w.ID, Item: w.Item,
	}
	if recipient.ID != w.To {
		m.Group = w.To
	}
	if err := s.chain(ctx, &m, actor, w.Task); err != nil {
		return "", err
	}
	about, err := s.about(ctx, m)
	if err != nil {
		return "", err
	}
	about.HandOff = permission.HandOff{Owner: w.From, NextOwner: w.To}
	answer, err := s.permission.Check(ctx, actor.ID, permission.ActionWake, recipient.ID, about)
	if err != nil {
		return "", errorx.Wrap(err, fmt.Sprintf("check the wake of %q", recipient.ID))
	}
	bot := ""
	switch answer {
	case permission.AnswerAllow:
		bot = woken(m, recipient)
	case permission.AnswerNeedsGrant:
		m.State = StateHeld
	default:
		m.State = StateRefused
	}
	if err := s.repository.Add(ctx, m, bot); err != nil {
		return "", err
	}
	return came(m, recipient), nil
}

// chain puts the wake m in its actor's chain. The owner's starts one. A
// bot's is in the task it names, one deeper, which may have ended since
// the hand-off: a wake asked again at the next start keeps the chain
// the first ask had.
func (s *service) chain(ctx context.Context, m *Message, actor participant.Participant, task string) error {
	if actor.ID == participant.OwnerID {
		return nil
	}
	given, err := s.repository.Message(ctx, task)
	if err != nil && !errors.Is(err, ErrUnknown) {
		return err
	}
	if err != nil || given.Recipient != actor.ID || given.Kind != KindChat || given.State != StateSent ||
		given.Result {
		return errorx.Wrap(ErrNoTask, fmt.Sprintf("hand on from %q's task %q", actor.ID, task))
	}
	m.Chain, m.Depth = given.Chain, given.Depth+1
	return nil
}

// Outcome implements Service.
func (s *service) Outcome(ctx context.Context, id string) (Woken, error) {
	kept, err := s.repository.Message(ctx, id)
	if err != nil {
		return "", err
	}
	return s.outcome(ctx, kept)
}

// RefuseHandOffs implements Service.
func (s *service) RefuseHandOffs(ctx context.Context, items []string) error {
	s.deciding.Lock()
	defer s.deciding.Unlock()

	return s.repository.RefuseHandOffs(ctx, items)
}

// outcome is what the kept wake m has come to.
func (s *service) outcome(ctx context.Context, m Message) (Woken, error) {
	recipient, err := s.participants.Resolve(ctx, m.Recipient)
	if err != nil {
		return "", errorx.Wrap(err, fmt.Sprintf("find the recipient %q", m.Recipient))
	}
	return came(m, recipient), nil
}

// came is what the kept wake m to recipient came to.
func came(m Message, recipient participant.Participant) Woken {
	switch m.State {
	case StateHeld:
		return WokenHeld
	case StateRefused:
		return WokenDenied
	}
	if recipient.Kind == participant.KindBot {
		return WokenTask
	}
	return WokenNotified
}
