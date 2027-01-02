package bottool

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/garam-desktop/internal/connectors"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/worker"
)

// WorkerRecords is what a worker's own calls read and keep.
// *worker.Service is it.
type WorkerRecords interface {
	Holds(ctx context.Context, sideBot string) (bool, error)
	InTurn(ctx context.Context, sideBot, turn string) (worker.Worker, error)
	Ask(ctx context.Context, sideBot, turn, question string) error
	Mark(ctx context.Context, id string, marks message.Marks) error
}

// WorkerSide is the tools a worker has of garam's: ask_lead, and those
// of the connectors it was given (ADR-0505 decision 8). It reaches no
// other tool of the hub.
type WorkerSide struct {
	records     WorkerRecords
	connectors  WorkerConnectors
	automations AutomationAllows
	// organization and in are WithWorkerConnections's, nil for none.
	organization OrganizationConnections
	in           WorkerRun
}

// NewWorkerSide returns the tools of workers over their records.
func NewWorkerSide(
	records WorkerRecords, c WorkerConnectors, automations AutomationAllows, options ...WorkerSideOption,
) *WorkerSide {
	s := &WorkerSide{records: records, connectors: c, automations: automations}
	for _, o := range options {
		o(s)
	}
	return s
}

var askLeadTool = Tool{
	Name: AskLead,
	Description: "Ask whoever gave you this work, when you are stuck or need a decision. " +
		"End your turn after it: the answer begins your next one.",
	Schema: json.RawMessage(`{"type":"object","properties":{"question":{"type":"string"}},` +
		`"required":["question"],"additionalProperties":false}`),
}

// WorkerGuide is what a worker is told of its tools.
const WorkerGuide = "You are a worker: you do one piece of work for another bot, your lead. Your last words of a " +
	"turn are the result your lead is given. When you are stuck or need a decision, ask with ask_lead and end " +
	"your turn. You cannot ask the owner anything and you start no worker. A copy of a repository you were given is " +
	"a folder of /workspace: commit what you make there, on the branch it is on, or your lead cannot take it."

const askedFirst = "That call asks the owner first, and a worker cannot ask them. Ask your lead with ask_lead."

// Holds says whether bot is a worker's.
func (s *WorkerSide) Holds(ctx context.Context, bot string) (bool, error) {
	return s.records.Holds(ctx, bot)
}

// Tools answers the list of the worker whose Bot is sideBot, in the turn
// turn: what it was given and may call now.
func (s *WorkerSide) Tools(ctx context.Context, sideBot, turn string) ([]Tool, error) {
	// ctx bounds the listing of the connectors' tools alone: what is read
	// of this PC is read, and ask_lead is listed, whatever a server takes.
	here := context.WithoutCancel(ctx)
	w, err := s.records.InTurn(here, sideBot, turn)
	if err != nil {
		return nil, err
	}
	list := []Tool{askLeadTool}
	granted, err := s.granted(here, w)
	if err != nil {
		return list, err
	}
	var failed []error
	for _, k := range granted {
		offered, err := s.connectors.Tools(ctx, k.ID)
		if err != nil {
			failed = append(failed, fmt.Errorf("list the tools of the connector %s: %w", k.ID, err))
			continue
		}
		for _, t := range named(k, offered) {
			allowed, err := s.allows(here, w, t.Name)
			if err != nil {
				failed = append(failed, err)
				continue
			}
			if allowed {
				list = append(list, t)
			}
		}
	}
	of, err := s.connectionsListed(ctx, w, turn)
	if err != nil {
		failed = append(failed, err)
	}
	return append(list, of...), errors.Join(failed...)
}

// granted is the connectors w was picked that its lead may give now.
func (s *WorkerSide) granted(ctx context.Context, w worker.Worker) ([]connectors.Connector, error) {
	now, err := s.connectors.GrantedToWorkers(ctx, w.Bot)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(now, func(k connectors.Connector) bool {
		return !slices.ContainsFunc(w.Given, func(i worker.Item) bool {
			return i.Kind == worker.ItemConnector && i.ID == k.ID
		})
	}), nil
}

