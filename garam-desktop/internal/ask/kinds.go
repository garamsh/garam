package ask

import (
	"context"
	"errors"
	"slices"
	"strconv"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
	"github.com/garamsh/garam/lib/card"
)

// effect is what a press does, as it is kept.
type effect struct {
	// Targets are the IDs a choice card's buttons stand for, by place.
	Targets []string `json:"targets,omitempty"`
	// Connector is the connector asked for.
	Connector string `json:"connector,omitempty"`
	// Page and Question are the task's question a card asks.
	Page     string `json:"page,omitempty"`
	Question string `json:"question,omitempty"`
}

// errGone is a card whose target is no longer there.
var errGone = errors.New("what the card asks about is gone")

// kind is one kind of card: a new kind is a line in kinds.
type kind struct {
	// facts is what garam says of the card's targets now, and errGone
	// where a press could no longer do anything.
	facts func(s *Service, ctx context.Context, r Row, e effect) ([]card.Fact, error)
	// press adds to w what a's press does, once facts was read again. A
	// press whose effect is outside the hub's database does it here.
	press func(s *Service, ctx context.Context, r Row, e effect, a card.Answer, w *Writes) error
}

var kinds = map[card.Kind]kind{
	card.KindChoose:    {facts: chooseFacts, press: choosePress},
	card.KindContact:   {facts: contactFacts, press: noPress},
	card.KindConnector: {facts: connectorFacts, press: connectorPress},
	card.KindSend:      {facts: sendFacts, press: sendPress},
}

func noPress(*Service, context.Context, Row, effect, card.Answer, *Writes) error { return nil }

func chooseFacts(s *Service, ctx context.Context, r Row, e effect) ([]card.Fact, error) {
	if r.RefKind != RefQuestion {
		return nil, nil
	}
	asking, err := s.world.Asking(ctx, e.Page, e.Question)
	if err == nil && !asking {
		err = errGone
	}
	return nil, err
}

// choosePress answers the task's question where the card is one. A
// choice alone does nothing but tell the bot.
func choosePress(s *Service, ctx context.Context, r Row, e effect, a card.Answer, _ *Writes) error {
	if r.RefKind != RefQuestion || a.Action != card.Accept {
		return nil
	}
	pick := ""
	if i, err := strconv.Atoi(a.Pick); err == nil && i < len(r.Choices) {
		pick = r.Choices[i].Title
	}
	return s.world.Answer(ctx, e.Page, e.Question, pick, a.Words)
}

func contactFacts(s *Service, ctx context.Context, r Row, e effect) ([]card.Fact, error) {
	known, err := s.world.Contacts(ctx, r.Bot)
	if err != nil {
		return nil, err
	}
	facts := make([]card.Fact, 0, len(e.Targets))
	for i, id := range e.Targets {
		name, ok := known[id]
		if !ok {
			return nil, errGone
		}
		facts = append(facts, card.Fact{Name: card.FactName, Value: name, Of: strconv.Itoa(i)})
	}
	return facts, nil
}

func connectorFacts(s *Service, ctx context.Context, r Row, e effect) ([]card.Fact, error) {
	name, ok, err := s.world.Connector(ctx, e.Connector)
	if err != nil {
		return nil, err
	}
	open, err := s.request(ctx, r.Bot, e.Connector)
	if err != nil {
		return nil, err
	}
	if !ok || open != r.Ref {
		return nil, errGone
	}
	return []card.Fact{{Name: card.FactName, Value: name}}, nil
}

// request answers the ID of the open request for bot to be given the
// connector, empty for none.
func (s *Service) request(ctx context.Context, bot, connector string) (string, error) {
	all, err := s.messages.Requests(ctx)
	if err != nil {
		return "", err
	}
	i := slices.IndexFunc(all, func(q message.Request) bool {
		return q.Principal == bot && q.Action == permission.ActionToolCall && q.Resource == connector
	})
	if i < 0 {
		return "", nil
	}
	return all[i].ID, nil
}

// connectorPress grants the connector as its request is granted, where
// that may still be granted, and closes the request.
func connectorPress(s *Service, ctx context.Context, r Row, e effect, a card.Answer, w *Writes) error {
	w.Request, w.RequestState = r.Ref, message.RequestRefused
	if a.Action != card.Accept || a.Pick != card.AllowAlways {
		return nil
	}
	grant, err := s.permissions.Grantable(ctx, permission.Grant{
		Principal: r.Bot, Action: permission.ActionToolCall, Resource: e.Connector,
	})
	if err != nil {
		return err
	}
	w.Grant, w.RequestState = &grant, message.RequestGranted
	return nil
}

func sendFacts(s *Service, ctx context.Context, r Row, _ effect) ([]card.Fact, error) {
	if r.RefKind == RefHeldMessage {
		m, err := s.messages.Turn(ctx, r.Ref)
		if errors.Is(err, message.ErrUnknown) || err == nil && m.State != message.StateHeld {
			return nil, errGone
		}
		if err != nil {
			return nil, err
		}
		to, err := s.world.Name(ctx, m.Recipient)
		if err != nil {
			return nil, err
		}
		return []card.Fact{{Name: card.FactName, Value: to}, {Name: FactText, Value: m.Body}}, nil
	}
	held, ok, err := s.world.Held(ctx, r.RefKind, r.Ref)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errGone
	}
	return []card.Fact{
		{Name: card.FactName, Value: held.To}, {Name: FactTitle, Value: held.Title}, {Name: FactText, Value: held.Body},
	}, nil
}

// The facts of a held send besides card.FactName.
const (
	FactTitle = "title"
	FactText  = "text"
)

// sendPress lets the held send go or refuses it, as approving and
// refusing it elsewhere do. Closing the card refuses it.
func sendPress(s *Service, ctx context.Context, r Row, _ effect, a card.Answer, w *Writes) error {
	allow := a.Action == card.Accept && a.Pick != card.RejectOnce
	forGood := a.Pick == card.AllowAlways
	if r.RefKind != RefHeldMessage {
		return s.world.Decide(ctx, r.RefKind, r.Ref, allow, allow && forGood)
	}
	if !allow {
		w.Refuse = r.Ref
		return nil
	}
	w.Release = r.Ref
	if !forGood {
		return nil
	}
	m, err := s.messages.Turn(ctx, r.Ref)
	if err != nil {
		return err
	}
	action := permission.ActionMailSend
	if m.Kind == message.KindChat {
		action = permission.ActionChatSend
	}
	grant, err := s.permissions.Grantable(ctx, permission.Grant{Principal: m.Sender, Action: action, Resource: m.Recipient})
	if err != nil {
		return err
	}
	w.Grant = &grant
	return nil
}
