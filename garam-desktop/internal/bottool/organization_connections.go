package bottool

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/garamsh/garam/bot/api/tasktool"
	"github.com/garamsh/garam/garam-desktop/internal/botrun"
	"github.com/garamsh/garam/garam-desktop/internal/connectors"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/lib/errorx"
)

// ConnectionTool is one tool of an organization's connection that a bot
// has.
type ConnectionTool struct {
	// Name is garam's of it, which the bot calls it by.
	Name       string
	Connection string
	// Tool is the service's name of it.
	Tool        string
	Description string
	Schema      json.RawMessage
	// Reads says garam knows that it only reads.
	Reads bool
}

// ConnectionCall is one call of a connection's tool.
type ConnectionCall struct {
	// Request names the call: sent again under it, it is made no second
	// time.
	Request    uuid.UUID
	Connection string
	Tool       string
	Arguments  json.RawMessage
}

// The states of a call in garam's words. It may say one that is not
// here.
const (
	connectionWaiting  = "waiting"
	connectionHanding  = "handing"
	connectionDone     = "done"
	connectionFailed   = "failed"
	connectionDenied   = "denied"
	connectionCanceled = "canceled"
	connectionLapsed   = "lapsed"
	connectionEnded    = "ended"
)

// connectionFailures are what a bot is told of each reason a call failed
// for.
var connectionFailures = map[string]string{
	"not_handed": "It was not made: the service could not be reached.",
	"refused":    "It was not made: the service refused it.",
	"reconnect_needed": "It was not made: the connection has to be connected again first. Tell whoever gave you " +
		"the work that somebody who manages your organization's connections has to do that.",
}

// ConnectionAnswer is garam's answer of a call.
type ConnectionAnswer struct {
	State  string
	Reason string
	// Answer is what the service answered, and Words what it said of a
	// call that did not go well.
	Answer string
	Words  string
	// Cut says Answer is not all of it.
	Cut bool
}

// OrganizationConnections is the connections of their organizations that
// garam calls for the registered bots (ADR-0483 decision 12), each call
// of the run that ctx names.
type OrganizationConnections interface {
	// Tools answers the tools bot has in the run, none where garam gives
	// it none or knows of no such tools.
	Tools(ctx context.Context, bot string) ([]ConnectionTool, error)
	// Call answers ErrUnsure of a call that may have been made, and any
	// other error of one that was not.
	Call(ctx context.Context, bot string, c ConnectionCall) (ConnectionAnswer, error)
}

// WithOrganizationConnections has the registered bots call the tools of
// their organizations' connections.
func WithOrganizationConnections(o OrganizationConnections) Option {
	return func(s *service) { s.connections = o }
}

// connectionTools is the tools each bot had when last asked.
type connectionTools struct {
	mu   sync.Mutex
	kept map[string][]ConnectionTool
}

func (t *connectionTools) keep(bot string, tools []ConnectionTool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.kept == nil {
		t.kept = map[string][]ConnectionTool{}
	}
	t.kept[bot] = tools
}

func (t *connectionTools) of(bot string) []ConnectionTool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.kept[bot]
}

// Ready implements Service.
func (s *service) Ready(ctx context.Context, bot string) (Lists, bool, error) {
	if s.connections == nil {
		return Lists{}, false, nil
	}
	limited, err := s.isRestricted(ctx, bot)
	if err != nil || !limited {
		return Lists{}, false, err
	}
	err = s.askConnections(ctx, bot)
	return Lists{limited: map[string]bool{bot: true}, restricted: s.restrictedList}, true, err
}

// restrictedList is the list of a bot registered with an organization.
func (s *service) restrictedList(bot string) []Tool {
	list := restrictedTools()
	for _, t := range s.connectionTools.of(bot) {
		description := fmt.Sprintf("A tool of your organization's connection %s.", t.Connection)
		if d := strings.TrimSpace(t.Description); d != "" {
			description += " " + d
		}
		list = append(list, Tool{Name: t.Name, Description: description, Schema: t.Schema})
	}
	return list
}

// askConnections keeps the tools bot has in the run that ctx names. Where
// garam does not say, the ones it had stay.
func (s *service) askConnections(ctx context.Context, bot string) error {
	if botrun.Of(ctx) == "" {
		s.connectionTools.keep(bot, nil)
		return nil
	}
	tools, err := s.connections.Tools(ctx, bot)
	if err != nil {
		return fmt.Errorf("list the tools of the organization's connections: %w", err)
	}
	s.connectionTools.keep(bot, tools)
	return nil
}

// connectionTool is the tool bot calls by name. One that is not kept is
// asked for, since the app may have begun in the middle of the run.
func (s *service) connectionTool(ctx context.Context, bot, name string) (ConnectionTool, error) {
	for range 2 {
		for _, t := range s.connectionTools.of(bot) {
			if t.Name == name {
				return t, nil
			}
		}
		if err := s.askConnections(ctx, bot); err != nil {
			return ConnectionTool{}, err
		}
	}
	return ConnectionTool{}, errorx.New(errorx.KindNotFound,
		fmt.Sprintf("your organization's connections give you no tool %q now", name))
}

