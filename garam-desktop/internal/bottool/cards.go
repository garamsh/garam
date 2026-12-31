package bottool

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/bot/api/tasktool"
	"github.com/garamsh/garam/garam-desktop/internal/ask"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/lib/card"
	"github.com/garamsh/garam/lib/errorx"
)

// Cards keeps what bots ask their owner with (ADR-0432). *ask.Service
// is it.
type Cards interface {
	// Askable refuses a turn that may not ask.
	Askable(ctx context.Context, bot, task string) error
	Ask(ctx context.Context, bot, task string, d card.Draft) error
	Question(ctx context.Context, bot, task, page, question, text string, buttons []card.Choice) error
	Held(ctx context.Context, bot string, ref ask.Ref, id string) error
	// AskCall keeps a call of a connector to wait for a press.
	AskCall(ctx context.Context, bot, task string, d ask.CallDraft) error
}

// WithCards lets bots ask their owner with c, and makes a card of what
// is held of theirs.
func WithCards(c Cards) Option {
	return func(s *service) { s.cards = c }
}

// The kinds a bot of the owner's and a registered one ask for.
var (
	askTool = servedOne(hubtool.AskTool(
		hubtool.AskChoose, hubtool.AskContact, hubtool.AskSkill, hubtool.AskConnector,
	))
	seatAskTool = servedOne(hubtool.AskTool(hubtool.AskChoose, hubtool.AskContact))
)

func servedOne(t hubtool.Tool) Tool { return served([]hubtool.Tool{t})[0] }

func (s *service) noticed(ctx context.Context, bot, id string, comment bool) {
	ref := ask.RefHeldTask
	if comment {
		ref = ask.RefHeldComment
	}
	s.heldCard(ctx, bot, ref, id)
}

// heldCard makes the card of what is held. It waits in the inbox either
// way, so a card that cannot be made fails nothing.
func (s *service) heldCard(ctx context.Context, bot string, ref ask.Ref, id string) {
	if s.cards == nil {
		return
	}
	if err := s.cards.Held(ctx, bot, ref, id); err != nil {
		slog.WarnContext(ctx, "no card was made of a held send", "bot", bot, "kind", ref, "id", id, "error", err)
	}
}

// errKind is a kind of card the bot is not asked with.
var errKind = errorx.New(errorx.KindPermissionDenied, "you cannot ask with that kind of card here")

// asksAs asks the owner as the bot of one call.
type asksAs struct {
	service *service
	call    Call
	limited bool
}

var _ hubtool.Asks = asksAs{}

// Ask implements hubtool.Asks.
func (a asksAs) Ask(ctx context.Context, d hubtool.AskDraft) (bool, error) {
	s, c := a.service, a.call
	switch {
	// A registered bot asks on no task by a card.
	case a.limited && (d.Kind == hubtool.AskSkill || d.Kind == hubtool.AskConnector || d.Task != nil):
		return false, errKind
	case d.Task != nil:
		return true, a.onTask(ctx, d)
	}
	draft := card.Draft{Kind: card.Kind(d.Kind), Message: d.Question, Refs: d.Contacts}
	for _, one := range d.Choices {
		draft.Choices = append(draft.Choices, card.Choice{Title: one.Label, Note: one.Note})
	}
	switch d.Kind {
	case hubtool.AskSkill:
		draft.Refs = d.Skills
	case hubtool.AskConnector:
		draft.Refs = []string{d.Connector}
	}
	if err := s.cards.Ask(ctx, c.Bot, c.Task, draft); err != nil {
		return false, err
	}
	return true, nil
}

// onTask asks d on the task it names: the task's question is the
// record, and the card draws it.
func (a asksAs) onTask(ctx context.Context, d hubtool.AskDraft) error {
	s, c := a.service, a.call
	if err := s.cards.Askable(ctx, c.Bot, c.Task); err != nil {
		return err
	}
	question := askOwnerArguments{Question: d.Question, ID: d.Task.ID, Over: &d.Task.Over}
	var buttons []card.Choice
	for _, one := range d.Choices {
		buttons = append(buttons, card.Choice{Title: one.Label, Note: one.Note})
		question.Buttons = append(question.Buttons, tasktool.Button{Label: one.Label, Note: one.Note})
	}
	return s.askCardOnTask(ctx, c, question, buttons)
}

// askCardOnTask asks a on its task and keeps the card of the question.
func (s *service) askCardOnTask(ctx context.Context, c Call, a askOwnerArguments, buttons []card.Choice) error {
	t, err := s.askInTask(ctx, c, a)
	if err != nil {
		return err
	}
	questions, err := s.coworks.PersonalTasks.Questions(ctx, c.Bot, t.ID)
	if err != nil {
		return tasktool.Refused(err)
	}
	i := slices.IndexFunc(questions, func(q tasktool.Question) bool {
		return q.Text == strings.TrimSpace(a.Question) && q.Answer == nil && !q.Withdrawn
	})
	if i < 0 {
		return fmt.Errorf("the question was asked on the task %s and is not found there", t.ID)
	}
	return s.cards.Question(ctx, c.Bot, c.Task, t.ID, questions[i].ID, a.Question, buttons)
}

