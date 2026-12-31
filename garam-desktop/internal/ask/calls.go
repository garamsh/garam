package ask

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
	"github.com/garamsh/garam/lib/card"
)

// The limits of a call that waits (ADR-0483 decisions 6, 11 and 17).
const (
	maxArguments = 64 << 10
	maxCalls     = 20
	// maxAnswer bounds what of a service's answer is told to the bot and
	// kept.
	maxAnswer = 256 << 10
	// callWaits is how long an ask waits, and callKept how long its
	// arguments and answer are kept after it ended.
	callWaits = 7 * 24 * time.Hour
	callKept  = 30 * 24 * time.Hour
)

// The facts of a call besides card.FactName, which is the connector's.
const (
	FactServer    = "server"
	FactTool      = "tool"
	FactArguments = "arguments"
	// FactState is where the call stands, one of the call* states.
	FactState = "state"
	// FactReason is what a call that was not sent, or is not known, was
	// answered with.
	FactReason = "reason"
)

// Where a call stands.
const (
	callWaiting  = "waiting"
	callHanding  = "handing"
	callNotSent  = "not_sent"
	callNotKnown = "not_known"
	callDone     = "done"
	callDenied   = "denied"
	// callEnded is one that may have been done and is not sent again.
	callEnded = "ended"
)

// call is one call of a connector, whole.
type call struct {
	Connector string          `json:"connector"`
	Server    string          `json:"server"`
	Tool      string          `json:"tool"`
	Arguments json.RawMessage `json:"arguments,omitempty"`
	State     string          `json:"state"`
	// Tries counts the presses that handed it over, so that a press made
	// before the last one is of another revision.
	Tries  int    `json:"tries,omitempty"`
	Reason string `json:"reason,omitempty"`
	Answer string `json:"answer,omitempty"`
}

// CallDraft is the call a bot makes of a connector.
type CallDraft struct {
	Connector, Tool string
	Arguments       json.RawMessage
}

// AskCall keeps d, which bot made in the turn task, to wait for the
// owner's press.
func (s *Service) AskCall(ctx context.Context, bot, task string, d CallDraft) error {
	if len(d.Arguments) > maxArguments {
		return ErrCallLarge
	}
	server, ok, err := s.world.Server(ctx, d.Connector)
	if err != nil || !ok {
		if err != nil {
			return err
		}
		return ErrNoConnector
	}
	world := s.memo()
	return s.locked(func() error {
		m, ok, err := s.messages.InHandOf(ctx, bot)
		if err != nil {
			return err
		}
		if !ok || task == "" || m.ID != task || !message.OfOwnersChat(m, bot) {
			return ErrCallElsewhere
		}
		all, err := s.repository.Of(ctx, bot)
		if err != nil {
			return err
		}
		open := 0
		for _, r := range all {
			if r.Kind == card.KindCall && r.State == card.StateOpen {
				open++
			}
		}
		if open >= maxCalls {
			return ErrCallsFull
		}
		r := s.row(bot, task, card.KindCall, "")
		err = s.keep(ctx, world, r, effect{Call: &call{
			Connector: d.Connector, Server: server, Tool: d.Tool, Arguments: d.Arguments, State: callWaiting,
		}}, false)
		if errors.Is(err, errGone) {
			return ErrNoConnector
		}
		return err
	})
}

// Stopped ends the calls the turn task asked that no press has handed
// over: a person stopped its work.
func (s *Service) Stopped(ctx context.Context, task string) error {
	return s.locked(func() error {
		all, err := s.repository.Open(ctx)
		if err != nil {
			return err
		}
		for _, r := range all {
			if r.Kind != card.KindCall || r.Task != task || s.handing[r.ID] {
				continue
			}
			if err := s.repository.Withdraw(ctx, r.ID); err != nil {
				return err
			}
		}
		return nil
	})
}

// callFacts is the whole of the call. It is gone where it may no longer
// be made: the connector went or is at another address, the bot lost it
// or a rule blocks it, or nobody answered in time. One being made now
// is left to end.
func callFacts(s *Service, ctx context.Context, w World, r Row, e effect) ([]card.Fact, error) {
	c := e.Call
	name, ok, err := w.Connector(ctx, c.Connector)
	if err != nil {
		return nil, err
	}
	if c.State != callHanding {
		server, _, err := w.Server(ctx, c.Connector)
		if err != nil {
			return nil, err
		}
		may, err := s.may(ctx, r.Bot, c.Connector)
		if err != nil {
			return nil, err
		}
		if !ok || server != c.Server || !may || s.now().Sub(r.AskedAt) > callWaits {
			return nil, errGone
		}
	}
	facts := []card.Fact{
		{Name: card.FactName, Value: name},
		{Name: FactServer, Value: c.Server},
		{Name: FactTool, Value: c.Tool},
		{Name: FactArguments, Value: string(c.Arguments)},
		{Name: FactState, Value: c.State},
	}
	if c.Reason != "" {
		facts = append(facts, card.Fact{Name: FactReason, Value: c.Reason})
	}
	return facts, nil
}

func (s *Service) may(ctx context.Context, bot, connector string) (bool, error) {
	answer, err := s.permissions.Check(ctx, bot, permission.ActionToolCall, connector, permission.About{})
	return answer == permission.AnswerAllow, err
}

// callChoices are the buttons of a call by where it stands. One being
// made has none.
func callChoices(e effect) []card.Choice {
	switch e.Call.State {
	case callWaiting, callNotSent:
		return []card.Choice{{Const: card.AllowOnce}, {Const: card.RejectOnce}}
	case callNotKnown:
		return []card.Choice{{Const: card.SendAgain}, {Const: card.EndCall}}
	}
	return nil
}

