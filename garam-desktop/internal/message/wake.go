package message

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/lib/errorx"
)

// The limits of the wakes between the owner's bots (ADR-0450 decision
// 17). An hour is the last 60 minutes.
const (
	// WakeDepth is the deepest a chain still wakes at.
	WakeDepth = 20
	// WakesPerHour is how many wakes a bot takes.
	WakesPerHour = 60
	// PairWakesPerHour is how many of them may name one sender with no
	// word of the owner's to the bot in between.
	PairWakesPerHour = 20

	wakeWindow = time.Hour
	// senderRunes is the most of a sender's name a wake's line gives.
	senderRunes = 40
)

// WakeEvent is something that happened to Bot and may wake it: Sender
// sent it the message Ref.
type WakeEvent struct {
	ID               int64
	Bot, Sender, Ref string
}

// WithWaking has a message between bots wake its recipient. may says
// whether a bot may wake another and be woken: one of this PC's,
// registered with no organization and isolated. Without it nothing
// wakes.
func WithWaking(may func(ctx context.Context, bot string) (bool, error)) Option {
	return func(s *service) { s.waking = may }
}

// wake announces to each bot with nothing to do what waits for it, in
// one line that carries none of it (decisions 2 and 3). Nothing is
// announced while the owner's stop switch is on.
func (s *service) wake(ctx context.Context) error {
	if s.waking == nil {
		return nil
	}
	s.deciding.Lock()
	defer s.deciding.Unlock()

	held, err := s.repository.StopSwitch(ctx)
	if err != nil || held.On {
		return err
	}
	if err := s.repository.SettleWakes(ctx); err != nil {
		return err
	}
	events, err := s.repository.WakeEvents(ctx)
	if err != nil {
		return err
	}
	bots := map[string][]WakeEvent{}
	var order []string
	for _, e := range events {
		if _, ok := bots[e.Bot]; !ok {
			order = append(order, e.Bot)
		}
		bots[e.Bot] = append(bots[e.Bot], e)
	}
	var failed []error
	for _, bot := range order {
		if err := s.wakeBot(ctx, bot, bots[bot]); err != nil {
			failed = append(failed, errorx.Wrap(err, fmt.Sprintf("wake %s", bot)))
		}
	}
	return errors.Join(failed...)
}

// announced is an event a wake may name, with the message it is of.
type announced struct {
	event   WakeEvent
	message Message
}

// wakeBot wakes bot by those of events that may wake it now. What the
// hour holds back stays for a later pass, what a chain's depth holds
// back waits for the owner, and both are told to the owner once
// (decision 20).
func (s *service) wakeBot(ctx context.Context, bot string, events []WakeEvent) error {
	now := s.now()
	made, err := s.repository.WakesSince(ctx, bot, now.Add(-wakeWindow))
	if err != nil {
		return err
	}
	word, err := s.repository.OwnersWord(ctx, bot)
	if err != nil {
		return err
	}
	pairSince := now.Add(-wakeWindow)
	if word.After(pairSince) {
		pairSince = word
	}
	var named []announced
	var dropped []int64
	limited := false
	for _, e := range events {
		m, may, err := s.mayWake(ctx, e)
		if err != nil {
			return err
		}
		if !may {
			dropped = append(dropped, e.ID)
			continue
		}
		if m.Depth > WakeDepth {
			dropped, limited = append(dropped, e.ID), true
			continue
		}
		pair, err := s.repository.WakesNaming(ctx, bot, e.Sender, pairSince)
		if err != nil {
			return err
		}
		if made >= WakesPerHour || pair >= PairWakesPerHour {
			limited = true
			continue
		}
		named = append(named, announced{event: e, message: m})
	}
	if err := s.repository.DropWakeEvents(ctx, dropped); err != nil {
		return err
	}
	if err := s.repository.Limit(ctx, bot, limited); err != nil || len(named) == 0 {
		return err
	}
	return s.announce(ctx, bot, named)
}

// mayWake is the one rule of who wakes whom (decisions 4 to 8). It
// answers the message of the event, and false for every case it does
// not know: a sender or a bot it cannot vouch for, a message with a
// mark, and a bot that is registered or not isolated.
func (s *service) mayWake(ctx context.Context, e WakeEvent) (Message, bool, error) {
	m, err := s.repository.Message(ctx, e.Ref)
	if errors.Is(err, ErrUnknown) {
		return Message{}, false, nil
	}
	if err != nil {
		return Message{}, false, err
	}
	if m.Sender != e.Sender || m.Recipient != e.Bot || e.Sender == e.Bot || m.Marks.Outside() {
		return m, false, nil
	}
	for _, id := range []string{e.Sender, e.Bot} {
		p, err := s.participants.Resolve(ctx, id)
		if errorx.IsKind(err, errorx.KindNotFound) {
			return m, false, nil
		}
		if err != nil {
			return m, false, err
		}
		if p.ID != id || p.Kind != participant.KindBot {
			return m, false, nil
		}
		may, err := s.waking(ctx, id)
		if err != nil || !may {
			return m, false, err
		}
	}
	return m, true, nil
}

// announce gives bot one wake for all of named: a turn of its chat with
// the owner, in the deepest chain among them (decisions 6 and 18).
func (s *service) announce(ctx context.Context, bot string, named []announced) error {
	deepest := named[0].message
	var senders []string
	var ids []int64
	for _, a := range named {
		ids = append(ids, a.event.ID)
		if !slices.Contains(senders, a.event.Sender) {
			senders = append(senders, a.event.Sender)
		}
		if a.message.Depth > deepest.Depth {
			deepest = a.message
		}
	}
	names := make([]string, len(senders))
	for i, id := range senders {
		p, err := s.participants.Resolve(ctx, id)
		if err != nil {
			return err
		}
		names[i] = senderName(p.Name)
	}
	m := s.message(KindChat, participant.OwnerID, bot, wakeLine(len(named), names), "")
	m.Chain, m.Depth = deepest.Chain, deepest.Depth
	m.ByItself, m.Wake = true, true
	return s.repository.AddWake(ctx, m, ids, senders)
}

// wakeLine is all a wake says: how many messages came and from whom.
func wakeLine(count int, names []string) string {
	noun := "messages"
	if count == 1 {
		noun = "message"
	}
	return fmt.Sprintf("[From garam, not the owner] %d new %s: %s. Read them with your inbox tools.",
		count, noun, strings.Join(names, ", "))
}

// senderName is name as a wake's line gives it: a name is another's
// text, so it is one line, of bounded length, with no control character
// (decision 2).
func senderName(name string) string {
	name = strings.Join(strings.FieldsFunc(name, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.In(r, unicode.Cc, unicode.Cf)
	}), " ")
	if runes := []rune(name); len(runes) > senderRunes {
		return string(runes[:senderRunes]) + "…"
	}
	return name
}

// Woken implements Service.
func (s *service) Woken(ctx context.Context, bot, task string) (bool, error) {
	running, err := s.inHand(ctx, bot, task, "read")
	if errors.Is(err, ErrNoTask) {
		return false, nil
	}
	return running.Message.Wake, err
}

// TellLimited implements Service.
func (s *service) TellLimited(ctx context.Context, tell func(bot string) error) error {
	bots, err := s.repository.ClaimLimited(ctx)
	if err != nil {
		return err
	}
	var failed []error
	for _, bot := range bots {
		failed = append(failed, tell(bot))
	}
	return errors.Join(failed...)
}
