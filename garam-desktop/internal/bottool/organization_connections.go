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
	// RefuseAsked has a call a person would be asked about refused with
	// ErrAskedFirst: nothing is made and nobody is asked.
	RefuseAsked bool
}

// ErrAskedFirst is a call with RefuseAsked that a person would be asked
// about first.
var ErrAskedFirst = errorx.New(errorx.KindFailedPrecondition, "a person is asked about that call first")

// WorkerConnectionList is what garam gives a bot's worker in its run.
type WorkerConnectionList struct {
	// Organization is the one the bot is registered to.
	Organization string
	// Tools is none where garam cannot be asked to refuse a call a person
	// would be asked about, which a worker may not make.
	Tools []hubtool.ConnectionTool
	// PersonOnly names the tools that only a run a person asked for may
	// call, which a worker's never is.
	PersonOnly []string
}

// OrganizationConnections is the connections of their organizations that
// garam calls for the registered bots (ADR-0483 decision 12), each call
// of the run that ctx names.
type OrganizationConnections interface {
	// Tools answers the tools bot has in the run, none where garam gives
	// it none or knows of no such tools.
	Tools(ctx context.Context, bot string) ([]hubtool.ConnectionTool, error)
	// ForWorkers answers what the bot's workers may have of them.
	ForWorkers(ctx context.Context, bot string) (WorkerConnectionList, error)
	// Call answers ErrUnsure of a call that may have been made, and any
	// other error of one that was not.
	Call(ctx context.Context, bot string, c ConnectionRequest) (hubtool.ConnectionCall, error)
	// Read answers how the call id of the bot's stands, which the run
	// made or was begun for.
	Read(ctx context.Context, bot, id string) (hubtool.ConnectionCall, error)
}

// WithOrganizationConnections has the registered bots call the tools of
// their organizations' connections.
func WithOrganizationConnections(o OrganizationConnections) Option {
	return func(s *service) { s.connections = o }
}

// WithCallTurns keeps with keep which turn of a bot asked a person for
// a call, which the turn that goes on with the answer is bound as.
func WithCallTurns(keep func(ctx context.Context, bot, turn, call string) error) Option {
	return func(s *service) { s.keepCall = keep }
}

// connectionTools is the tools each bot had when last asked.
type connectionTools struct {
	mu   sync.Mutex
	kept map[string]connected
}

// connected is the connections' tools of a bot, and whether it was in a
// run.
type connected struct {
	inRun bool
	tools []hubtool.ConnectionTool
}

func (t *connectionTools) keep(bot string, had connected) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.kept == nil {
		t.kept = map[string]connected{}
	}
	t.kept[bot] = had
}

// keepFirst keeps had of a bot that was not asked about meanwhile.
func (t *connectionTools) keepFirst(bot string, had connected) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if _, ok := t.kept[bot]; ok {
		return
	}
	if t.kept == nil {
		t.kept = map[string]connected{}
	}
	t.kept[bot] = had
}

func (t *connectionTools) of(bot string) connected {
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

// readOnly is the annotations of a tool that changes nothing.
var readOnly = json.RawMessage(`{"readOnlyHint":true}`)

// restrictedList is the list of a bot registered with an organization.
func (s *service) restrictedList(bot string) []Tool {
	list := restrictedTools()
	if s.workers != nil {
		list = append(list, workerTools...)
	}
	had := s.connectionTools.of(bot)
	if had.inRun {
		said := hubtool.ConnectionCallTool()
		list = append(list, Tool{
			Name: said.Name, Description: said.Description, Schema: said.Schema, Annotations: readOnly,
		})
	}
	for _, t := range had.tools {
		said := t.Listed()
		tool := Tool{Name: said.Name, Description: said.Description, Schema: said.Schema}
		if t.Reads {
			tool.Annotations = readOnly
		}
		list = append(list, tool)
	}
	return list
}

// askConnections keeps the tools bot has in the run that ctx names. Where
// garam does not say, the ones it had stay.
func (s *service) askConnections(ctx context.Context, bot string) error {
	if botrun.Of(ctx) == "" {
		s.connectionTools.keep(bot, connected{})
		return nil
	}
	tools, err := s.connections.Tools(ctx, bot)
	if err != nil {
		return fmt.Errorf("list the tools of the organization's connections: %w", err)
	}
	s.connectionTools.keep(bot, connected{inRun: true, tools: tools})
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
			had, err := s.connectionsInHand(ctx, bot)
			if err != nil {
				slog.WarnContext(ctx, "the bot's tools in the run it is in are not known", "bot", bot, "error", err)
				return
			}
			s.connectionTools.keepFirst(bot, had)
		})
	}
	asking.Wait()
}