// callConnection calls a tool of an organization's connection. What the
// service said is outside words, and the turn is marked before it is
// given them (ADR-0483 decision 12).
func (s *service) callConnection(ctx context.Context, c Call) Answer {
	t, err := s.connectionTool(ctx, c.Bot, c.Name)
	if err != nil {
		return failed(err.Error())
	}
	given := c.Arguments
	if len(given) == 0 {
		given = json.RawMessage(`{}`)
	}
	if !isObject(given) {
		return failed(connectors.ErrArguments.Error())
	}
	got, err := s.settled(ctx, c.Bot, ConnectionCall{
		Request: uuid.New(), Connection: t.Connection, Tool: t.Tool, Arguments: given,
	})
	if err != nil {
		said := failed(err.Error())
		if errors.Is(err, ErrUnsure) && !t.Reads {
			said = unsettled(said)
		}
		return said
	}
	said := connectionSaid(t, got)
	if got.Answer == "" && got.Words == "" {
		return said
	}
	if err := s.gave(ctx, c, message.MarkOutside); err != nil {
		without := connectionSaid(t, ConnectionAnswer{State: got.State, Reason: got.Reason})
		without.Text = fmt.Sprintf("%s\nWhat the service said is not given to you: %v", without.Text, err)
		without.Failed = true
		without.Unknown = without.Unknown || got.State == connectionDone
		return without
	}
	return said
}

const (
	// connectionWithin is how long a call may take before the bot is told
	// that its end is not known, and connectionSpare what is kept of a
	// call's time to tell it.
	connectionWithin = 115 * time.Second
	connectionSpare  = 5 * time.Second
	// connectionAgain is how long the first wait is before a call is sent
	// again. Each wait is twice the one before, up to connectionSeldom.
	connectionAgain  = time.Second
	connectionSeldom = 15 * time.Second
)

// settled sends call until garam says how it ended. It is made once
// however often it is sent, since each names the same request.
func (s *service) settled(ctx context.Context, bot string, call ConnectionCall) (ConnectionAnswer, error) {
	end := time.Now().Add(connectionWithin)
	if by, ok := ctx.Deadline(); ok && by.Add(-connectionSpare).Before(end) {
		end = by.Add(-connectionSpare)
	}
	ctx, cancel := context.WithDeadline(ctx, end)
	defer cancel()
	// open is set once the call may have been made.
	var open error
	for wait := connectionAgain; ; wait = min(2*wait, connectionSeldom) {
		got, err := s.connections.Call(ctx, bot, call)
		switch {
		case err == nil && got.State != connectionHanding:
			return got, nil
		case err == nil:
			open = fmt.Errorf("the service has not answered yet: %w", ErrUnsure)
		case errors.Is(err, ErrUnsure):
			open = err
		case open == nil:
			return ConnectionAnswer{}, err
		case !mayAnswerSoon(err):
			// This sending was refused, and an earlier one may not have been.
			return ConnectionAnswer{}, open
		}
		select {
		case <-ctx.Done():
			return ConnectionAnswer{}, open
		case <-time.After(wait):
		}
	}
}

// mayAnswerSoon says whether err is garam not to be asked now.
func mayAnswerSoon(err error) bool {
	switch errorx.KindOf(err) {
	case errorx.KindUnavailable, errorx.KindResourceExhausted, errorx.KindAborted:
		return true
	}
	return false
}

// connectionSaid is what a bot is told of how its call of t ended.
func connectionSaid(t ConnectionTool, got ConnectionAnswer) Answer {
	switch got.State {
	case connectionDone:
		said := Answer{Text: got.Answer}
		if said.Text == "" {
			said.Text = "It was done."
		}
		if got.Cut {
			said.Text += "\n\n[The answer was longer: garam gives no more of it.]"
		}
		return said
	case connectionWaiting:
		return Answer{Text: "It was not made yet: the person who answers for you is asked first, and garam makes it " +
			"once they allow it. End your turn now. Do not make the call again."}
	case connectionDenied:
		return failed("It was not made: the person who answers for you did not allow it. Do not make it again " +
			"unless they ask you to.")
	case connectionCanceled:
		return failed("It was not made: the work it was asked in stopped first.")
	case connectionLapsed:
		return failed("It was not made: nobody answered whether you may.")
	case connectionEnded:
		return unsettled(failed("It is closed, and it makes no difference to send it again."))
	case connectionFailed:
		why, ok := connectionFailures[got.Reason]
		if !ok {
			why = "It was not made."
		}
		return failed(why + serviceSaid(got.Words))
	}
	said := failed("The service did not say that it was done." + serviceSaid(got.Words))
	if t.Reads {
		return said
	}
	return unsettled(said)
}

// serviceSaid quotes a service's own words as material.
func serviceSaid(words string) string {
	if strings.TrimSpace(words) == "" {
		return ""
	}
	return "\n\nmaterial: what the service said\n" + tasktool.Quote(words) + "\n\n" + tasktool.Note
}

// unsettled is a, of a call that may have been done.
func unsettled(a Answer) Answer {
	a.Text += notKnown
	a.Unknown = true
	return a
}
