package app

import (
	"context"
	"slices"

	cardask "github.com/garamsh/garam/garam-desktop/internal/ask"
	"github.com/garamsh/garam/garam-desktop/internal/botaccess"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/connectors"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/lib/card"
	"github.com/garamsh/garam/lib/errorx"
)

// cardWorld is what a card points at, kept by the rest of the hub.
type cardWorld struct {
	participants participant.Service
	messages     message.Repository
	restricted   bottool.Restricted
	contacts     bottool.Contacts
	connectors   connectors.Service
	held         *bottool.HeldTasks
	tasks        *document.TaskService
}

var _ cardask.World = cardWorld{}

// Contacts implements cardask.World.
func (w cardWorld) Contacts(ctx context.Context, bot string) (map[string]string, error) {
	return bottool.Reachable(ctx, w.participants, nil, w.restricted, w.contacts, bot)
}

// Name implements cardask.World.
func (w cardWorld) Name(ctx context.Context, id string) (string, error) {
	p, err := w.participants.Resolve(ctx, id)
	if err != nil {
		return "", err
	}
	return p.Name, nil
}

// Connector implements cardask.World.
func (w cardWorld) Connector(ctx context.Context, id string) (string, bool, error) {
	all, err := w.connectors.List(ctx)
	if err != nil {
		return "", false, err
	}
	for _, c := range all {
		if c.ID == id {
			return c.Name, true, nil
		}
	}
	return "", false, nil
}

// Held implements cardask.World. One that is being sent, or may have been,
// no longer waits.
func (w cardWorld) Held(ctx context.Context, ref cardask.Ref, id string) (cardask.Held, bool, error) {
	if w.held == nil {
		return cardask.Held{}, false, nil
	}
	var to []string
	var out cardask.Held
	switch ref {
	case cardask.RefHeldTask:
		all, err := w.held.List(ctx)
		if err != nil {
			return cardask.Held{}, false, err
		}
		i := slices.IndexFunc(all, func(t bottool.HeldTask) bool { return t.ID == id && t.State == bottool.TaskHeld })
		if i < 0 {
			return cardask.Held{}, false, nil
		}
		t := all[i]
		to, out = []string{t.To}, cardask.Held{Title: t.Title, Body: t.Body}
		if t.Question != nil {
			out.Body += "\n" + t.Question.Text
		}
	case cardask.RefHeldComment:
		all, err := w.held.Comments(ctx)
		if err != nil {
			return cardask.Held{}, false, err
		}
		i := slices.IndexFunc(all, func(c bottool.HeldComment) bool { return c.ID == id && c.State == bottool.TaskHeld })
		if i < 0 {
			return cardask.Held{}, false, nil
		}
		to, out = all[i].Mentions, cardask.Held{Title: all[i].Title, Body: all[i].Body}
	default:
		return cardask.Held{}, false, nil
	}
	for i, one := range to {
		// One of an organization's is shown as it is named there.
		name, err := w.Name(ctx, one)
		if err != nil {
			name = one
		}
		if i > 0 {
			out.To += ", "
		}
		out.To += name
	}
	return out, true, nil
}

// Decide implements cardask.World.
func (w cardWorld) Decide(ctx context.Context, ref cardask.Ref, id string, allow, forGood bool) error {
	switch {
	case w.held == nil:
		return bottool.ErrNotHeld
	case ref == cardask.RefHeldTask && allow:
		return w.held.Approve(ctx, id, forGood)
	case ref == cardask.RefHeldTask:
		return w.held.Refuse(ctx, id)
	case allow:
		return w.held.ApproveComment(ctx, id, forGood)
	}
	return w.held.RefuseComment(ctx, id)
}

// Asking implements cardask.World.
func (w cardWorld) Asking(ctx context.Context, page, question string) (bool, error) {
	if w.tasks == nil {
		return false, nil
	}
	all, err := w.tasks.Questions(ctx, participant.OwnerID, page)
	if errorx.IsKind(err, errorx.KindNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(all, func(q document.TaskQuestion) bool {
		return q.ID == question && q.Answer == nil && q.WithdrawnAt == nil
	}), nil
}

// Answer implements cardask.World.
func (w cardWorld) Answer(ctx context.Context, page, question, pick, words string) error {
	if w.tasks == nil {
		return card.ErrChanged
	}
	d := document.TaskAnswerDraft{Words: words}
	if words == "" {
		all, err := w.tasks.Questions(ctx, participant.OwnerID, page)
		if err != nil {
			return err
		}
		for _, q := range all {
			if q.ID != question {
				continue
			}
			for i, b := range q.Buttons {
				if b.Label == pick {
					d.Button = &i
				}
			}
		}
		if d.Button == nil {
			return card.ErrChanged
		}
	}
	_, err := w.tasks.Answer(ctx, participant.OwnerID, page, question, d)
	return err
}

// Cards answers the cards of the owner's chat with bot, the oldest
// first.
func (s *MessageService) Cards(ctx context.Context, bot string) ([]cardask.Card, error) {
	if _, ok := clusterBot(bot); ok || s.cards == nil {
		return []cardask.Card{}, nil
	}
	if err := s.opened(ctx, bot, botaccess.TargetChat); err != nil {
		return nil, err
	}
	return s.cards.Cards(ctx, bot)
}

// OpenCards answers every card that waits for the owner.
func (s *MessageService) OpenCards(ctx context.Context) ([]cardask.Card, error) {
	if s.cards == nil {
		return []cardask.Card{}, nil
	}
	return s.cards.OpenCards(ctx)
}

// AnswerCard answers the card id as the screen showed it at revision:
// action is accept, decline or cancel, pick the button pressed or words
// the owner's own, and said what the chat says of it. It answers the
// card as it then stands.
func (s *MessageService) AnswerCard(
	ctx context.Context, id, revision, action, pick, words, said string,
) (cardask.Card, error) {
	if s.cards == nil {
		return cardask.Card{}, cardask.ErrUnknown
	}
	return s.cards.Answer(ctx, id, revision,
		card.Answer{Action: card.Action(action), Pick: pick, Words: words}, said)
}

// carded answers what the open cards point at, which is answered as a
// card and so is left out of the lists of what waits.
func (s *MessageService) carded(ctx context.Context, ref cardask.Ref) (map[string]bool, error) {
	out := map[string]bool{}
	if s.cards == nil {
		return out, nil
	}
	all, err := s.cards.OpenCards(ctx)
	for _, c := range all {
		if c.RefKind == ref {
			out[c.Ref] = true
		}
	}
	return out, err
}

// uncarded is all without what an open card points at.
func uncarded[T any](
	ctx context.Context, s *MessageService, ref cardask.Ref, all []T, id func(T) string,
) ([]T, error) {
	carded, err := s.carded(ctx, ref)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(all, func(one T) bool { return carded[id(one)] }), nil
}

// WithCards has s answer the cards bots ask the owner with. It is a
// function rather than a method so the page's bindings do not carry it.
func WithCards(s *MessageService, cards *cardask.Service) *MessageService {
	s.cards = cards
	return s
}

// cardedParticipants is a participant.Service that drops the cards of a
// bot as it is retired.
type cardedParticipants struct {
	participant.Service
	cards *lateCards
}

// lateCards is the cards, which are made after the participants.
type lateCards struct{ service *cardask.Service }

// Retire implements participant.Service.
func (p cardedParticipants) Retire(ctx context.Context, id string) error {
	if p.cards.service != nil {
		if err := p.cards.service.Forget(ctx, id); err != nil {
			return err
		}
	}
	return p.Service.Retire(ctx, id)
}