// connectionsInHand is the tools bot has in the run it is in, none where
// it is in none.
func (s *service) connectionsInHand(ctx context.Context, bot string) (connected, error) {
	ctx, err := s.inHand(ctx, bot)
	if err != nil || botrun.Of(ctx) == "" {
		return connected{}, err
	}
	tools, err := s.connections.Tools(ctx, bot)
	return connected{inRun: true, tools: tools}, err
}

// connectionTool is the tool bot calls by name. One that is not kept is
// asked for, since the app may have begun in the middle of the run.
func (s *service) connectionTool(ctx context.Context, bot, name string) (hubtool.ConnectionTool, error) {
	for range 2 {
		for _, t := range s.connectionTools.of(bot).tools {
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
	made, err := settled(ctx, s.connections, c.Bot, t, ConnectionRequest{
		Request: uuid.New(), Connection: t.Connection, Tool: t.Tool, Arguments: given,
	})
	if err != nil {
		return failed(err.Error())
	}
	if made.Waiting() && s.keepCall != nil {
		// Without it no turn of the owner's goes on with the answer.
		if err := s.keepCall(ctx, c.Bot, c.Task, made.ID); err != nil {
			slog.WarnContext(ctx, "which turn asked for a call was not kept", "bot", c.Bot, "call", made.ID, "error", err)
		}
	}
	return s.connectionAnswer(ctx, c, t.Reads, made)
}

// readConnectionCall tells a bot how a call of its ended that a person
// was asked about. It makes none.
func (s *service) readConnectionCall(ctx context.Context, c Call) Answer {
	id, err := hubtool.ConnectionCallID(c.Arguments)
	if err != nil {
		return failed(err.Error())
	}
	made, err := s.connections.Read(ctx, c.Bot, id)
	if err != nil {
		return failed(err.Error())
	}
	return s.connectionAnswer(ctx, c, true, made)
}

// connectionAnswer is what the bot of c is told of made. reads says that
// asking once more changes nothing.
func (s *service) connectionAnswer(ctx context.Context, c Call, reads bool, made hubtool.ConnectionCall) Answer {
	said := connectionSaid(reads, made)
	if made.Answer == "" && made.Words == "" {
		return said
	}
	if err := s.gaveInTime(ctx, c, message.MarkOutside); err != nil {
		made.Answer, made.Words = "", ""
		without := connectionSaid(reads, made)
		without.Text = fmt.Sprintf("%s\nWhat the service said is not given to you: %v", without.Text, err)
		without.Unknown = without.Unknown || !without.Failed && c.Name != hubtool.ReadConnectionCall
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
func settled(
	ctx context.Context, connections OrganizationConnections, bot string, t hubtool.ConnectionTool, call ConnectionRequest,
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
		made, err := connections.Call(ctx, bot, call)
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

// connectionSaid is what a bot is told of how its call ended. reads says
// that the call changes nothing.
func connectionSaid(reads bool, made hubtool.ConnectionCall) Answer {
	if made.Waiting() {
		// A turn begins for the answer only where the bot may be started
		// by itself, so none is promised.
		return Answer{Text: "Waiting: nothing was sent yet, because a person is asked first, and garam makes the call " +
			"once they allow it. End your turn now. Do not make this call again. Its id is " + made.ID + ". Where a turn of " +
			"yours begins because it was answered, read there how it ended with " + hubtool.ReadConnectionCall + "."}
	}
	said, failed := made.Said()
	return Answer{Text: said.Text, Failed: failed, Unknown: made.Unknown() && !reads}
}
