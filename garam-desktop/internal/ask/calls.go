package ask

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
	"github.com/garamsh/garam/lib/card"
	"github.com/garamsh/garam/lib/errorx"
)

// The limits of a call that waits (ADR-0483 decisions 6, 11 and 17).
const (
	maxArguments = 64 << 10
	maxCalls     = 20
	// maxAnswer bounds what of a service's answer is told to the bot and
	// kept.
	maxAnswer = 256 << 10
	// maxDepth bounds how far arguments nest, and maxShown what they
	// come to as a card writes them out: indenting a deep value grows
	// with the square of its depth.
	maxDepth = 32
	maxShown = 256 << 10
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
	// FactFailed is set on a call that is not known because the service
	// said that it failed, so FactReason is the service's words.
	FactFailed = "failed"
	// FactArgument before a name is one argument of the call that is a
	// text, as it is, and FactJSON one that is anything else, as JSON.
	FactArgument = "argument:"
	FactJSON     = "json:"
	// FactDoubt is there where an earlier try may have done the call.
	FactDoubt = "doubt"
)

// toolName is the form of a tool's name a card shows: one that could
// pass for other words is refused.
var toolName = regexp.MustCompile(`^[A-Za-z0-9_./-]{1,128}$`)

// Place is where a connector's calls go: its server, and Connected,
// which changes each time a person adds it or signs in to it, so that
// with it changes the account called.
type Place struct {
	Server, Connected string
}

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
	Connected string          `json:"connected,omitempty"`
	Tool      string          `json:"tool"`
	Arguments json.RawMessage `json:"arguments,omitempty"`
	State     string          `json:"state"`
	// Tries counts the presses that handed it over, so that a press made
	// before the last one is of another revision.
	Tries  int    `json:"tries,omitempty"`
	Reason string `json:"reason,omitempty"`
	Failed bool   `json:"failed,omitempty"`
	Answer string `json:"answer,omitempty"`
	// Own says Tool is a tool of garam's that acts for the connector,
	// held to GitHub's number Repository of what it acts on.
	Own        bool  `json:"own,omitempty"`
	Repository int64 `json:"repository,omitempty"`
	// Doubt says an earlier try may have done it, whatever the last one
	// came to.
	Doubt bool `json:"doubt,omitempty"`
}

// CallDraft is the call a bot makes of a connector.
type CallDraft struct {
	Connector, Tool string
	Arguments       json.RawMessage
	// Own and Repository are the call's.
	Own        bool
	Repository int64
}

// AskCall keeps d, which bot made in the turn task, to wait for the
// owner's press.
func (s *Service) AskCall(ctx context.Context, bot, task string, d CallDraft) error {
	if len(d.Arguments) > maxArguments {
		return ErrCallLarge
	}
	if !toolName.MatchString(d.Tool) {
		return ErrCallTool
	}
	// What is kept is what is shown and what is sent: a name given twice
	// is left once, so that the service reads no other than was shown.
	arguments, err := oneOfEach(d.Arguments)
	if err != nil {
		return err
	}
	d.Arguments = arguments
	if depth(d.Arguments) > maxDepth {
		return ErrCallLarge
	}
	shown, err := (&call{Arguments: d.Arguments}).facts("")
	if err != nil {
		return err
	}
	size := 0
	for _, f := range shown {
		if strings.HasPrefix(f.Name, FactArgument) || strings.HasPrefix(f.Name, FactJSON) {
			size += len(f.Value)
		}
	}
	if size > maxShown {
		return ErrCallLarge
	}
	at, ok, err := s.world.Server(ctx, d.Connector)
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
		stopping, err := s.messages.StopAsked(ctx, task)
		if err != nil {
			return err
		}
		if stopping {
			return ErrCallStopped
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
			Connector: d.Connector, Server: at.Server, Connected: at.Connected,
			Tool: d.Tool, Arguments: d.Arguments, State: callWaiting,
			Own: d.Own, Repository: d.Repository,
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
			if err := s.repository.Withdraw(ctx, r.ID, s.now()); err != nil {
				return err
			}
		}
		return nil
	})
}

