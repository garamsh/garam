package bottool

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/garam-desktop/internal/botrun"
	"github.com/garamsh/garam/garam-desktop/internal/connectors"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/lib/errorx"
)

// ConnectionRequest asks garam for one call of a connection's tool.
type ConnectionRequest struct {
	// Request names the call: sent again under it, it is made no second
	// time.
	Request    uuid.UUID
	Connection string
	Tool       string
	Arguments  json.RawMessage
}

// OrganizationConnections is the connections of their organizations that
// garam calls for the registered bots (ADR-0483 decision 12), each call
// of the run that ctx names.
type OrganizationConnections interface {
	// Tools answers the tools bot has in the run, none where garam gives
	// it none or knows of no such tools.
	Tools(ctx context.Context, bot string) ([]hubtool.ConnectionTool, error)
	// Call answers ErrUnsure of a call that may have been made, and any
	// other error of one that was not.
	Call(ctx context.Context, bot string, c ConnectionRequest) (hubtool.ConnectionCall, error)
}

// WithOrganizationConnections has the registered bots call the tools of
// their organizations' connections.
func WithOrganizationConnections(o OrganizationConnections) Option {
	return func(s *service) { s.connections = o }
}

// connectionTools is the tools each bot had when last asked.
type connectionTools struct {
	mu   sync.Mutex
	kept map[string][]hubtool.ConnectionTool
}

func (t *connectionTools) keep(bot string, tools []hubtool.ConnectionTool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.kept == nil {
		t.kept = map[string][]hubtool.ConnectionTool{}
	}
	t.kept[bot] = tools
}

// keepFirst keeps tools of a bot that was not asked about meanwhile.
func (t *connectionTools) keepFirst(bot string, tools []hubtool.ConnectionTool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if _, ok := t.kept[bot]; ok {
		return
	}
	if t.kept == nil {
		t.kept = map[string][]hubtool.ConnectionTool{}
	}
	t.kept[bot] = tools
}

func (t *connectionTools) of(bot string) []hubtool.ConnectionTool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.kept[bot]
}

func (t *connectionTools) asked(bot string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	_, ok := t.kept[bot]
	return ok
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
		said := t.Listed()
		tool := Tool{Name: said.Name, Description: said.Description, Schema: said.Schema}
		if t.Reads {
			tool.Annotations = json.RawMessage(`{"readOnlyHint":true}`)
		}
		list = append(list, tool)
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

// resumeWithin is how long the lists wait for the tools of the runs that
// were going on when the app began.
const resumeWithin = 5 * time.Second

// resumeConnections keeps the tools each of bots has in the run it is
// in, where it was asked about none since the app began: its turn may be
// one the app before this one gave it. Where garam does not say in time,
// the bot is asked about again with the next lists.
func (s *service) resumeConnections(ctx context.Context, bots map[string]bool) {
	if s.connections == nil || s.inHand == nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, resumeWithin)
	defer cancel()
	var asking sync.WaitGroup
	for bot := range bots {
		if s.connectionTools.asked(bot) {
			continue
		}
		asking.Go(func() {
			tools, err := s.connectionsInHand(ctx, bot)
			if err != nil {
				slog.WarnContext(ctx, "the bot's tools in the run it is in are not known", "bot", bot, "error", err)
				return
			}
			s.connectionTools.keepFirst(bot, tools)
		})
	}
	asking.Wait()
}

// connectionsInHand is the tools bot has in the run it is in, none where
// it is in none.
func (s *service) connectionsInHand(ctx context.Context, bot string) ([]hubtool.ConnectionTool, error) {
	ctx, err := s.inHand(ctx, bot)
	if err != nil || botrun.Of(ctx) == "" {
		return nil, err
	}
	return s.connections.Tools(ctx, bot)
}

