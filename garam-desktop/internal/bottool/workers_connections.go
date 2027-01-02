package bottool

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/google/uuid"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/garam-desktop/internal/botrun"
	"github.com/garamsh/garam/garam-desktop/internal/connectors"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/worker"
	"github.com/garamsh/garam/lib/errorx"
)

// A registered bot reaches no connector of this PC's, so what its workers
// are given are connections of its organization, which garam calls under
// the worker's own run (ADR-0481, ADR-0483 decision 12).

// WorkerRun is ctx naming the run of the turn of bot's worker.
// botrun.Service's In is it.
type WorkerRun func(ctx context.Context, bot, turn string) (context.Context, error)

// WorkerSideOption changes a WorkerSide.
type WorkerSideOption func(*WorkerSide)

// WithWorkerConnections has the workers call the connections of their
// organizations they were given, each call under the run in names.
func WithWorkerConnections(c OrganizationConnections, in WorkerRun) WorkerSideOption {
	return func(s *WorkerSide) { s.organization, s.in = c, in }
}

// connectionID names a connection a worker was given, with the
// organization it is of: another's of the same name is none of it.
func connectionID(organization, name string) string { return organization + "/" + name }

// pickConnections answers the connections of its organization that bot
// names for a worker: ones its workers may have in the run ctx names,
// that are not for a person's own asking alone, whose switch is on, and
// that the automation that began the turn, where one did, lists a tool
// of.
func (s *service) pickConnections(ctx context.Context, bot string, by worker.Beginner, names []string) ([]worker.Item, error) {
	var list WorkerConnectionList
	if s.connections != nil && botrun.Of(ctx) != "" {
		var err error
		if list, err = s.connections.ForWorkers(ctx, bot); err != nil {
			return nil, err
		}
	}
	kept, err := s.workers.Connectors.ConnectionsKeptFromWorkers(ctx, bot)
	if err != nil {
		return nil, err
	}
	var picked []worker.Item
	for _, name := range slices.Compact(slices.Sorted(slices.Values(names))) {
		var of []hubtool.ConnectionTool
		for _, t := range list.Tools {
			if t.Connection == name {
				of = append(of, t)
			}
		}
		switch {
		case len(of) == 0:
			return nil, errorx.New(errorx.KindNotFound,
				fmt.Sprintf("your organization's connections give your workers none named %q in this task", name))
		case slices.ContainsFunc(of, func(t hubtool.ConnectionTool) bool { return slices.Contains(list.PersonOnly, t.Name) }):
			return nil, errorx.New(errorx.KindPermissionDenied, fmt.Sprintf(
				"the connection %q is only for what a person asked you for, which a worker's work is not: call it yourself", name))
		case slices.Contains(kept, name):
			return nil, errorx.New(errorx.KindPermissionDenied,
				fmt.Sprintf("the owner keeps the connection %q from your workers", name))
		}
		if by.Kind == worker.BeginnerAutomation {
			listed := false
			for _, t := range of {
				if listed, err = s.workers.Automations.AllowsTool(ctx, by.ID, t.Name); err != nil {
					return nil, err
				} else if listed {
					break
				}
			}
			if !listed {
				return nil, errorx.New(errorx.KindPermissionDenied,
					fmt.Sprintf("this automation's allow list names no tool of the connection %q", name))
			}
		}
		picked = append(picked, worker.Item{Kind: worker.ItemConnection, ID: connectionID(list.Organization, name), Name: name})
	}
	return picked, nil
}

func picked(w worker.Worker, organization, connection string) bool {
	return slices.ContainsFunc(w.Given, func(i worker.Item) bool {
		return i.Kind == worker.ItemConnection && i.ID == connectionID(organization, connection)
	})
}

