package app

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"time"

	cardask "github.com/garamsh/garam/garam-desktop/internal/ask"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/page"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/personaltask"
	"github.com/garamsh/garam/garam-desktop/internal/remote"
	"github.com/garamsh/garam/lib/card"
	"github.com/garamsh/garam/lib/cowork"
	"github.com/garamsh/garam/lib/errorx"
	format "github.com/garamsh/garam/lib/remote"
	"github.com/garamsh/garam/lib/task"
)

// The kinds of what waits beside a card, which is of its card's kind.
const (
	waitingHeld  = "held"
	waitingGrant = "grant"
	waitingAsk   = "ask"
	waitingTask  = "task"
)

var _ WaitCards = (*cardask.Service)(nil)

// WaitCards are the bots' cards. *ask.Service is it.
type WaitCards interface {
	OpenCards(ctx context.Context) ([]cardask.Card, error)
	Cards(ctx context.Context, bot string) ([]cardask.Card, error)
	AnswerAway(
		ctx context.Context, id, revision string, a card.Answer, said string, from cardask.Away,
	) (cardask.Card, error)
}

// Waits are the parts that hold what waits for the owner on this PC.
// Nothing here is read from garam: what an organization has waiting, a
// device reads there itself.
type Waits struct {
	Cards WaitCards
	// Speech picks the language in which the chat says what was answered
	// on another device, nil for English.
	Speech *Speech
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
		Thread(ctx context.Context, c bottool.HeldComment) (first document.Comment, quote string, err error)
	}
	// Tasks are those of the personal Cowork, nil for none, and Bots whose
	// words a page of it can have.
	Tasks interface {
		Tasks(ctx context.Context, caller string) (document.TaskList, error)
		Bots(ctx context.Context, page string) (document.PageBots, error)
	}
	// Records hold the personal tasks in place of their pages once Moved
	// says so. Both are nil where no such records are kept.
	Records interface {
		Get(ctx context.Context, id string) (personaltask.Task, error)
		List(ctx context.Context) ([]personaltask.Task, []string, error)
	}
	Moved func() bool
}

// moved says the records hold the personal tasks.
func (w waiting) moved() bool { return w.Records != nil && w.Moved != nil && w.Moved() }

type waitingReads interface {
	read(ctx context.Context) ([]remote.Waiting, error)
	cardsOf(ctx context.Context, bot, chat string) ([]remote.Waiting, error)
	turns(ctx context.Context, bot, chat string) (map[string]string, error)
	answer(ctx context.Context, press remote.Press) error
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
	all, err := h.waits.read(ctx)
	if err != nil {
		return nil, err
	}
	return all, h.place(ctx, all)
}

// Cards implements remote.Hub.
func (h *RemoteHub) Cards(ctx context.Context, chat string) ([]remote.Waiting, error) {
	if h.waits == nil {
		return nil, nil
	}
	bot, err := h.botOf(ctx, chat)
	if err != nil {
		return nil, err
	}
	all, err := h.waits.cardsOf(ctx, bot, chat)
	if err != nil {
		return nil, err
	}
	return all, h.place(ctx, all)
}

// botOf is the bot of a chat. A bot's first chat has its ID, also before
// anything is kept of it.
func (h *RemoteHub) botOf(ctx context.Context, chat string) (string, error) {
	c, err := h.messages.Chat(ctx, chat)
	if errors.Is(err, message.ErrUnknownChat) {
		return chat, nil
	}
	return c.Bot, err
}

// place says of each of all that was asked in a chat which message of it
// this PC shows it under.
func (h *RemoteHub) place(ctx context.Context, all []remote.Waiting) error {
	asked := map[string][]string{}
	for _, one := range all {
		if one.Chat != "" && one.Turn != "" {
			asked[one.Chat] = append(asked[one.Chat], one.Turn)
		}
	}
	for chat, turns := range asked {
		under, err := h.under(ctx, chat, turns)
		if err != nil {
			return err
		}
		for i := range all {
			if all[i].Chat == chat {
				all[i].Under = under[all[i].Turn]
			}
		}
	}
	return nil
}

