package app

import (
	"context"
	"strings"

	cardask "github.com/garamsh/garam/garam-desktop/internal/ask"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/page"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/remote"
	"github.com/garamsh/garam/lib/card"
	"github.com/garamsh/garam/lib/cowork"
	format "github.com/garamsh/garam/lib/remote"
)

// The kinds of what waits beside a card, which is of its card's kind.
const (
	waitingHeld  = "held"
	waitingGrant = "grant"
	waitingAsk   = "ask"
	waitingTask  = "task"
)

// Waits are the parts that hold what waits for the owner on this PC.
// Nothing here is read from garam: what an organization has waiting, a
// device reads there itself.
type Waits struct {
	// Cards are the bots' cards, *ask.Service.
	Cards interface {
		OpenCards(ctx context.Context) ([]cardask.Card, error)
	}
	// Inbox are the lists of the Inbox, each without what a card holds.
	// *MessageService is it.
	Inbox interface {
		HeldMessages(ctx context.Context) ([]message.Message, error)
		HeldTasks(ctx context.Context) ([]bottool.HeldTask, error)
		HeldComments(ctx context.Context) ([]bottool.HeldComment, error)
		GrantRequests(ctx context.Context) ([]message.Request, error)
		OwnerAsks(ctx context.Context) ([]message.Ask, error)
	}
	// Held and Comments are all that is held, under a card or not: who a
	// held send is to decides whether it is told of. Held may be nil.
	Messages interface {
		Held(ctx context.Context) ([]message.Message, error)
	}
	Held interface {
		List(ctx context.Context) ([]bottool.HeldTask, error)
		Comments(ctx context.Context) ([]bottool.HeldComment, error)
	}
	// Tasks are those of the personal Cowork, nil for none.
	Tasks interface {
		Tasks(ctx context.Context, caller string) (document.TaskList, error)
	}
}

type waitingReads interface {
	read(ctx context.Context) ([]remote.Waiting, error)
}

// WithWaiting has h tell the devices what waits for the owner in w.
func (h *RemoteHub) WithWaiting(w Waits) *RemoteHub {
	h.waits = waiting{Waits: w, participants: h.participants}
	return h
}

// Waiting implements remote.Hub.
func (h *RemoteHub) Waiting(ctx context.Context) ([]remote.Waiting, error) {
	if h.waits == nil {
		return nil, nil
	}
	return h.waits.read(ctx)
}

type waiting struct {
	Waits
	participants participant.Service
}

// recipients are whom each held send is to, by what it is kept as.
type recipients map[cardask.Ref]map[string][]string

func (w waiting) read(ctx context.Context) ([]remote.Waiting, error) {
	names, err := w.names(ctx)
	if err != nil {
		return nil, err
	}
	to, err := w.recipients(ctx)
	if err != nil {
		return nil, err
	}
	var all []remote.Waiting
	for _, read := range []func(context.Context, map[string]string, recipients) ([]remote.Waiting, error){
		w.cards, w.messages, w.tasks, w.comments, w.grants, w.asks, w.cowork,
	} {
		some, err := read(ctx, names, to)
		if err != nil {
			return nil, err
		}
		all = append(all, some...)
	}
	return all, nil
}

func (w waiting) names(ctx context.Context) (map[string]string, error) {
	all, err := w.participants.List(ctx)
	if err != nil {
		return nil, err
	}
	names := make(map[string]string, len(all))
	for _, one := range all {
		names[one.ID] = one.Name
	}
	return names, nil
}

func (w waiting) recipients(ctx context.Context) (recipients, error) {
	to := recipients{cardask.RefHeldMessage: {}, cardask.RefHeldTask: {}, cardask.RefHeldComment: {}}
	held, err := w.Messages.Held(ctx)
	if err != nil {
		return nil, err
	}
	for _, m := range held {
		to[cardask.RefHeldMessage][m.ID] = []string{m.Recipient}
	}
	if w.Held == nil {
		return to, nil
	}
	tasks, err := w.Held.List(ctx)
	if err != nil && !page.IsLocked(err) {
		return nil, err
	}
	for _, t := range tasks {
		to[cardask.RefHeldTask][t.ID] = []string{t.To}
	}
	comments, err := w.Held.Comments(ctx)
	if err != nil && !page.IsLocked(err) {
		return nil, err
	}
	for _, c := range comments {
		to[cardask.RefHeldComment][c.ID] = c.Mentions
	}
	return to, nil
}

// cards are those the Inbox lists: a cowork question is listed as the
// task it is, and what a card only points at while its asked text is
// unread is listed where it waits.
func (w waiting) cards(ctx context.Context, _ map[string]string, to recipients) ([]remote.Waiting, error) {
	cards, err := w.Cards.OpenCards(ctx)
	if err != nil {
		return nil, err
	}
	var all []remote.Waiting
	for _, c := range cards {
		if c.RefKind == cardask.RefQuestion || c.Unread && c.RefKind != "" {
			continue
		}
		one := remote.Waiting{
			Key: "card:" + c.ID, Kind: string(c.Kind), Bot: c.Bot, InChat: true, Also: to[c.RefKind][c.Ref],
			Text: c.Message, At: c.AskedAt,
		}
		for _, f := range c.Facts {
			switch {
			case c.Kind == card.KindSend && f.Name == cardask.FactText:
				one.Text = f.Value
			case c.Kind == card.KindSend && f.Name == cardask.FactTitle:
				one.Title = f.Value
			default:
				one.Facts = append(one.Facts, format.Fact{Name: f.Name, Value: f.Value, Of: f.Of})
			}
		}
		for _, b := range c.Choices {
			one.Buttons = append(one.Buttons, format.Button{Const: b.Const, Title: b.Title, Note: b.Note})
		}
		all = append(all, one)
	}
	return all, nil
}