// asked is the answer to a call of an old tool that asked with a card.
func asked(err error) Answer {
	if err != nil {
		return failed(err.Error())
	}
	return Answer{Text: hubtool.Asked}
}

// askOwnerByCard asks what a call of AskOwner does with a card, where
// it can: it answers false for one that goes the old way, which is a
// turn that is of no chat of the owner's, and a new question with no
// button.
func (s *service) askOwnerByCard(ctx context.Context, c Call) (Answer, bool) {
	if s.cards == nil {
		return Answer{}, false
	}
	var a askOwnerArguments
	if err := arguments(c, &a); err != nil || a.ID == "" && len(a.Buttons) == 0 || (a.ID == "") != (a.Over == nil) {
		return Answer{}, false
	}
	switch err := s.cards.Askable(ctx, c.Bot, c.Task); {
	case errors.Is(err, ask.ErrOwnersChat):
		return Answer{}, false
	case err != nil:
		return asked(err), true
	}
	if a.ID != "" {
		if limited, err := s.isRestricted(ctx, c.Bot); err != nil || limited {
			return Answer{}, false
		}
	}
	var buttons []card.Choice
	draft := card.Draft{Kind: card.KindChoose, Message: a.Question}
	for _, b := range a.Buttons {
		one := card.Choice{Title: b.Label, Note: b.Note}
		buttons, draft.Choices = append(buttons, one), append(draft.Choices, one)
	}
	if a.ID != "" {
		return asked(s.askCardOnTask(ctx, c, a, buttons)), true
	}
	err := s.cards.Ask(ctx, c.Bot, c.Task, draft)
	if errors.Is(err, card.ErrDraft) {
		// A question longer than a card takes goes the old way.
		return Answer{}, false
	}
	return asked(err), true
}

// askForConnectorByCard asks for the connector a call of
// AskForConnector names with a card, where the turn may ask.
func (s *service) askForConnectorByCard(ctx context.Context, c Call) (Answer, bool) {
	if s.cards == nil {
		return Answer{}, false
	}
	var a askArguments
	if err := arguments(c, &a); err != nil || s.exists(ctx, a.Connector) != nil {
		return Answer{}, false
	}
	all, err := s.connectors.List(ctx)
	if err != nil {
		return Answer{}, false
	}
	name := a.Connector
	for _, one := range all {
		if one.ID == a.Connector {
			name = one.Name
		}
	}
	err = s.cards.Ask(ctx, c.Bot, c.Task, card.Draft{
		Kind: card.KindConnector, Message: name, Refs: []string{a.Connector},
	})
	// One given already, and a turn that asks by no card, go the old way.
	if errors.Is(err, ask.ErrOwnersChat) || errors.Is(err, ask.ErrGiven) || errors.Is(err, card.ErrDraft) {
		return Answer{}, false
	}
	return asked(err), true
}

// allowedToAsk says whether the automation that gave c's task allows
// the kind c asks for by the old tool that asked it.
func (s *service) allowedToAsk(ctx context.Context, c Call) bool {
	var d struct {
		Kind string `json:"kind"`
	}
	if json.Unmarshal(c.Arguments, &d) != nil {
		return false
	}
	before, ok := map[string]string{hubtool.AskChoose: AskOwner, hubtool.AskConnector: AskForConnector}[d.Kind]
	if !ok {
		return false
	}
	limited, err := s.isRestricted(ctx, c.Bot)
	if err != nil || limited {
		return false
	}
	allowed, err := s.automations.Permits(ctx, c.Task, before)
	return err == nil && allowed
}

// Reachable answers the names of those of ids that bot can write to
// now, by ID: among the owner and their other bots for a bot of the
// owner's, and what contacts finds at them for a registered one.
func Reachable(
	ctx context.Context, participants participant.Service, restricted Restricted, contacts Contacts,
	bot string, ids []string,
) (map[string]string, error) {
	s := &service{participants: participants, restricted: restricted}
	limited, err := s.isRestricted(ctx, bot)
	if err != nil {
		return nil, err
	}
	names := map[string]string{}
	switch {
	case !limited:
		all, err := personalContacts{service: s, bot: bot}.all(ctx)
		if err != nil {
			return nil, err
		}
		for _, one := range all {
			if slices.Contains(ids, one.ID) {
				names[one.ID] = one.Name
			}
		}
	case contacts != nil:
		found, err := contacts.Lookup(ctx, bot, ids)
		if err != nil {
			return nil, err
		}
		for id, one := range found {
			names[id] = one.Name
		}
	}
	return names, nil
}