// cardsUnder answers the message of the chat with bot that each card is
// shown under: under, of each card among changes, and answered, of each turn
// among changes that ended and asked one.
func (h *RemoteHub) cardsUnder(ctx context.Context, chat string, changes []message.Change) (under, answered map[string]string, err error) {
	changed := func(one message.Change) bool { return one.Kind == message.ChangeCard }
	if h.waits == nil || !slices.ContainsFunc(changes, func(one message.Change) bool { return changed(one) || endedWork(one) }) {
		return nil, nil, nil
	}
	bot, err := h.botOf(ctx, chat)
	if err != nil {
		return nil, nil, err
	}
	asked, err := h.waits.turns(ctx, bot, chat)
	if err != nil {
		return nil, nil, err
	}
	ended := map[string]bool{}
	for _, one := range changes {
		if endedWork(one) {
			ended[one.ID] = true
		}
	}
	answered = map[string]string{}
	var turns []string
	for _, turn := range asked {
		if ended[turn] {
			turns = append(turns, turn)
		}
	}
	for _, one := range changes {
		if turn := asked[one.ID]; changed(one) && turn != "" {
			turns = append(turns, turn)
		}
	}
	shown, err := h.under(ctx, bot, turns)
	if err != nil {
		return nil, nil, err
	}
	under = map[string]string{}
	for _, one := range changes {
		if changed(one) {
			under[one.ID] = shown[asked[one.ID]]
		}
	}
	for turn := range ended {
		if at := shown[turn]; at != turn {
			answered[turn] = at
		}
	}
	return under, answered, nil
}

// endedWork says whether one is a turn that is over.
func endedWork(one message.Change) bool {
	return one.Kind == message.ChangeWork && one.Work != nil && one.Work.EndedAt != nil
}

// under answers where the page of the chat with bot shows what each of
// turns asked: under the bot's last answer to it, or under it where
// there is none, and nowhere while it is still in hand.
func (h *RemoteHub) under(ctx context.Context, bot string, turns []string) (map[string]string, error) {
	out := map[string]string{}
	if len(turns) == 0 {
		return out, nil
	}
	entries, err := h.record.ChatAsked(ctx, participant.OwnerID, bot, turns)
	if err != nil {
		return nil, err
	}
	inHand := map[string]bool{}
	for _, one := range entries {
		if !slices.Contains(turns, one.ID) {
			continue
		}
		if one.Task == message.TaskPending || one.Task == message.TaskGiven {
			inHand[one.ID] = true
			continue
		}
		out[one.ID] = one.ID
	}
	// The oldest first, so the last answer stays.
	for _, one := range entries {
		if one.Sender == bot && slices.Contains(turns, one.RepliedTo) && !inHand[one.RepliedTo] {
			out[one.RepliedTo] = one.ID
		}
	}
	return out, nil
}

// Answer implements remote.Hub.
func (h *RemoteHub) Answer(ctx context.Context, press remote.Press) error {
	if h.waits == nil {
		return remote.ErrNoBot
	}
	return h.waits.answer(ctx, press)
}

// turns answers the turn that asked each card of a chat of bot's.
func (w waiting) turns(ctx context.Context, bot, chat string) (map[string]string, error) {
	cards, err := w.Cards.Cards(ctx, bot)
	if err != nil {
		return nil, err
	}
	turns := make(map[string]string, len(cards))
	for _, c := range cards {
		if cardChat(c) != chat {
			continue
		}
		turns[c.ID] = c.Task
	}
	return turns, nil
}

type waiting struct {
	Waits
	participants participant.Service
}

// tells are the bots that something which waits tells of besides its own:
// whom it is to, and whose words it shows. made is when each wrote them.
type tells struct {
	also []string
	made []remote.Made
}

// heldSends are what each held send tells of, by what it is kept as. One
// of which that is not known is not among them, and no device is told of
// it.
type heldSends map[cardask.Ref]map[string]tells