// callFacts is the whole of the call. It is gone where it may no longer
// be made: the connector went, is at another address or was signed in to
// again, the bot lost it
// or a rule blocks it, or nobody answered in time. One being made now
// is left to end.
func callFacts(s *Service, ctx context.Context, w World, r Row, e effect) ([]card.Fact, error) {
	c := e.Call
	name, ok, err := w.Connector(ctx, c.Connector)
	if err != nil {
		return nil, err
	}
	if c.State != callHanding {
		at, _, err := w.Server(ctx, c.Connector)
		if err != nil {
			return nil, err
		}
		may, err := s.may(ctx, r.Bot, c.Connector)
		if err != nil {
			return nil, err
		}
		if !ok || at != c.at() || !may || s.now().Sub(r.AskedAt) > callWaits {
			return nil, errGone
		}
	}
	return c.facts(name)
}

// facts is what garam says of the call, at the connector called name.
func (c *call) facts(name string) ([]card.Fact, error) {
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
	if c.Failed {
		facts = append(facts, card.Fact{Name: FactFailed, Value: "true"})
	}
	if c.Doubt {
		facts = append(facts, card.Fact{Name: FactDoubt, Value: "true"})
	}
	if len(c.Arguments) == 0 {
		return facts, nil
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(c.Arguments, &object); err != nil {
		return nil, errorx.Wrap(err, "read the arguments")
	}
	for _, key := range slices.Sorted(maps.Keys(object)) {
		fact := card.Fact{Name: FactArgument + key}
		if json.Unmarshal(object[key], &fact.Value) != nil || string(object[key]) == "null" {
			// Keeping the call escaped what reads as markup.
			plain, err := oneOfEach(object[key])
			if err != nil {
				return nil, err
			}
			var indented bytes.Buffer
			if err := json.Indent(&indented, plain, "", "  "); err != nil {
				return nil, errorx.Wrap(err, "write an argument out")
			}
			fact = card.Fact{Name: FactJSON + key, Value: indented.String()}
		}
		facts = append(facts, fact)
	}
	return facts, nil
}

// depth is how far the arguments, which are JSON, nest.
func depth(arguments json.RawMessage) int {
	deepest, open, quoted := 0, 0, false
	for i := 0; i < len(arguments); i++ {
		switch b := arguments[i]; {
		case quoted && b == '\\':
			i++
		case b == '"':
			quoted = !quoted
		case quoted:
		case b == '{' || b == '[':
			open++
			deepest = max(deepest, open)
		case b == '}' || b == ']':
			open--
		}
	}
	return deepest
}

// oneOfEach is arguments written again with each name once, its numbers
// as they were written.
func oneOfEach(arguments json.RawMessage) (json.RawMessage, error) {
	if len(arguments) == 0 {
		return arguments, nil
	}
	decoder := json.NewDecoder(bytes.NewReader(arguments))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, errorx.Wrap(err, "read the arguments")
	}
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return nil, errorx.Wrap(err, "write the arguments")
	}
	return bytes.TrimSuffix(out.Bytes(), []byte("\n")), nil
}

