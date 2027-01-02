package ask

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/lib/card"
)

// Service asks and answers cards, one at a time, so a card is answered
// once. What it reads and writes of the messages is under the lock
// every decision of theirs is made under, so no held message is decided
// beside it.
type Service struct {
	mu          sync.Mutex
	repository  Repository
	messages    Messages
	permissions Permissions
	world       World
	now         func() time.Time
	// handing holds the calls that are being made now, by card. One kept
	// as handed over that is not here was cut short.
	handing map[string]bool
}

// NewService returns the Service over its parts, which tells the time
// by now.
func NewService(
	repository Repository, messages Messages, permissions Permissions, world World, now func() time.Time,
) *Service {
	return &Service{repository: repository, messages: messages, permissions: permissions, world: world, now: now,
		handing: map[string]bool{}}
}

// turn answers the turn task of bot's, which is of the owner's chat and
// has asked nothing yet.
func (s *Service) turn(ctx context.Context, bot, task string) error {
	m, ok, err := s.messages.InHandIn(ctx, bot, task)
	if err != nil {
		return err
	}
	if !ok || !message.OfOwnersChat(m, bot) {
		return ErrOwnersChat
	}
	all, err := s.repository.Of(ctx, bot)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(all, func(r Row) bool { return r.Task == task && r.Kind != card.KindSend && r.Kind != card.KindCall }) {
		return ErrAsked
	}
	return nil
}

// locked runs f holding both locks.
func (s *Service) locked(f func() error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.messages.Deciding(f)
}

// Askable refuses a turn that may not ask, before anything is made for
// its card.
func (s *Service) Askable(ctx context.Context, bot, task string) error {
	return s.locked(func() error { return s.turn(ctx, bot, task) })
}

// Ask keeps the card bot asks d with in the turn task, and takes back
// the one it asked before.
func (s *Service) Ask(ctx context.Context, bot, task string, d card.Draft) error {
	if err := card.Check(d); err != nil {
		return err
	}
	// A connector's request is filed by the messages themselves, outside
	// the lock they file it under.
	ref := ""
	if d.Kind == card.KindConnector {
		if err := s.Askable(ctx, bot, task); err != nil {
			return err
		}
		var err error
		if ref, err = s.file(ctx, bot, d.Refs[0]); err != nil {
			return err
		}
	}
	world := s.memo()
	if d.Kind == card.KindSkill {
		// Read again under the lock, from world.
		for _, id := range d.Refs {
			_, _, _ = world.Skill(ctx, bot, id)
		}
	}
	if d.Kind == card.KindContact {
		// keep reads them again under the lock, from world.
		_, _ = world.Contacts(ctx, bot, d.Refs)
	}
	return s.locked(func() error {
		if err := s.turn(ctx, bot, task); err != nil {
			return err
		}
		r := s.row(bot, task, d.Kind, d.Message)
		r.Context, r.Multiple = d.Context, d.Multiple
		var e effect
		switch d.Kind {
		case card.KindChoose:
			for i, c := range d.Choices {
				r.Choices = append(r.Choices, card.Choice{
					Const: strconv.Itoa(i), Title: c.Title, Note: c.Note, Recommended: c.Recommended,
				})
			}
		case card.KindContact:
			e.Targets = d.Refs
			for i := range d.Refs {
				r.Choices = append(r.Choices, card.Choice{Const: strconv.Itoa(i)})
			}
		case card.KindConnector:
			e.Connector, r.RefKind, r.Ref = d.Refs[0], RefGrant, ref
			r.Choices = []card.Choice{{Const: card.AllowAlways}, {Const: card.RejectOnce}}
		case card.KindSkill:
			e.Bot = bot
			for i, id := range d.Refs {
				offer, ok, err := world.Skill(ctx, bot, id)
				switch {
				case err != nil:
					return err
				case !ok:
					return ErrNoSkill
				case offer.Given:
					return ErrHasSkill
				}
				e.Skills = append(e.Skills, offer.Pin)
				r.Choices = append(r.Choices, card.Choice{Const: strconv.Itoa(i)})
			}
		default:
			return card.ErrDraft
		}
		err := s.keep(ctx, world, r, e, true)
		if errors.Is(err, errGone) {
			return ErrNobody
		}
		return err
	})
}

// file files the request for bot to be given the connector, or answers
// the one filed already.
func (s *Service) file(ctx context.Context, bot, connector string) (string, error) {
	if _, ok, err := s.world.Connector(ctx, connector); err != nil || !ok {
		if err != nil {
			return "", err
		}
		return "", ErrNoConnector
	}
	switch err := s.messages.UseTool(ctx, bot, connector); {
	case err == nil:
		return "", ErrGiven
	case !errors.Is(err, message.ErrNeedsGrant):
		return "", err
	}
	return s.request(ctx, bot, connector)
}