func (w waiting) read(ctx context.Context) ([]remote.Waiting, error) {
	names, err := w.names(ctx)
	if err != nil {
		return nil, err
	}
	to, err := w.heldSends(ctx)
	if err != nil {
		return nil, err
	}
	var all []remote.Waiting
	for _, read := range []func(context.Context, map[string]string, heldSends) ([]remote.Waiting, error){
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

// onPage is what words of a page of the personal Cowork tell of.
func (w waiting) onPage(ctx context.Context, page string) (tells, error) {
	if w.Tasks == nil {
		return tells{}, errNoPages
	}
	bots, err := w.Tasks.Bots(ctx, page)
	if err != nil {
		return tells{}, err
	}
	on := tells{also: bots.Named}
	for _, one := range bots.Writes {
		on.wrote(one.By, one.At)
	}
	return on, nil
}

// onTask is what words of the task id tell of: its page's, and once the
// tasks have moved its record's.
func (w waiting) onTask(ctx context.Context, id string) (tells, error) {
	if !w.moved() {
		return w.onPage(ctx, id)
	}
	kept, err := w.Records.Get(ctx, id)
	if err != nil {
		return tells{}, err
	}
	return onRecord(kept), nil
}

// onRecord is what words of the task kept tell of: each bot in it, and
// when each of them wrote what it holds.
func onRecord(kept personaltask.Task) tells {
	var out tells
	named := append(kept.Rules().Parties(), kept.Readers...)
	wrote := func(who string, at time.Time) {
		if who != "" && !document.IsPerson(who) {
			out.wrote(who, at)
		}
	}
	for _, m := range kept.Moves {
		named = append(named, m.To)
		wrote(m.By, m.At)
	}
	for _, q := range kept.Questions {
		named = append(named, q.To)
		wrote(q.By, q.At)
		if a := q.Answer; a != nil {
			wrote(a.By, a.At)
		}
	}
	for _, c := range kept.Comments {
		wrote(c.By, c.At)
		if c.EditedAt != nil {
			wrote(c.By, *c.EditedAt)
		}
	}
	for _, id := range named {
		if id != "" && !document.IsPerson(id) {
			out.also = append(out.also, id)
		}
	}
	slices.Sort(out.also)
	out.also = slices.Compact(out.also)
	return out
}

var errNoPages = errorx.New(errorx.KindUnavailable, "the pages of the Cowork are not read here")

// wrote adds words of bot.
func (t *tells) wrote(bot string, at time.Time) {
	t.also, t.made = append(t.also, bot), append(t.made, remote.Made{Bot: bot, At: at})
}

// heldTask is what the held task t tells of: whom it is to, who wrote
// the page that it moves, and who the page that it goes under.
func (w waiting) heldTask(ctx context.Context, t bottool.HeldTask) (tells, error) {
	out := tells{also: []string{t.To}}
	for _, of := range []struct {
		id   string
		read func(context.Context, string) (tells, error)
	}{{t.Page, w.onTask}, {t.Parent, w.onPage}} {
		if of.id == "" {
			continue
		}
		on, err := of.read(ctx, of.id)
		if err != nil {
			return tells{}, err
		}
		out.also, out.made = append(out.also, on.also...), append(out.made, on.made...)
	}
	return out, nil
}

// heldComment is what the held comment c tells of: whom it brings in,
// who wrote the page and who began the conversation.
func (w waiting) heldComment(ctx context.Context, c bottool.HeldComment) (tells, error) {
	read := w.onPage
	if c.OnTask {
		read = w.onTask
	}
	out, err := read(ctx, c.Page)
	if err != nil {
		return tells{}, err
	}
	out.also = append(out.also, c.Mentions...)
	if c.Thread != "" {
		first, _, err := w.Held.Thread(ctx, c)
		if err != nil {
			return tells{}, err
		}
		if !document.IsPerson(first.Author) {
			out.wrote(first.Author, first.At)
		}
	}
	return out, nil
}

func (w waiting) heldSends(ctx context.Context) (heldSends, error) {
	to := heldSends{cardask.RefHeldMessage: {}, cardask.RefHeldTask: {}, cardask.RefHeldComment: {}}
	held, err := w.Messages.Held(ctx)
	if err != nil {
		return nil, err
	}
	for _, m := range held {
		to[cardask.RefHeldMessage][m.ID] = tells{also: []string{m.Recipient}}
	}
	if w.Held == nil {
		return to, nil
	}
	tasks, err := w.Held.List(ctx)
	if err != nil && !page.IsLocked(err) {
		return nil, err
	}
	keep := func(ref cardask.Ref, id string, one tells, err error) {
		if err != nil {
			slog.InfoContext(ctx, "a held send is told of here alone, since whose words it shows is not known", "err", err)
			return
		}
		to[ref][id] = one
	}
	for _, t := range tasks {
		if t.State != bottool.TaskHeld || t.Organization {
			// Who wrote a page of an organization is not known here.
			continue
		}
		one, err := w.heldTask(ctx, t)
		keep(cardask.RefHeldTask, t.ID, one, err)
	}
	comments, err := w.Held.Comments(ctx)
	if err != nil && !page.IsLocked(err) {
		return nil, err
	}
	for _, c := range comments {
		if c.State != bottool.TaskHeld || c.Organization {
			continue
		}
		one, err := w.heldComment(ctx, c)
		keep(cardask.RefHeldComment, c.ID, one, err)
	}
	return to, nil
}

// at is what one of these tells of that bot itself made at a time, as a
// Waiting has it.
func (t tells) at(bot string, at time.Time) []remote.Made {
	return append([]remote.Made{{Bot: bot, At: at}}, t.made...)
}

// cards are those the Inbox lists: a cowork question is listed as the
// task it is, and what a card only points at while its asked text is
// unread is listed where it waits.
func (w waiting) cards(ctx context.Context, _ map[string]string, to heldSends) ([]remote.Waiting, error) {
	cards, err := w.Cards.OpenCards(ctx)
	if err != nil {
		return nil, err
	}
	var all []remote.Waiting
	for _, c := range cards {
		if c.Kind == card.KindCall || c.RefKind == cardask.RefQuestion || c.Unread && c.RefKind != "" {
			continue
		}
		of, known := to[c.RefKind][c.Ref]
		if _, send := to[c.RefKind]; send && !known {
			// Held since they were read, or decided, or of words nobody knows.
			continue
		}
		all = append(all, waitingCard(c, of))
	}
	return all, nil
}

// cardKey begins the Key of a card.
const cardKey = "card:"

// cardChat is the chat that a card is in, a bot's first one where it says
// none.
func cardChat(c cardask.Card) string { return cmp.Or(c.Chat, c.Bot) }

// waitingCard is c as the devices may be told of it. Whom a contact card
// offers is told by name, as whom a held send is to.
func waitingCard(c cardask.Card, of tells) remote.Waiting {
	one := remote.Waiting{
		Key: cardKey + c.ID, Kind: string(c.Kind), Bot: c.Bot, Chat: cardChat(c), Turn: c.Task,
		Also: slices.Concat(of.also, c.Contacts), Made: of.at(c.Bot, c.AskedAt),
		Text: c.Message, At: c.AskedAt, Digest: c.Revision, State: string(c.State), Press: c.Press,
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
	if a := c.Answer; a != nil {
		one.Answer = &format.EntryAnswer{
			Action: string(a.Action), Pick: a.Pick, Words: a.Words, At: a.At.UnixMilli(), Device: c.Device,
		}
	}
	return one
}

// cardsOf are the choices of a chat of bot's. Whom a send that is
// decided was to is not known here any more, so it is not among them.
func (w waiting) cardsOf(ctx context.Context, bot, chat string) ([]remote.Waiting, error) {
	cards, err := w.Cards.Cards(ctx, bot)
	if err != nil {
		return nil, err
	}
	var all []remote.Waiting
	for _, c := range cards {
		// A call is answered on this PC alone, and shown nowhere else.
		if c.RefKind == "" && c.Kind != card.KindCall && cardChat(c) == chat {
			all = append(all, waitingCard(c, tells{}))
		}
	}
	return all, nil
}

func (w waiting) answer(ctx context.Context, press remote.Press) error {
	cards, err := w.Cards.Cards(ctx, press.Bot)
	if err != nil {
		return err
	}
	at := slices.IndexFunc(cards, func(c cardask.Card) bool { return cardKey+c.ID == press.Card })
	if at < 0 {
		return remote.ErrNoBot
	}
	c := cards[at]
	answer := card.Answer{Action: card.Action(press.Action), Pick: press.Pick, Words: press.Words}
	_, err = w.Cards.AnswerAway(ctx, c.ID, press.Digest, answer, saidOf(c, answer, w.Speech.Tongue(ctx)),
		cardask.Away{Device: press.Device, Press: press.ID})
	var ended *cardask.Ended
	switch {
	case errors.As(err, &ended) && ended.Sent:
		slog.WarnContext(ctx, "a send that another device let go is done, and not all of its answer was kept", "err", err)
		return nil
	case errors.As(err, &ended):
		// It could no longer be sent as it was shown, so nothing went.
		return remote.ErrCardChanged
	case errors.Is(err, card.ErrChanged), errors.Is(err, card.ErrAnswered), errors.Is(err, card.ErrWithdrawn):
		return remote.ErrCardChanged
	case errors.Is(err, cardask.ErrHere):
		return remote.ErrAnswerHere
	case errors.Is(err, bottool.ErrHeldUnsure), errors.Is(err, bottool.ErrCommentUnsure):
		return remote.ErrMayHaveGone
	case errors.Is(err, card.ErrAnswer), errors.Is(err, cardask.ErrSaid):
		return format.ErrWord
	}
	return err
}

// saidOf is what the chat says of an answer to c, as the card's screen
// words it (chosen in lib/design's chat/card/port.ts). A press of
// no button of c says nothing, and is refused.
func saidOf(c cardask.Card, a card.Answer, t Tongue) string {
	switch {
	case a.Action != card.Accept:
		return unansweredWords(t, a.Action == card.Cancel)
	case a.Words != "":
		return a.Words
	case c.Kind == card.KindSend:
		return sendWords(t, a.Pick == card.AllowOnce)
	}
	for _, f := range c.Facts {
		if f.Name == card.FactName && f.Of == a.Pick {
			return f.Value
		}
	}
	for _, b := range c.Choices {
		if b.Const == a.Pick {
			return b.Title
		}
	}
	return ""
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

func (w waiting) messages(ctx context.Context, names map[string]string, _ heldSends) ([]remote.Waiting, error) {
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

func (w waiting) tasks(ctx context.Context, names map[string]string, sends heldSends) ([]remote.Waiting, error) {
	held, err := w.Inbox.HeldTasks(ctx)
	if err != nil {
		return nil, err
	}
	var all []remote.Waiting
	for _, t := range held {
		of, known := sends[cardask.RefHeldTask][t.ID]
		if !known {
			continue
		}
		all = append(all, remote.Waiting{
			Key: "held-task:" + t.ID, Kind: waitingHeld, Bot: t.Bot, Also: of.also, Made: of.at(t.Bot, t.HeldAt),
			Title: t.Title, Text: t.Body, Facts: named(names, []string{t.To}), At: t.HeldAt,
		})
	}
	return all, nil
}

func (w waiting) comments(ctx context.Context, names map[string]string, sends heldSends) ([]remote.Waiting, error) {
	held, err := w.Inbox.HeldComments(ctx)
	if err != nil {
		return nil, err
	}
	var all []remote.Waiting
	for _, c := range held {
		of, known := sends[cardask.RefHeldComment][c.ID]
		if !known {
			continue
		}
		all = append(all, remote.Waiting{
			Key: "held-comment:" + c.ID, Kind: waitingHeld, Bot: c.Bot, Also: of.also, Made: of.at(c.Bot, c.HeldAt),
			Title: c.Title, Text: c.Body, Facts: named(names, c.Mentions), At: c.HeldAt,
		})
	}
	return all, nil
}

func (w waiting) grants(ctx context.Context, names map[string]string, _ heldSends) ([]remote.Waiting, error) {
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

func (w waiting) asks(ctx context.Context, _ map[string]string, _ heldSends) ([]remote.Waiting, error) {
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
func (w waiting) cowork(ctx context.Context, _ map[string]string, _ heldSends) ([]remote.Waiting, error) {
	if w.moved() {
		return w.records(ctx)
	}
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
		of, err := w.onPage(ctx, t.Page)
		if err != nil {
			slog.InfoContext(ctx, "a task is told of here alone, since whose words it has is not known", "err", err)
			continue
		}
		if t.Last.By.Bot {
			of.wrote(t.Last.By.ID, t.Last.At)
		}
		all = append(all, remote.Waiting{
			Key: "task:" + t.Page, Kind: waitingTask, Bot: bot.ID, Also: of.also,
			Title: t.Title, Text: t.Last.Note, At: t.Last.At, Made: append([]remote.Made{}, of.made...),
		})
	}
	return all, nil
}

// records are cowork's once the tasks have moved, read off their
// records.
func (w waiting) records(ctx context.Context) ([]remote.Waiting, error) {
	kept, _, err := w.Records.List(ctx)
	if page.IsLocked(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var all []remote.Waiting
	for _, t := range kept {
		if t.Rules().StageFor(participant.OwnerID) != task.StageYours {
			continue
		}
		last := t.LastMove()
		bot := last.By
		if document.IsPerson(bot) {
			bot = t.RequestedBy
		}
		if bot == "" || document.IsPerson(bot) {
			continue
		}
		of := onRecord(t)
		all = append(all, remote.Waiting{
			Key: "task:" + t.ID, Kind: waitingTask, Bot: bot, Also: of.also,
			Title: t.Title, Text: last.Note, At: last.At, Made: append([]remote.Made{}, of.made...),
		})
	}
	return all, nil
}