func (c *call) at() Place { return Place{Server: c.Server, Connected: c.Connected} }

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
		bot  string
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
		// The call may be running: nothing is said of it until it ends.
		if r.State == card.StateOpen && e.Call.State == callHanding {
			return card.ErrChanged
		}
		answered, err := card.Answered(r.Card.Card, revision, a)
		if err != nil {
			return err
		}
		if a.Action != card.Accept || a.Pick == card.RejectOnce || a.Pick == card.EndCall {
			if e.Call.State == callNotKnown || e.Call.Doubt {
				e.Call.State = callEnded
			} else {
				e.Call.State = callDenied
			}
			r.Card.Card = answered
			out, err = s.closeCall(ctx, r, e, said)
			return err
		}
		// The message that will tell of it is tried before the call goes.
		turn, err := s.messages.Turn(ctx, r.Task)
		if err != nil {
			return err
		}
		if _, err := s.messages.Following(turn, said, r.ID, "", true); err != nil {
			return err
		}
		// A call kept by an earlier form may give a name twice: what goes
		// is what was shown.
		if e.Call.Arguments, err = oneOfEach(e.Call.Arguments); err != nil {
			return err
		}
		e.Call.Doubt = e.Call.Doubt || e.Call.State == callNotKnown
		e.Call.State, e.Call.Reason, e.Call.Failed = callHanding, "", false
		e.Call.Tries++
		s.handing[id] = true
		if out, err = s.changeCall(ctx, r, e); err != nil {
			delete(s.handing, id)
			return err
		}
		hand, bot = e.Call, r.Bot
		return nil
	})
	if err != nil || hand == nil {
		return out, err
	}
	// The press is taken, so neither the screen's going nor the app's
	// closing cuts off the call or the keeping of how it ended.
	ctx = context.WithoutCancel(ctx)
	ended := s.made(ctx, bot, hand)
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
			e.Call.State, e.Call.Answer = callDone, cut(ended.Text, maxAnswer)
			a.By, a.At = participant.OwnerID, s.now().UTC()
			r.Card.Card.State, r.Answer = card.StateAnswered, &a
			if out, err = s.closeCall(ctx, r, e, said); err != nil {
				return s.keepDone(ctx, r, e, err)
			}
			return nil
		case ended.NotSent:
			e.Call.State = callNotSent
		default:
			e.Call.State, e.Call.Failed = callNotKnown, ended.Failed
		}
		e.Call.Reason = cut(ended.Text, maxAnswer)
		out, err = s.changeCall(ctx, r, e)
		return err
	})
	return out, err
}

// made makes the call c of bot's once.
func (s *Service) made(ctx context.Context, bot string, c *call) Outcome {
	if c.Own {
		return s.world.Own(ctx, bot, c.Repository, c.Tool, c.Arguments)
	}
	return s.world.Call(ctx, c.Connector, c.at(), c.Tool, c.Arguments)
}

// keepDone records that r's call was done where the bot cannot be told
// of it now, for failed: it is told with what next reaches it.
func (s *Service) keepDone(ctx context.Context, r Row, e effect, failed error) error {
	data, err := encoded(e)
	if err != nil {
		return errors.Join(failed, err)
	}
	if _, err := s.repository.Commit(ctx, Writes{Card: r.ID, Answer: *r.Answer, Bot: r.Bot, Effect: data}); err != nil {
		return errors.Join(failed, err)
	}
	slog.WarnContext(ctx, "a call was done and is told of later", "bot", r.Bot, "error", failed)
	return nil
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
	if r.Facts, err = e.Call.facts(name); err != nil {
		return r.Card, err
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

// callNote is garam's line to the bot on how its call ended, with limit
// bytes at the most of what the service answered. An unanswered one
// ended with no press of the owner's.
func callNote(e effect, unanswered bool, limit int) string {
	c := e.Call
	// Its arguments and answer were deleted: there is nothing to say.
	if c == nil {
		return ""
	}
	of := " your call of " + c.Tool + " at the connector " + c.Connector
	switch {
	case unanswered && (c.State == callNotKnown || c.Doubt):
		return "It is not known whether" + of + " was done, and it ended with no answer of theirs. " +
			"Look before you try again."
	case unanswered:
		return "No answer of theirs came to" + of + ", so it is denied as not answered and nothing was done."
	case c.State == callDone && limit == 0:
		return "They allowed" + of + ", and it was done. What the service answered is too long to pass on."
	case c.State == callDone:
		return "They allowed" + of + ", and it was done. The service answered:\n" + message.Quote(cut(c.Answer, limit))
	case c.State == callEnded:
		return "It is not known whether" + of + " was done, and they ended it without sending it again. " +
			"Look before you try again."
	}
	return "They denied" + of + ", so nothing was done."
}

// cut is text as far as limit, said cut where there was more.
func cut(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	end := limit
	for end > 0 && !utf8.RuneStart(text[end]) {
		end--
	}
	return text[:end] + "\n[the rest is cut]"
}
