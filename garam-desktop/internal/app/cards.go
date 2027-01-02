package app

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/bot/api/tasktool"
	"github.com/garamsh/garam/garam-desktop/internal/account"
	cardask "github.com/garamsh/garam/garam-desktop/internal/ask"
	"github.com/garamsh/garam/garam-desktop/internal/botaccess"
	"github.com/garamsh/garam/garam-desktop/internal/botrun"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/connectors"
	"github.com/garamsh/garam/garam-desktop/internal/givenwork"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/organization"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/personaltask"
	"github.com/garamsh/garam/lib/card"
	"github.com/garamsh/garam/lib/errorx"
)

// cardWorld is what a card points at, kept by the rest of the hub.
type cardWorld struct {
	participants participant.Service
	messages     message.Repository
	restricted   bottool.Restricted
	contacts     bottool.Contacts
	// shown is the organization as the owner is shown it.
	shown      bottool.OwnersView
	connectors connectors.Service
	held       *bottool.HeldTasks
	tasks      bottool.PersonalTasks
	skills     skillOffers
	// organization answers the name of the organization bot is
	// registered with.
	organization func(ctx context.Context, bot string) (string, error)
	// own is bottool.Service's Confirmed.
	own func(ctx context.Context, bot string, repository int64, tool string, arguments json.RawMessage) cardask.Outcome
}

var _ cardask.World = cardWorld{}

// Contacts implements cardask.World.
func (w cardWorld) Contacts(ctx context.Context, bot string, ids []string) (map[string]string, error) {
	contacts := w.contacts
	if botrun.Of(ctx) == "" && w.shown != nil {
		contacts = shownContacts{view: w.shown}
	}
	return bottool.Reachable(ctx, w.participants, w.restricted, contacts, bot, ids)
}

// shownContacts are the contacts a card of no turn names, which its
// owner reads.
type shownContacts struct {
	bottool.Contacts
	view bottool.OwnersView
}