// connectionTool is the tool bot calls by name. One that is not kept is
// asked for, since the app may have begun in the middle of the run.
func (s *service) connectionTool(ctx context.Context, bot, name string) (hubtool.ConnectionTool, error) {
	for range 2 {
		for _, t := range s.connectionTools.of(bot) {
			if t.Name == name {
				return t, nil
			}
		}
		if err := s.askConnections(ctx, bot); err != nil {
			return hubtool.ConnectionTool{}, err
		}
	}
	return hubtool.ConnectionTool{}, errorx.New(errorx.KindNotFound,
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
	made, err := s.settled(ctx, c.Bot, t, ConnectionRequest{
		Request: uuid.New(), Connection: t.Connection, Tool: t.Tool, Arguments: given,
	})
	if err != nil {
		return failed(err.Error())
	}
	said := connectionSaid(t, made)
	if made.Answer == "" && made.Words == "" {
		return said
	}
	if err := s.gaveInTime(ctx, c, message.MarkOutside); err != nil {
		made.Answer, made.Words = "", ""
		without := connectionSaid(t, made)
		without.Text = fmt.Sprintf("%s\nWhat the service said is not given to you: %v", without.Text, err)
		without.Unknown = without.Unknown || !without.Failed
		without.Failed = true
		return without
	}
	return said
}

// gaveInTime is gave within what leaves time to tell the bot how its
// call ended, where the turn cannot be marked by then.
func (s *service) gaveInTime(ctx context.Context, c Call, marks message.Marks) error {
	if by, ok := ctx.Deadline(); ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithDeadline(ctx, by.Add(-markSpare))
		defer cancel()
	}
	return s.gave(ctx, c, marks)
}

const (
	// connectionWithin is how long a call may take before the bot is told
	// that its end is not known, and connectionSpare what is kept of a
	// call's time to tell it.
	connectionWithin = 115 * time.Second
	connectionSpare  = 5 * time.Second
	// markSpare is what is kept of that once the turn is being marked.
	markSpare = 2 * time.Second
	// connectionAgain is how long the first wait is before a call is sent
	// again. Each wait is twice the one before, up to connectionSeldom.
	connectionAgain  = time.Second
	connectionSeldom = 15 * time.Second
)

// settled sends call of t until garam says how it ended, which nobody can
// tell where it does not in time. It is made once however often it is
// sent, since each names the same request.
func (s *service) settled(
	ctx context.Context, bot string, t hubtool.ConnectionTool, call ConnectionRequest,
) (hubtool.ConnectionCall, error) {
	end := time.Now().Add(connectionWithin)
	if by, ok := ctx.Deadline(); ok && by.Add(-connectionSpare).Before(end) {
		end = by.Add(-connectionSpare)
	}
	ctx, cancel := context.WithDeadline(ctx, end)
	defer cancel()
	unclear := hubtool.ConnectionCall{Service: t.Connection, State: hubtool.CallUnclear}
	// open is set once the call may have been made.
	open := false
	for wait := connectionAgain; ; wait = min(2*wait, connectionSeldom) {
		made, err := s.connections.Call(ctx, bot, call)
		switch {
		case err == nil && !made.Handing():
			return made, nil
		case err == nil, errors.Is(err, ErrUnsure):
			open = true
		case !open:
			return hubtool.ConnectionCall{}, err
		case !mayAnswerSoon(err):
			// This sending was refused, and an earlier one may not have been.
			return unclear, nil
		}
		select {
		case <-ctx.Done():
			return unclear, nil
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
func connectionSaid(t hubtool.ConnectionTool, made hubtool.ConnectionCall) Answer {
	if made.Waiting() {
		// No turn begins here once it is answered, as Said would have it.
		return Answer{Text: "Waiting: nothing was sent yet, because a person is asked first, and garam makes the call " +
			"once they allow it. End your turn now. Do not make this call again."}
	}
	said, failed := made.Said()
	return Answer{Text: said.Text, Failed: failed, Unknown: made.Unknown() && !t.Reads}
}