// allows says whether the automation that began w's work, where one did,
// lists the tool.
func (s *WorkerSide) allows(ctx context.Context, w worker.Worker, tool string) (bool, error) {
	if w.Beginner.Kind != worker.BeginnerAutomation {
		return true, nil
	}
	return s.automations.AllowsTool(ctx, w.Beginner.ID, tool)
}

// Call answers a call from the worker whose Bot is sideBot, in the turn
// task. A call outside a turn in hand is refused.
func (s *WorkerSide) Call(ctx context.Context, sideBot, task, name string, arguments json.RawMessage) Answer {
	w, err := s.records.InTurn(ctx, sideBot, task)
	if err != nil {
		return failed("the call cannot be answered: " + told(ctx, sideBot, err).Error())
	}
	if name == AskLead {
		return s.ask(ctx, sideBot, task, arguments)
	}
	runCtx, connected, err := s.connected(ctx, w, task)
	if err != nil {
		return failed(told(ctx, sideBot, err).Error())
	}
	if i := slices.IndexFunc(connected, func(t hubtool.ConnectionTool) bool { return t.Name == name }); i >= 0 {
		return s.callConnection(runCtx, w, task, connected[i], arguments)
	}
	id, tool, ok := connectorTool(name)
	if !ok {
		return failed(fmt.Sprintf("a worker has no tool %q", name))
	}
	// The list waits on the connector's server, so it is read before what
	// the lead holds, which is asked at every call, right before it.
	read := certainReadOf(ctx, s.connectors, id, tool)
	granted, err := s.granted(ctx, w)
	if err != nil {
		return failed(told(ctx, sideBot, err).Error())
	}
	if !slices.ContainsFunc(granted, func(k connectors.Connector) bool { return k.ID == id }) {
		return failed(fmt.Sprintf("you are not given the connector %q", id))
	}
	allowed, err := s.allows(ctx, w, name)
	if err != nil {
		return failed(told(ctx, sideBot, err).Error())
	}
	if !allowed {
		return failed(name + " is not on the allow list of the automation this work began in.")
	}
	if !read {
		asks, err := s.connectors.Asks(ctx, id, w.Bot)
		if err != nil {
			return failed(told(ctx, sideBot, err).Error())
		}
		if asks {
			return failed(askedFirst)
		}
	}
	// What a service answers is outside words: the worker is marked before
	// it is given them, and for a call that was cut short too.
	if err := s.records.Mark(ctx, w.ID, message.MarkOutside); err != nil {
		return failed("the worker could not be marked, so " + name + " was not called: " + told(ctx, sideBot, err).Error())
	}
	// Asked again right before the call: the worker may have been stopped
	// since.
	if _, err := s.records.InTurn(ctx, sideBot, task); err != nil {
		return failed(name + " was not called: " + told(ctx, sideBot, err).Error())
	}
	answer, err := s.connectors.Call(ctx, id, connectors.Call{Tool: tool, Arguments: arguments})
	unsure := !read && !errors.Is(err, connectors.ErrNotSent)
	said := failed(fmt.Sprintf("the connector %s: %v", id, err))
	if err == nil {
		said = Answer{Text: answer.Text, Failed: answer.Failed}
		if isObject(answer.Structured) {
			said.Structured = answer.Structured
		}
	}
	if unsure && (err != nil || answer.Failed) {
		said = unsettled(said)
	}
	return said
}

func (s *WorkerSide) ask(ctx context.Context, sideBot, task string, data json.RawMessage) Answer {
	var a struct {
		Question string `json:"question"`
	}
	if err := arguments(Call{Arguments: data}, &a); err != nil {
		return failed(err.Error())
	}
	if err := checkWords(a.Question); err != nil {
		return failed(err.Error())
	}
	if err := s.records.Ask(ctx, sideBot, task, a.Question); err != nil {
		return failed("your question was not kept: " + told(ctx, sideBot, err).Error())
	}
	return Answer{Text: "Your lead is asked. End your turn now: the answer begins your next one."}
}