// Lookup implements bottool.Contacts.
func (c shownContacts) Lookup(ctx context.Context, bot string, ids []string) (map[string]hubtool.Contact, error) {
	names, err := c.view.Names(ctx, bot, ids)
	if err != nil {
		return nil, err
	}
	found := make(map[string]hubtool.Contact, len(names))
	for id, name := range names {
		found[id] = hubtool.Contact{Name: name}
	}
	return found, nil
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

// Server implements cardask.World.
func (w cardWorld) Server(ctx context.Context, id string) (cardask.Place, bool, error) {
	all, err := w.connectors.List(ctx)
	if err != nil {
		return cardask.Place{}, false, err
	}
	for _, c := range all {
		if c.ID == id {
			return cardask.Place{Server: c.ServerURL, Connected: c.Connected}, true, nil
		}
	}
	return cardask.Place{}, false, nil
}

// Call implements cardask.World.
func (w cardWorld) Call(
	ctx context.Context, id string, at cardask.Place, tool string, arguments json.RawMessage,
) cardask.Outcome {
	answer, err := w.connectors.Call(ctx, id, connectors.Call{
		Tool: tool, Arguments: arguments,
		Shown: &connectors.Shown{ServerURL: at.Server, Connected: at.Connected},
	})
	switch {
	case errors.Is(err, connectors.ErrNotSent):
		return cardask.Outcome{NotSent: true, Text: err.Error()}
	case err != nil:
		return cardask.Outcome{Text: err.Error()}
	}
	text := answer.Text
	if text == "" {
		text = string(answer.Structured)
	}
	return cardask.Outcome{Done: !answer.Failed, Failed: answer.Failed, Text: text}
}

// Own implements cardask.World.
func (w cardWorld) Own(
	ctx context.Context, bot string, repository int64, tool string, arguments json.RawMessage,
) cardask.Outcome {
	return w.own(ctx, bot, repository, tool, arguments)
}

// Skill implements cardask.World.
func (w cardWorld) Skill(ctx context.Context, bot, id string) (cardask.Offer, bool, error) {
	return w.skills.offer(ctx, bot, id)
}

// AddSkill implements cardask.World.
func (w cardWorld) AddSkill(ctx context.Context, bot string, pin cardask.SkillPin) (string, error) {
	return w.skills.add(ctx, bot, pin)
}

// Held implements cardask.World. One that is being sent, or may have
// been, no longer waits.
func (w cardWorld) Held(ctx context.Context, ref cardask.Ref, id string) (cardask.Held, bool, error) {
	if w.held == nil {
		return cardask.Held{}, false, nil
	}
	switch ref {
	case cardask.RefHeldTask:
		return w.heldTask(ctx, id)
	case cardask.RefHeldComment:
		return w.heldComment(ctx, id)
	}
	return cardask.Held{}, false, nil
}

func (w cardWorld) heldTask(ctx context.Context, id string) (cardask.Held, bool, error) {
	all, err := w.held.List(ctx)
	if err != nil {
		return cardask.Held{}, false, err
	}
	i := slices.IndexFunc(all, func(t bottool.HeldTask) bool { return t.ID == id && t.State == bottool.TaskHeld })
	if i < 0 {
		return cardask.Held{}, false, nil
	}
	t := all[i]
	out := cardask.Held{Title: t.Title, Body: t.Body, Move: string(t.Move), Due: t.Due, Parent: t.Parent}
	out.To = w.names(ctx, t.Bot, t.Organization, []string{t.To})
	out.Scope, out.Organization = w.scope(ctx, t.Bot, t.Scope)
	if t.Parent != "" {
		// One whose title cannot be read is still told apart.
		if title, err := w.held.ParentTitle(ctx, t); err == nil && title != "" {
			out.Parent = title
		}
	}
	out.Links = w.held.LinkTitles(ctx, t)
	if q := t.Question; q != nil {
		out.Question = q.Text
		for _, b := range q.Buttons {
			label := b.Label
			if b.Note != "" {
				label += " \u2014 " + b.Note
			}
			out.Buttons = append(out.Buttons, label)
		}
	}
	return out, true, nil
}

func (w cardWorld) heldComment(ctx context.Context, id string) (cardask.Held, bool, error) {
	all, err := w.held.Comments(ctx)
	if err != nil {
		return cardask.Held{}, false, err
	}
	i := slices.IndexFunc(all, func(c bottool.HeldComment) bool { return c.ID == id && c.State == bottool.TaskHeld })
	if i < 0 {
		return cardask.Held{}, false, nil
	}
	c := all[i]
	out := cardask.Held{Title: c.Title, Body: c.Body, Quote: c.Quote, Before: c.Before, After: c.After}
	out.To = w.names(ctx, c.Bot, c.Organization, c.Mentions)
	out.Scope, out.Organization = w.scope(ctx, c.Bot, c.Scope)
	if c.Thread != "" {
		first, quote, err := w.held.Thread(ctx, c)
		if err != nil {
			out.Unshown = true
			return out, true, nil
		}
		out.Quote, out.Thread = quote, first.Name
		if !first.Deleted {
			out.Thread += ": " + first.Body
		}
	}
	return out, true, nil
}

// names answers what those of ids are called, as the organization or
// this PC names them, and empty where one of them cannot be named.
func (w cardWorld) names(ctx context.Context, bot string, organization bool, ids []string) string {
	var found map[string]string
	if organization {
		if w.shown == nil {
			return ""
		}
		var err error
		if found, err = w.shown.Names(ctx, bot, ids); err != nil {
			return ""
		}
	}
	names := make([]string, 0, len(ids))
	for _, id := range ids {
		name := found[id]
		if !organization {
			name, _ = w.Name(ctx, id)
		}
		if name == "" {
			return ""
		}
		names = append(names, name)
	}
	return strings.Join(names, ", ")
}

// scope is how far allowing bot's held send for good reaches, with the
// organization's name where it reaches one.
func (w cardWorld) scope(ctx context.Context, bot string, s bottool.TaskScope) (cardask.Scope, string) {
	switch s {
	case bottool.ScopeRecipient:
		return cardask.ScopeRecipient, ""
	case bottool.ScopeOrganization:
		if w.organization == nil {
			return cardask.ScopeOrganization, ""
		}
		name, _ := w.organization(ctx, bot)
		return cardask.ScopeOrganization, name
	}
	return "", ""
}

// Decide implements cardask.World.
func (w cardWorld) Decide(ctx context.Context, ref cardask.Ref, id string, d cardask.Decision) error {
	if w.held == nil {
		return bottool.ErrNotHeld
	}
	if d.Allow && d.Away {
		// What it is written to is marked before it is written, as a tool
		// marks it.
		page, err := w.held.BeganAway(ctx, id)
		if err == nil {
			err = w.messages.MarkItems(ctx, []string{page}, message.MarkAway)
		}
		if err != nil {
			return err
		}
	}
	var err error
	switch {
	case ref == cardask.RefHeldTask && d.Allow:
		err = w.held.Approve(ctx, id, d.ForGood)
	case ref == cardask.RefHeldTask:
		return w.held.Refuse(ctx, id)
	case d.Allow:
		err = w.held.ApproveComment(ctx, id, d.ForGood)
	default:
		return w.held.RefuseComment(ctx, id)
	}
	return ended(err)
}

// ended tells apart the approval's refusals that leave nothing held.
func ended(err error) error {
	switch {
	case errors.Is(err, bottool.ErrHeldNotAllowed), errors.Is(err, bottool.ErrCommentNotAllowed):
		return &cardask.Ended{Sent: true, Err: err}
	case errors.Is(err, bottool.ErrHeldMoved), errors.Is(err, bottool.ErrHeldNobody),
		errors.Is(err, bottool.ErrHeldNoPage), errors.Is(err, bottool.ErrCommentMoved),
		errors.Is(err, bottool.ErrCommentNobody), errors.Is(err, bottool.ErrCommentNoPage):
		return &cardask.Ended{Err: err}
	}
	return err
}

// Asking implements cardask.World.
func (w cardWorld) Asking(ctx context.Context, id, question string) (bool, error) {
	if w.tasks.Store == nil {
		return false, nil
	}
	all, err := w.tasks.Questions(ctx, participant.OwnerID, id)
	if errorx.IsKind(err, errorx.KindNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(all, func(q tasktool.Question) bool {
		return q.ID == question && q.Answer == nil && !q.Withdrawn
	}), nil
}

// Answer implements cardask.World.
func (w cardWorld) Answer(ctx context.Context, id, question, pick, words string) error {
	if w.tasks.Store == nil {
		return card.ErrChanged
	}
	// The card's message tells the bot, so the answer does not wake it too.
	err := w.tasks.Reply(bottool.ByCard(ctx), id, question, pick, words)
	if errors.Is(err, personaltask.ErrUnknownQuestion) {
		return card.ErrChanged
	}
	return err
}

// Cards answers the cards of the owner's chat with bot, the oldest
// first.
func (s *MessageService) Cards(ctx context.Context, bot string) ([]cardask.Card, error) {
	if org, ok := clusterBot(bot); ok {
		if s.cluster == nil {
			return []cardask.Card{}, nil
		}
		return s.cluster.ChatCards(ctx, org, bot)
	}
	if s.cards == nil {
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

// OrgCards answers the cards that wait for the owner in the chats with
// the bots on clusters; none where the platform is not signed in to.
func (s *MessageService) OrgCards(ctx context.Context) ([]account.OrgCard, error) {
	if s.cluster == nil {
		return []account.OrgCard{}, nil
	}
	all, err := s.cluster.MyChatCards(ctx)
	if errorx.IsKind(err, errorx.KindUnauthenticated) {
		return []account.OrgCard{}, nil
	}
	return all, err
}

// AnswerOrgCard answers the card id of the chat with bot, one on a
// cluster, as AnswerCard does a card of this PC's.
func (s *MessageService) AnswerOrgCard(
	ctx context.Context, bot, id, revision, action, pick, words string,
) (cardask.Card, error) {
	org, ok := clusterBot(bot)
	if !ok {
		return cardask.Card{}, cardask.ErrUnknown
	}
	if s.cluster == nil {
		return cardask.Card{}, organization.ErrSignedOut
	}
	return s.cluster.AnswerChatCard(ctx, org, id, revision,
		card.Answer{Action: card.Action(action), Pick: pick, Words: words})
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

// SkillCardText answers the text the skill in place pick of the card id
// would add.
func (s *MessageService) SkillCardText(ctx context.Context, id, pick string) (string, error) {
	if s.cards == nil {
		return "", cardask.ErrUnknown
	}
	return s.cards.SkillText(ctx, id, pick)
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
		// What a card cannot show just now stays where it waits.
		if c.RefKind == ref && !c.Unread {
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
	wakes *lateWakes
}

// lateWakes is what forgets a bot's wakes, which the messages do and
// are made after the participants.
type lateWakes struct {
	messages message.Service
	// given is nil where no bot is started on given work.
	given *givenwork.Service
}

// lateCards is the cards, which are made after the participants.
type lateCards struct{ service *cardask.Service }

// untold is what bot has yet to be told of its calls.
func (l *lateCards) untold(ctx context.Context, bot, body string) (message.Untold, error) {
	if l.service == nil {
		return message.Untold{}, nil
	}
	return l.service.Untold(ctx, bot, body)
}

// stopped ends the calls that the stopped turn left waiting.
func (l *lateCards) stopped(ctx context.Context, task string) error {
	if l.service == nil {
		return nil
	}
	return l.service.Stopped(ctx, task)
}

// Retire implements participant.Service.
func (p cardedParticipants) Retire(ctx context.Context, id string) error {
	if p.cards.service != nil {
		if err := p.cards.service.Forget(ctx, id); err != nil {
			return err
		}
	}
	if p.wakes.messages != nil {
		// A later bot may take the identifier.
		if err := p.wakes.messages.ForgetWakes(ctx, id); err != nil {
			return err
		}
	}
	if p.wakes.given != nil {
		if err := p.wakes.given.Forget(ctx, id); err != nil {
			return err
		}
	}
	return p.Service.Retire(ctx, id)
}