// Question keeps the card of the question the turn task asked on the
// task page, with its buttons: d is the card's words, its context and
// choices included.
func (s *Service) Question(ctx context.Context, bot, task, page, question string, d card.Draft) error {
	world := s.memo()
	_, _ = world.Asking(ctx, page, question)
	return s.locked(func() error {
		if err := s.turn(ctx, bot, task); err != nil {
			return err
		}
		r := s.row(bot, task, card.KindChoose, d.Message)
		r.Context, r.Multiple = d.Context, d.Multiple
		for i, b := range d.Choices {
			r.Choices = append(r.Choices, card.Choice{
				Const: strconv.Itoa(i), Title: b.Title, Note: b.Note, Recommended: b.Recommended,
			})
		}
		r.RefKind, r.Ref = RefQuestion, page
		return s.keep(ctx, world, r, effect{Page: page, Question: question}, true)
	})
}

// Held makes the card of a send of bot's that waits for the owner,
// where the turn task is of the owner's chat. One held outside a
// chat waits in the inbox alone.
func (s *Service) Held(ctx context.Context, bot, task string, ref Ref, id string) error {
	world := s.memo()
	if ref != RefHeldMessage {
		_, _, _ = world.Held(ctx, ref, id)
	}
	return s.locked(func() error {
		m, ok, err := s.messages.InHandIn(ctx, bot, task)
		if err != nil || !ok || !message.OfOwnersChat(m, bot) {
			return err
		}
		all, err := s.repository.Of(ctx, bot)
		if err != nil {
			return err
		}
		if slices.ContainsFunc(all, func(r Row) bool { return r.RefKind == ref && r.Ref == id }) {
			return nil
		}
		r := s.row(bot, m.ID, card.KindSend, "")
		r.RefKind, r.Ref = ref, id
		return s.keep(ctx, world, r, effect{}, false)
	})
}

func (s *Service) row(bot, task string, k card.Kind, text string) Row {
	return Row{Card: Card{
		Card: card.Card{
			ID: rand.Text(), Kind: k, Message: text, State: card.StateOpen, AskedAt: s.now().UTC(),
		},
		Bot: bot, Task: task,
	}}
}

func encoded(e effect) ([]byte, error) { return json.Marshal(e) }

func decoded(raw []byte) (effect, error) {
	var e effect
	err := json.Unmarshal(raw, &e)
	return e, err
}

// keep reads r's facts, takes its revision and keeps it.
func (s *Service) keep(ctx context.Context, w World, r Row, e effect, withdraw bool) error {
	data, err := encoded(e)
	if err != nil {
		return err
	}
	r.Effect = data
	if r.Facts, err = kinds[r.Kind].facts(s, ctx, w, r, e); err != nil {
		return err
	}
	if r.Kind == card.KindSend {
		r.Choices = sendChoices(r.Facts)
	}
	if r.Kind == card.KindCall {
		r.Choices = callChoices(e)
	}
	r.Revision = card.Revision(r.Card.Card, r.Effect)
	return s.repository.Add(ctx, r, withdraw)
}

// ahead makes the reads of r's facts that may wait on a server, before
// the messages' lock is held. Their answers, a failure included, stay in
// w.
func (s *Service) ahead(ctx context.Context, w World, r Row) {
	var e effect
	if r.State == card.StateOpen && json.Unmarshal(r.Effect, &e) == nil {
		_, _ = kinds[r.Kind].facts(s, ctx, w, r, e)
	}
}

// read reads r's facts again: it is withdrawn where its target is gone,
// and kept with its new revision where they changed.
func (s *Service) read(ctx context.Context, w World, r Row) (Row, effect, error) {
	e, err := decoded(r.Effect)
	if err != nil {
		return r, e, err
	}
	if r.Kind == card.KindCall && e.Call.State == callHanding && !s.handing[r.ID] {
		e.Call.State = callNotKnown
		if r.Effect, err = encoded(e); err != nil {
			return r, e, err
		}
	}
	if current := kinds[r.Kind].current; current != nil {
		if e, err = current(ctx, w, r.Bot, e); err != nil {
			return r, e, err
		}
		if r.Effect, err = encoded(e); err != nil {
			return r, e, err
		}
	}
	facts, err := kinds[r.Kind].facts(s, ctx, w, r, e)
	if errors.Is(err, errGone) {
		at := s.now()
		r.State, r.Gone, r.EndedAt = card.StateWithdrawn, true, &at
		return r, e, s.repository.Withdraw(ctx, r.ID, at)
	}
	if err != nil {
		return r, e, err
	}
	r.Facts = facts
	if r.Kind == card.KindSend {
		r.Choices = sendChoices(facts)
	}
	if r.Kind == card.KindCall {
		r.Choices = callChoices(e)
	}
	if revision := card.Revision(r.Card.Card, r.Effect); revision != r.Revision {
		r.Revision = revision
		return r, e, s.repository.Change(ctx, r)
	}
	return r, e, nil
}

