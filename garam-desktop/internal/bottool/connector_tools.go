package bottool

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/garamsh/garam/garam-desktop/internal/ask"
	"github.com/garamsh/garam/garam-desktop/internal/connectors"
	"github.com/garamsh/garam/garam-desktop/internal/message"
)

// connectorSummary is one connector as a bot sees it.
type connectorSummary struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Given bool   `json:"given"`
}

// listConnectors lists every connector and whether the calling bot is
// given it.
func (s *service) listConnectors(ctx context.Context, c Call) (any, error) {
	if err := arguments(c, &struct{}{}); err != nil {
		return nil, err
	}
	all, err := s.connectors.List(ctx)
	if err != nil {
		return nil, err
	}
	listed := []connectorSummary{}
	for _, k := range all {
		listed = append(listed, connectorSummary{ID: k.ID, Name: k.Name, Given: slices.Contains(k.Bots, c.Bot)})
	}
	return map[string][]connectorSummary{"connectors": listed}, nil
}

type askArguments struct {
	Connector string `json:"connector"`
}

// given is what asking for a connector the bot is given answers.
type given struct {
	Connector string `json:"connector"`
	Given     bool   `json:"given"`
	Note      string `json:"note"`
}

// askForConnector asks the owner to give the calling bot a connector,
// through the same check as a call of its tools: one the bot is given
// is answered so, and any other is refused with the reason, the owner
// asked once.
func (s *service) askForConnector(ctx context.Context, c Call) (any, error) {
	var a askArguments
	if err := arguments(c, &a); err != nil {
		return nil, err
	}
	if err := s.exists(ctx, a.Connector); err != nil {
		return nil, err
	}
	if err := s.messages.UseTool(ctx, c.Bot, a.Connector); err != nil {
		return nil, err
	}
	return given{
		Connector: a.Connector, Given: true,
		Note: fmt.Sprintf("you are given it: its tools are in your list, named %s%s and the tool's name",
			a.Connector, Separator),
	}, nil
}

// callConnector calls tool of the connector id as the calling bot. The
// check runs on every call, so a connector taken back or removed is
// refused on the next one. Where the bot's calls of it ask first, one
// that is no certain read waits for its owner's press. What a service
// answers is outside words, and the turn is marked before it is given
// them (ADR-0483 decision 12).
func (s *service) callConnector(ctx context.Context, c Call, id, tool string) Answer {
	if err := s.exists(ctx, id); err != nil {
		return failed(err.Error())
	}
	if err := s.messages.UseTool(ctx, c.Bot, id); err != nil {
		return failed(err.Error())
	}
	waits, read, err := s.waitsForPress(ctx, c, id, tool)
	if err != nil {
		return failed(err.Error())
	}
	if waits {
		return s.askToCall(ctx, c, id, tool)
	}
	answer, err := s.connectors.Call(ctx, id, connectors.Call{Tool: tool, Arguments: c.Arguments})
	said := failed(fmt.Sprintf("the connector %s: %v", id, err))
	switch {
	case err == nil:
		said = Answer{Text: answer.Text, Failed: answer.Failed}
		if isObject(answer.Structured) {
			said.Structured = answer.Structured
		}
	case !read && !errors.Is(err, connectors.ErrNotSent):
		said.Text += "\nIt is not known whether it was done: look before you try again."
	}
	if err := s.gave(ctx, c, message.MarkOutside); err != nil {
		return failed(err.Error())
	}
	return said
}

// waitsForPress says whether the call waits for the owner, and whether
// the tool is a certain read. A bot that runs without isolation could
// write the hub's own files, so nothing of it waits (ADR-0451).
func (s *service) waitsForPress(ctx context.Context, c Call, id, tool string) (waits, read bool, err error) {
	open, err := s.open(ctx, c)
	if err != nil {
		return false, false, err
	}
	asks := false
	if !open {
		if asks, err = s.connectors.Asks(ctx, id, c.Bot); err != nil {
			return false, false, err
		}
	}
	// A list that cannot be read now marks nothing as a read.
	tools, err := s.connectors.Tools(ctx, id)
	if err == nil {
		read = slices.ContainsFunc(tools, func(t connectors.Tool) bool { return t.Name == tool && t.ReadOnly })
	}
	return asks && !read, read, nil
}

// askToCall keeps the call to wait for a press and tells the bot so.
func (s *service) askToCall(ctx context.Context, c Call, id, tool string) Answer {
	if s.cards == nil {
		return failed("your owner has to allow this call, and there is no way to ask them here")
	}
	var object map[string]json.RawMessage
	if len(c.Arguments) > 0 && (json.Unmarshal(c.Arguments, &object) != nil || object == nil) {
		return failed(connectors.ErrArguments.Error())
	}
	err := s.cards.AskCall(ctx, c.Bot, c.Task, ask.CallDraft{Connector: id, Tool: tool, Arguments: c.Arguments})
	if err != nil {
		return failed(err.Error())
	}
	return Answer{Text: "It was not made yet: your owner is asked first. End your turn now, and how it ended " +
		"comes to you. Do not make the call again."}
}

// exists answers connectors.ErrNotFound where the hub holds no
// connector id, so a call of one removed asks the owner nothing.
func (s *service) exists(ctx context.Context, id string) error {
	all, err := s.connectors.List(ctx)
	if err != nil {
		return err
	}
	for _, k := range all {
		if k.ID == id {
			return nil
		}
	}
	return fmt.Errorf("%w: %q", connectors.ErrNotFound, id)
}

// isObject reports whether data is a JSON object, the one structured
// answer a bot is given.
func isObject(data json.RawMessage) bool {
	var object map[string]json.RawMessage
	return len(bytes.TrimSpace(data)) > 0 && json.Unmarshal(data, &object) == nil && object != nil
}