// answerCall is a press of a call's card. An allowed call is kept as
// handed over before its server is dialled, and no lock is held while
// it is.
func (s *Service) answerCall(
	ctx context.Context, id, revision string, a card.Answer, said string,
) (Card, error) {
	if said = strings.TrimSpace(said); said == "" {
		return Card{}, ErrSaid
	}
	var (
		out  Card
		hand *call
	)
	err := s.locked(func() error {
		r, err := s.repository.Get(ctx, id)
		if err != nil {
			return err
		}
		var e effect
		if r.State == card.StateOpen {
			if r, e, err = s.read(ctx, s.memo(), r); err != nil {
				return err
			}
		}
		out = r.Card
		a.By, a.At = participant.OwnerID, s.now().UTC()
		answered, err := card.Answered(r.Card.Card, revision, a)
		if err != nil {
			return err
		}
		if a.Action != card.Accept || a.Pick == card.RejectOnce || a.Pick == card.EndCall {
			if e.Call.State == callNotKnown {
				e.Call.State = callEnded
			} else {
				e.Call.State = callDenied
			}
			r.Card.Card = answered
			out, err = s.closeCall(ctx, r, e, said)
			return err
		}
		e.Call.State, e.Call.Reason = callHanding, ""
		e.Call.Tries++
		s.handing[id] = true
		if out, err = s.changeCall(ctx, r, e); err != nil {
			delete(s.handing, id)
			return err
		}
		hand = e.Call
		return nil
	})
	if err != nil || hand == nil {
		return out, err
	}
	// The press is taken, so neither the screen's going nor the app's
	// closing cuts off the call or the keeping of how it ended.
	ctx = context.WithoutCancel(ctx)
	ended := s.world.Call(ctx, hand.Connector, hand.Tool, hand.Arguments)
	err = s.locked(func() error {
		delete(s.handing, id)
		r, err := s.repository.Get(ctx, id)
		// The chat was deleted while the call was made.
		if errors.Is(err, ErrUnknown) || err == nil && r.State != card.StateOpen {
			return nil
		}
		if err != nil {
			return err
		}
		e, err := decoded(r.Effect)
		if err != nil {
			return err
		}
		switch {
		case ended.Done:
			e.Call.State, e.Call.Answer = callDone, cut(ended.Text)
			a.By, a.At = participant.OwnerID, s.now().UTC()
			r.Card.Card.State, r.Answer = card.StateAnswered, &a
			out, err = s.closeCall(ctx, r, e, said)
			return err
		case ended.NotSent:
			e.Call.State = callNotSent
		default:
			e.Call.State = callNotKnown
		}
		e.Call.Reason = cut(ended.Text)
		out, err = s.changeCall(ctx, r, e)
		return err
	})
	return out, err
}

// changeCall keeps r, which stays open, as e now stands.
func (s *Service) changeCall(ctx context.Context, r Row, e effect) (Card, error) {
	var err error
	if r.Effect, err = encoded(e); err != nil {
		return r.Card, err
	}
	// The facts are of the call as it stands, though its connector went
	// while it was made: the next read ends it.
	name := ""
	for _, f := range r.Facts {
		if f.Name == card.FactName {
			name = f.Value
		}
	}
	r.Facts = []card.Fact{
		{Name: card.FactName, Value: name},
		{Name: FactServer, Value: e.Call.Server},
		{Name: FactTool, Value: e.Call.Tool},
		{Name: FactArguments, Value: string(e.Call.Arguments)},
		{Name: FactState, Value: e.Call.State},
	}
	if e.Call.Reason != "" {
		r.Facts = append(r.Facts, card.Fact{Name: FactReason, Value: e.Call.Reason})
	}
	r.Choices = callChoices(e)
	r.Revision = card.Revision(r.Card.Card, r.Effect)
	return r.Card, s.repository.Change(ctx, r)
}

// closeCall answers r's card and, where it was the last open one of its
// turn, tells the bot.
func (s *Service) closeCall(ctx context.Context, r Row, e effect, said string) (Card, error) {
	data, err := encoded(e)
	if err != nil {
		return r.Card, err
	}
	r.Effect = data
	w := Writes{Card: r.ID, Answer: *r.Answer, Bot: r.Bot, Effect: data}
	asked, err := s.messages.Turn(ctx, r.Task)
	if err != nil {
		return r.Card, err
	}
	if w.Message, err = s.following(ctx, r, e, asked, said, &w); err != nil {
		return r.Card, err
	}
	done, err := s.repository.Commit(ctx, w)
	if err == nil && !done {
		err = card.ErrAnswered
	}
	return r.Card, err
}

// heard are the marks of what a call's card tells the bot: what a
// service answered is outside words (ADR-0483 decision 12).
func heard(e effect) message.Marks {
	if e.Call != nil && e.Call.Answer+e.Call.Reason != "" {
		return message.MarkOutside
	}
	return 0
}

// callNote is garam's line to the bot on how its call ended.
func callNote(e effect) string {
	c := e.Call
	of := " your call of " + c.Tool + " at the connector " + c.Connector
	switch c.State {
	case callDone:
		return "They allowed" + of + ", and it was done. The service answered:\n" + message.Quote(c.Answer)
	case callEnded:
		return "It is not known whether" + of + " was done, and they ended it without sending it again. " +
			"Look before you try again."
	}
	return "They denied" + of + ", so nothing was done."
}

// cut is text as far as maxAnswer, said cut where there was more.
func cut(text string) string {
	if len(text) <= maxAnswer {
		return text
	}
	end := maxAnswer
	for end > 0 && !utf8.RuneStart(text[end]) {
		end--
	}
	return text[:end] + "\n[the rest is cut]"
}