// Cards answers the cards of the owner's chat with bot, the open ones
// as they stand now.
func (s *Service) Cards(ctx context.Context, bot string) ([]Card, error) {
	return s.list(ctx, func() ([]Row, error) { return s.repository.Of(ctx, bot) })
}

// OpenCards answers every card that waits for the owner.
func (s *Service) OpenCards(ctx context.Context) ([]Card, error) {
	all, err := s.list(ctx, func() ([]Row, error) { return s.repository.Open(ctx) })
	return slices.DeleteFunc(all, func(c Card) bool { return c.State != card.StateOpen }), err
}

// contacts is r's card with the IDs its buttons stand for.
func contacts(r Row) Card {
	var e effect
	if r.Kind == card.KindContact && json.Unmarshal(r.Effect, &e) == nil {
		r.Contacts = e.Targets
	}
	return r.Card
}

func (s *Service) list(ctx context.Context, rows func() ([]Row, error)) ([]Card, error) {
	out := []Card{}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refuseDeferred(ctx)
	if err := s.repository.Purge(ctx, s.now().Add(-callKept)); err != nil {
		slog.WarnContext(ctx, "the old calls were not deleted", "error", err)
	}
	all, err := rows()
	if err != nil {
		return out, err
	}
	world := s.memo()
	for _, r := range all {
		s.ahead(ctx, world, r)
	}
	err = s.messages.Deciding(func() error {
		// Read again: a message may have been decided meanwhile.
		all, err := rows()
		if err != nil {
			return err
		}
		for _, r := range all {
			if r.State == card.StateOpen {
				read, _, err := s.read(ctx, world, r)
				if err == nil {
					_, err = s.messages.Turn(ctx, r.Task)
				}
				if err != nil {
					// One that cannot be read now is shown as it was
					// kept, and checked again as it is pressed.
					read = r
					read.Unread = true
				}
				r = read
			}
			out = append(out, contacts(r))
		}
		return nil
	})
	return out, err
}

// refuseDeferred refuses what the cards of deleted chats and bots
// pointed at, where that could not be read as they were deleted. One
// that still cannot be is left for the next read.
func (s *Service) refuseDeferred(ctx context.Context) {
	all, err := s.repository.Deferred(ctx)
	if err != nil {
		slog.WarnContext(ctx, "the held sends left to refuse could not be read", "error", err)
		return
	}
	for _, r := range all {
		if err := s.refuseHeld(ctx, r); err != nil {
			slog.DebugContext(ctx, "a held send of a deleted chat still waits to be refused", "card", r.ID, "error", err)
			continue
		}
		if err := s.repository.Drop(ctx, r.ID); err != nil {
			slog.WarnContext(ctx, "a refused card was not dropped", "card", r.ID, "error", err)
		}
	}
}

// refuseHeld refuses the held task or comment r points at. One that is
// gone already has nothing left to refuse.
func (s *Service) refuseHeld(ctx context.Context, r Row) error {
	_, waits, err := s.world.Held(ctx, r.RefKind, r.Ref)
	if err != nil || !waits {
		return err
	}
	return s.world.Decide(ctx, r.RefKind, r.Ref, Decision{})
}

// HasOpen says whether bot has asked a card in its chat that is still
// open. A held send is none.
func HasOpen(ctx context.Context, r Repository, bot, chat string) (bool, error) {
	all, err := r.Of(ctx, bot)
	return slices.ContainsFunc(all, func(one Row) bool {
		return one.Chat == chat && one.State == card.StateOpen && one.Kind != card.KindSend
	}), err
}

// Answer answers the card id as the person saw it at revision, and says
// it in the chat as said. Only a person's screen calls it. The bot goes
// on once the last open card of the asking turn is answered. It answers
// the card as it stands, with card.ErrChanged where it changed.
func (s *Service) Answer(
	ctx context.Context, id, revision string, a card.Answer, said string,
) (Card, error) {
	return s.answer(ctx, id, revision, a, said, Away{})
}