// connected answers the tools of the connections w was given that it may
// have now, with ctx naming the run of its turn. None where w was given
// none or the turn has no run.
func (s *WorkerSide) connected(
	ctx context.Context, w worker.Worker, turn string,
) (context.Context, []hubtool.ConnectionTool, error) {
	given := slices.ContainsFunc(w.Given, func(i worker.Item) bool { return i.Kind == worker.ItemConnection })
	if !given || s.organization == nil {
		return ctx, nil, nil
	}
	ctx, err := s.in(ctx, w.Bot, turn)
	if err != nil || botrun.Of(ctx) == "" {
		return ctx, nil, err
	}
	list, err := s.organization.ForWorkers(ctx, w.Bot)
	if err != nil {
		return ctx, nil, fmt.Errorf("list the tools of the organization's connections: %w", err)
	}
	kept, err := s.connectors.ConnectionsKeptFromWorkers(ctx, w.Bot)
	if err != nil {
		return ctx, nil, err
	}
	return ctx, slices.DeleteFunc(slices.Clone(list.Tools), func(t hubtool.ConnectionTool) bool {
		return !picked(w, list.Organization, t.Connection) || slices.Contains(kept, t.Connection) ||
			slices.Contains(list.PersonOnly, t.Name)
	}), nil
}

// connectionsListed is the entries of the list of w for its connections.
func (s *WorkerSide) connectionsListed(ctx context.Context, w worker.Worker, turn string) ([]Tool, error) {
	_, tools, err := s.connected(ctx, w, turn)
	if err != nil {
		return nil, err
	}
	var list []Tool
	for _, t := range tools {
		allowed, err := s.allows(ctx, w, t.Name)
		if err != nil {
			return nil, err
		}
		if !allowed {
			continue
		}
		said := t.Listed()
		tool := Tool{Name: said.Name, Description: said.Description, Schema: said.Schema}
		if t.Reads {
			tool.Annotations = readOnly
		}
		list = append(list, tool)
	}
	return list, nil
}

// askedOfAPerson is what a worker is told of a call a person is asked
// about first: it makes none, and its lead does (ADR-0505 decision 15).
const askedOfAPerson = "A person is asked about that call first, and a worker's calls ask nobody: nothing was sent. " +
	"Tell your lead with ask_lead to make this call itself."

// callConnection calls t for w in the turn turn, under the run ctx names.
func (s *WorkerSide) callConnection(
	ctx context.Context, w worker.Worker, turn string, t hubtool.ConnectionTool, arguments json.RawMessage,
) Answer {
	if len(arguments) == 0 {
		arguments = json.RawMessage(`{}`)
	}
	if !isObject(arguments) {
		return failed(connectors.ErrArguments.Error())
	}
	allowed, err := s.allows(ctx, w, t.Name)
	if err != nil {
		return failed(told(ctx, w.SideBot, err).Error())
	}
	if !allowed {
		return failed(t.Name + " is not on the allow list of the automation this work began in.")
	}
	// What the service says is outside words: the worker is marked before
	// the call, as for a connector of this PC's.
	if err := s.records.Mark(ctx, w.ID, message.MarkOutside); err != nil {
		return failed("the worker could not be marked, so " + t.Name + " was not called: " + told(ctx, w.SideBot, err).Error())
	}
	// Both are asked again right before the call: the worker may have been
	// stopped since, and telling garam of the mark may have begun a run.
	if _, err := s.records.InTurn(ctx, w.SideBot, turn); err != nil {
		return failed("the call was not made: " + told(ctx, w.SideBot, err).Error())
	}
	ctx, err = s.in(ctx, w.Bot, turn)
	if err != nil {
		return failed("the call was not made: " + told(ctx, w.SideBot, err).Error())
	}
	if botrun.Of(ctx) == "" {
		return failed("the call was not made: your turn has no run at garam now.")
	}
	made, err := settled(ctx, s.organization, w.Bot, t, ConnectionRequest{
		Request: uuid.New(), Connection: t.Connection, Tool: t.Tool, Arguments: arguments, RefuseAsked: true,
	})
	if errors.Is(err, ErrAskedFirst) {
		return failed(askedOfAPerson)
	}
	if err != nil {
		return failed(err.Error())
	}
	return connectionSaid(t.Reads, made)
}