// named is the fact that says whom ids are, none where one of them has
// no name here.
func named(names map[string]string, ids []string) []format.Fact {
	all := make([]string, len(ids))
	for i, id := range ids {
		if all[i] = names[id]; all[i] == "" {
			return nil
		}
	}
	if len(all) == 0 {
		return nil
	}
	return []format.Fact{{Name: card.FactName, Value: strings.Join(all, ", ")}}
}

func (w waiting) messages(ctx context.Context, names map[string]string, _ recipients) ([]remote.Waiting, error) {
	held, err := w.Inbox.HeldMessages(ctx)
	if err != nil {
		return nil, err
	}
	all := make([]remote.Waiting, len(held))
	for i, m := range held {
		to := []string{m.Recipient}
		all[i] = remote.Waiting{
			Key: "message:" + m.ID, Kind: waitingHeld, Bot: m.Sender, Also: to,
			Text: m.Body, Facts: named(names, to), At: m.SentAt,
		}
	}
	return all, nil
}

func (w waiting) tasks(ctx context.Context, names map[string]string, _ recipients) ([]remote.Waiting, error) {
	held, err := w.Inbox.HeldTasks(ctx)
	if err != nil {
		return nil, err
	}
	var all []remote.Waiting
	for _, t := range held {
		if t.State != bottool.TaskHeld {
			continue
		}
		to := []string{t.To}
		all = append(all, remote.Waiting{
			Key: "held-task:" + t.ID, Kind: waitingHeld, Bot: t.Bot, Also: to,
			Title: t.Title, Text: t.Body, Facts: named(names, to), At: t.HeldAt,
		})
	}
	return all, nil
}

func (w waiting) comments(ctx context.Context, names map[string]string, _ recipients) ([]remote.Waiting, error) {
	held, err := w.Inbox.HeldComments(ctx)
	if err != nil {
		return nil, err
	}
	var all []remote.Waiting
	for _, c := range held {
		if c.State != bottool.TaskHeld {
			continue
		}
		all = append(all, remote.Waiting{
			Key: "held-comment:" + c.ID, Kind: waitingHeld, Bot: c.Bot, Also: c.Mentions,
			Title: c.Title, Text: c.Body, Facts: named(names, c.Mentions), At: c.HeldAt,
		})
	}
	return all, nil
}

func (w waiting) grants(ctx context.Context, names map[string]string, _ recipients) ([]remote.Waiting, error) {
	open, err := w.Inbox.GrantRequests(ctx)
	if err != nil {
		return nil, err
	}
	var all []remote.Waiting
	for _, r := range open {
		if r.State != message.RequestOpen {
			continue
		}
		name := names[r.Resource]
		if name == "" {
			name = r.Resource
		}
		all = append(all, remote.Waiting{
			Key: "grant:" + r.ID, Kind: waitingGrant, Bot: r.Principal, Also: []string{r.Resource},
			Text: string(r.Action), Facts: []format.Fact{{Name: card.FactName, Value: name}}, At: r.AskedAt,
		})
	}
	return all, nil
}

func (w waiting) asks(ctx context.Context, _ map[string]string, _ recipients) ([]remote.Waiting, error) {
	open, err := w.Inbox.OwnerAsks(ctx)
	if err != nil {
		return nil, err
	}
	var all []remote.Waiting
	for _, a := range open {
		if a.State != message.AskOpen {
			continue
		}
		one := remote.Waiting{Key: "ask:" + a.ID, Kind: waitingAsk, Bot: a.Bot, Text: a.Question, At: a.AskedAt}
		if a.Offer != nil {
			one.Also = []string{a.Offer.Bot}
		}
		all = append(all, one)
	}
	return all, nil
}

// cowork are the personal tasks that are the owner's turn, each under
// the bot that made the last move or else asked for the task. One that
// neither is a bot's is none of a bot's. Its title and note can be of
// any bot that moved it, asked for it or has it.
func (w waiting) cowork(ctx context.Context, _ map[string]string, _ recipients) ([]remote.Waiting, error) {
	if w.Tasks == nil {
		return nil, nil
	}
	list, err := w.Tasks.Tasks(ctx, participant.OwnerID)
	if page.IsLocked(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var all []remote.Waiting
	for _, t := range list.Tasks {
		if t.Stage != cowork.StageYours {
			continue
		}
		bot := t.Last.By
		if !bot.Bot {
			bot = t.RequestedBy
		}
		if !bot.Bot {
			continue
		}
		var also []string
		for _, one := range []document.TaskPerson{t.Last.By, t.RequestedBy, t.Assignee} {
			if one.Bot {
				also = append(also, one.ID)
			}
		}
		all = append(all, remote.Waiting{
			Key: "task:" + t.Page, Kind: waitingTask, Bot: bot.ID, Also: also,
			Title: t.Title, Text: t.Last.Note, At: t.Last.At,
		})
	}
	return all, nil
}