// AnswerAway is Answer for the owner on another of their devices, whose
// screen answers a choice, and a held send for the moment (ADR-0447
// section 8). What the answer starts, and what it lets go, began away
// from this PC (ADR-0457 decision 22).
func (s *Service) AnswerAway(
	ctx context.Context, id, revision string, a card.Answer, said string, from Away,
) (Card, error) {
	r, err := s.repository.Get(ctx, id)
	if err != nil {
		return Card{}, err
	}
	if from.Press == "" || !answersAway(r, a) {
		return Card{}, ErrHere
	}
	return s.answer(ctx, id, revision, a, said, from)
}

// answersAway says whether another device may answer r with a.
func answersAway(r Row, a card.Answer) bool {
	switch r.Kind {
	case card.KindChoose, card.KindContact:
		// A task's question is answered on the task.
		return r.RefKind == ""
	case card.KindSend:
		return a.Action == card.Accept && (a.Pick == card.AllowOnce || a.Pick == card.RejectOnce)
	}
	return false
}

func (s *Service) answer(
	ctx context.Context, id, revision string, a card.Answer, said string, from Away,
) (Card, error) {
	if before, err := s.repository.Get(ctx, id); err != nil {
		return Card{}, err
	} else if before.Kind == card.KindCall {
		return s.answerCall(ctx, id, revision, a, said)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var (
		r     Row
		e     effect
		w     Writes
		out   Card
		asked message.Message
	)
	world := s.memo()
	before, err := s.repository.Get(ctx, id)
	if err != nil {
		return out, err
	}
	s.ahead(ctx, world, before)
	check := func() error {
		var err error
		if r, err = s.repository.Get(ctx, id); err != nil {
			return err
		}
		if r.State == card.StateOpen {
			if r, e, err = s.read(ctx, world, r); err != nil {
				return err
			}
		}
		out = contacts(r)
		a.By, a.At = participant.OwnerID, s.now().UTC()
		answered, err := card.Answered(r.Card.Card, revision, a)
		if err != nil {
			return err
		}
		if said = strings.TrimSpace(said); said == "" {
			return ErrSaid
		}
		// What is kept and told is the answer as the card takes it.
		a = *answered.Answer
		r.Card.Card, r.Device, r.Press = answered, from.Device, from.Press
		w = Writes{Card: id, Answer: a, Away: from, Bot: r.Bot}
		if asked, err = s.messages.Turn(ctx, r.Task); err != nil {
			return err
		}
		// The message is made before the press, so that nothing is done
		// whose answer could not then be said.
		w.Message, err = s.following(ctx, r, e, asked, said, &w)
		return err
	}
	press := func() error { return kinds[r.Kind].press(s, ctx, r, e, a, &w) }
	commit := func() error {
		done, err := s.repository.Commit(ctx, w)
		if err == nil && !done {
			err = card.ErrAnswered
		}
		if err == nil {
			out = contacts(r)
		}
		return err
	}
	err = s.messages.Deciding(func() error {
		if err := check(); err != nil || outside(r) {
			return err
		}
		if err := press(); err != nil {
			return err
		}
		// A press that changed what is kept of its effect is told of by
		// what it now holds.
		if w.Effect != nil && w.Message != nil {
			pressed, err := decoded(w.Effect)
			if err != nil {
				return err
			}
			if w.Message, err = s.following(ctx, r, pressed, asked, said, &w); err != nil {
				return err
			}
		}
		return commit()
	})
	if err != nil || !outside(r) {
		return out, err
	}
	// A press outside the hub's database may wait on a server, which the
	// messages' lock is not held for. The store it goes to keeps where it
	// stands, so one cut short is never done again.
	pressed := press()
	// Where the owner's approval ended what was held short of what they
	// asked, the card is still answered: they pressed it.
	var ended *Ended
	if pressed != nil && !errors.As(pressed, &ended) {
		return out, pressed
	}
	// What went stays gone, so nothing cuts its answer short.
	ctx = context.WithoutCancel(ctx)
	err = s.messages.Deciding(func() error {
		if ended != nil && !ended.Sent {
			r.Unsent, w.Unsent = true, true
			said := w.Message
			if said != nil {
				var err error
				if w.Message, err = s.following(ctx, r, e, asked, said.Body, &w); err != nil {
					return err
				}
			}
		}
		return commit()
	})
	if err != nil && r.Kind == card.KindSend && a.Action == card.Accept && a.Pick != card.RejectOnce && (ended == nil || ended.Sent) {
		return out, &Ended{Sent: true, Err: errors.Join(pressed, err)}
	}
	return out, errors.Join(pressed, err)
}

// Answered says whether a card of bot's chat holds the answer to the
// question of the task of the page, which the bot is told by the card.
func (s *Service) Answered(ctx context.Context, bot, page, question string) (bool, error) {
	all, err := s.repository.Of(ctx, bot)
	if err != nil {
		return false, err
	}
	for _, r := range all {
		if r.RefKind != RefQuestion || r.Ref != page || r.State != card.StateAnswered {
			continue
		}
		e, err := decoded(r.Effect)
		if err != nil {
			return false, err
		}
		if e.Question == question {
			return true, nil
		}
	}
	return false, nil
}

// outside says whether r's press is kept outside the hub's database.
func outside(r Row) bool {
	return r.RefKind == RefHeldTask || r.RefKind == RefHeldComment || r.RefKind == RefQuestion
}

func (r Row) away() Away { return Away{Device: r.Device, Press: r.Press} }

// Marks are those of what an answer given there starts and lets go.
func (a Away) Marks() message.Marks {
	if a.Press == "" {
		return 0
	}
	return message.MarkAway
}

// following is the owner's next message, which tells the bot of every
// answer in the card's chat it was not told of. It is nil while the asking turn has
// another card open. It bears the marks of each turn whose card it tells
// of, since what the card says is that turn's, and began away where one
// of the answers did.
func (s *Service) following(
	ctx context.Context, r Row, e effect, asked message.Message, said string, w *Writes,
) (*message.Message, error) {
	all, err := s.repository.Of(ctx, r.Bot)
	if err != nil {
		return nil, err
	}
	var tell []telling
	for _, one := range all {
		switch {
		case one.ID == r.ID || one.Chat != r.Chat:
		case one.Task == r.Task && one.State == card.StateOpen:
			return nil, nil
		case untold(one):
			var other effect
			if err := json.Unmarshal(one.Effect, &other); err != nil {
				return nil, err
			}
			turn, err := s.messages.Turn(ctx, one.Task)
			if errors.Is(err, message.ErrUnknown) {
				// What the turn bore is not known any more.
				continue
			}
			if err != nil {
				return nil, err
			}
			asked.Marks |= turn.Marks | one.away().Marks() | heard(other)
			tell = append(tell, telling{one, other})
		}
	}
	asked.Marks |= r.away().Marks() | heard(e)
	tell = append(tell, telling{r, e})
	body := said
	if w.Answer.Words != "" {
		body = w.Answer.Words
	}
	next, err := s.messages.Following(asked, body, r.ID, s.noted(tell, body), w.Answer.Words == "")
	if err != nil {
		return nil, err
	}
	for _, t := range tell {
		w.Told = append(w.Told, t.row.ID)
	}
	return &next, nil
}

// Forget drops the cards of the owner's chat with bot, and refuses what
// an open one points at: the chat or the bot is being deleted.
func (s *Service) Forget(ctx context.Context, bot string) error {
	return s.forget(ctx, bot, func(Row) bool { return true },
		func() error { return s.repository.Delete(ctx, bot) })
}

// ForgetChat is Forget of the cards one chat of bot's held by until,
// which are deleted with what the chat held then.
func (s *Service) ForgetChat(ctx context.Context, bot, chat string, until time.Time) error {
	return s.forget(ctx, bot, func(r Row) bool { return r.Chat == chat && !r.AskedAt.After(until) },
		func() error { return s.repository.DeleteChat(ctx, chat, until) })
}

// forget refuses what the open cards of bot's that of holds for point
// at, and drops the cards by drop.
func (s *Service) forget(ctx context.Context, bot string, of func(Row) bool, drop func() error) error {
	return s.locked(func() error {
		all, err := s.repository.Of(ctx, bot)
		if err != nil {
			return err
		}
		for _, r := range all {
			if r.State != card.StateOpen || !of(r) {
				continue
			}
			w := Writes{Card: r.ID, Answer: card.Answer{Action: card.Decline, By: participant.OwnerID, At: s.now().UTC()}}
			switch r.RefKind {
			case RefGrant:
				w.Request, w.RequestState = r.Ref, message.RequestRefused
			case RefHeldMessage:
				w.Refuse = r.Ref
			case RefHeldTask, RefHeldComment:
				if err := s.refuseHeld(ctx, r); err != nil {
					// The delete goes on: it is refused once it can be.
					slog.WarnContext(ctx, "a held send is left to refuse", "bot", bot, "error", err)
					if err := s.repository.Defer(ctx, r.ID); err != nil {
						return err
					}
					continue
				}
			}
			if _, err := s.repository.Commit(ctx, w); err != nil {
				return err
			}
		}
		return drop()
	})
}
