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
	// Skills are the skills offered, by place, and Bot whom a press adds
	// one to.
	Skills []SkillPin `json:"skills,omitempty"`
	Bot    string     `json:"bot,omitempty"`
	// Call is the call of a connector that waits for a press.
	Call *call `json:"call,omitempty"`
}

// errGone is a card whose target is no longer there.
var errGone = errors.New("what the card asks about is gone")

// kind is one kind of card: a new kind is a line in kinds.
type kind struct {
	// facts is what garam says of the card's targets now, and errGone
	// where a press could no longer do anything.
	facts func(s *Service, ctx context.Context, w World, r Row, e effect) ([]card.Fact, error)
	// press adds to w what a's press does, once facts was read again. A
	// press whose effect is outside the hub's database does it here.
	press func(s *Service, ctx context.Context, r Row, e effect, a card.Answer, w *Writes) error
	// current is e as its targets now are, so that a press does what is
	// shown. Nil where e names nothing that changes.
	current func(ctx context.Context, w World, bot string, e effect) (effect, error)
}

var kinds = map[card.Kind]kind{
	card.KindChoose:    {facts: chooseFacts, press: choosePress},
	card.KindContact:   {facts: contactFacts, press: noPress},
	card.KindSkill:     {facts: skillFacts, press: skillPress, current: skillCurrent},
	card.KindConnector: {facts: connectorFacts, press: connectorPress},
	card.KindSend:      {facts: sendFacts, press: sendPress},
	card.KindCall:      {facts: callFacts, press: noPress},
}

func noPress(*Service, context.Context, Row, effect, card.Answer, *Writes) error { return nil }

func chooseFacts(_ *Service, ctx context.Context, w World, r Row, e effect) ([]card.Fact, error) {
	if r.RefKind != RefQuestion {
		return nil, nil
	}
	asking, err := w.Asking(ctx, e.Page, e.Question)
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
	return s.world.Answer(ctx, e.Page, e.Question, pickedTitles(r, a), a.Words)
}

// pickedTitles are what the choices a takes say, in the card's order.
func pickedTitles(r Row, a card.Answer) []string {
	picks := a.Picks
	if len(picks) == 0 {
		picks = []string{a.Pick}
	}
	var titles []string
	for _, pick := range picks {
		if i, err := strconv.Atoi(pick); err == nil && i >= 0 && i < len(r.Choices) {
			titles = append(titles, r.Choices[i].Title)
		}
	}
	return titles
}

func contactFacts(_ *Service, ctx context.Context, w World, r Row, e effect) ([]card.Fact, error) {
	known, err := w.Contacts(ctx, r.Bot, e.Targets)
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

func connectorFacts(s *Service, ctx context.Context, w World, r Row, e effect) ([]card.Fact, error) {
	name, ok, err := w.Connector(ctx, e.Connector)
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

func sendFacts(s *Service, ctx context.Context, w World, r Row, _ effect) ([]card.Fact, error) {
	if r.RefKind != RefHeldMessage {
		held, ok, err := w.Held(ctx, r.RefKind, r.Ref)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, errGone
		}
		return heldFacts(held), nil
	}
	m, err := s.messages.Turn(ctx, r.Ref)
	if errors.Is(err, message.ErrUnknown) || err == nil && m.State != message.StateHeld {
		return nil, errGone
	}
	if err != nil {
		return nil, err
	}
	// One whose name cannot be read is not sent to.
	to, err := w.Name(ctx, m.Recipient)
	if err != nil {
		to = ""
	}
	return heldFacts(Held{To: to, Body: m.Body, Scope: ScopeRecipient}), nil
}

// heldFacts is what garam says of a held send. FactScope is among them
// only where it can be allowed for good and every part of how far that
// reaches is named.
func heldFacts(h Held) []card.Fact {
	var facts []card.Fact
	add := func(name, value string) {
		if value != "" {
			facts = append(facts, card.Fact{Name: name, Value: value})
		}
	}
	add(card.FactName, h.To)
	add(FactTitle, h.Title)
	add(FactText, h.Body)
	add(FactMove, h.Move)
	add(FactDue, h.Due)
	add(FactParent, h.Parent)
	for _, one := range h.Links {
		add(FactLink, one)
	}
	add(FactQuestion, h.Question)
	for _, one := range h.Buttons {
		add(FactButton, one)
	}
	add(FactThread, h.Thread)
	add(FactBefore, h.Before)
	add(FactQuote, h.Quote)
	add(FactAfter, h.After)
	if h.Unshown {
		add(FactUnshown, "thread")
		return facts
	}
	switch {
	case h.To == "":
	case h.Scope == ScopeRecipient:
		add(FactScope, string(h.Scope))
	case h.Scope == ScopeOrganization && h.Organization != "":
		add(FactScope, string(h.Scope))
		add(FactOrganization, h.Organization)
	}
	return facts
}

// sendChoices are the buttons the facts of a held send allow.
func sendChoices(facts []card.Fact) []card.Choice {
	has := func(name string) bool {
		return slices.ContainsFunc(facts, func(f card.Fact) bool { return f.Name == name })
	}
	var out []card.Choice
	if has(card.FactName) && !has(FactUnshown) {
		out = append(out, card.Choice{Const: card.AllowOnce})
		if has(FactScope) {
			out = append(out, card.Choice{Const: card.AllowAlways})
		}
	}
	return append(out, card.Choice{Const: card.RejectOnce})
}

// The facts of a held send besides card.FactName, which are Held's
// fields.
const (
	FactTitle        = "title"
	FactText         = "text"
	FactScope        = "scope"
	FactOrganization = "organization"
	FactMove         = "move"
	FactDue          = "due"
	FactParent       = "parent"
	FactLink         = "link"
	FactQuestion     = "question"
	FactButton       = "button"
	FactThread       = "thread"
	FactBefore       = "before"
	FactQuote        = "quote"
	FactAfter        = "after"
	FactUnshown      = "unshown"
)

// sendPress lets the held send go or refuses it, as approving and
// refusing it elsewhere do. Closing the card refuses it.
func sendPress(s *Service, ctx context.Context, r Row, _ effect, a card.Answer, w *Writes) error {
	allow := a.Action == card.Accept && a.Pick != card.RejectOnce
	forGood := a.Pick == card.AllowAlways
	if r.RefKind != RefHeldMessage {
		return s.world.Decide(ctx, r.RefKind, r.Ref, Decision{Allow: allow, ForGood: allow && forGood, Away: w.Press != ""})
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
