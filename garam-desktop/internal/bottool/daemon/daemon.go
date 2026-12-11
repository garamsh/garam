// Package daemon carries the hub's tools over interface 12 release
// 0.6.0: it puts their list on each bot's hub entry, takes the bots'
// calls of them and answers each (bot ADR 0061, ADR-0219 decision 8).
package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"

	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// The pace of the server where the daemon cannot serve it: a daemon
// that cannot be reached is tried again soon, and one without the tools'
// release, which only an update brings, seldom.
const (
	unreachableWait = 5 * time.Second
	unsupportedWait = 5 * time.Minute
)

// republishEvery is how often the server puts the list again, so that a
// bot made while the app runs lists the hub's tools within it.
const republishEvery = time.Minute

// Client is the daemon's routes the server uses. place.Client is it.
type Client interface {
	PutTools(ctx context.Context, bot, tool string, list v1alpha1.ToolList) error
	DeclareHub(ctx context.Context, bot string) error
	ToolCalls(ctx context.Context, wait time.Duration) ([]v1alpha1.ToolCall, error)
	AnswerToolCall(ctx context.Context, id string, answer v1alpha1.ToolAnswer) error
}

// Participants is the bots whose entry is put the list.
// participant.Service is it.
type Participants interface {
	List(ctx context.Context) ([]participant.Participant, error)
}

// Server serves the hub's tools to the bots at the daemon.
type Server struct {
	tools        bottool.Service
	participants Participants
	client       Client
	sleep        place.Sleep
	republish    time.Duration
}

// New returns the Server of tools, which puts their list on the hub
// entry of participants' bots, over client, pacing itself by sleep.
func New(tools bottool.Service, participants Participants, client Client, sleep place.Sleep) *Server {
	return &Server{tools: tools, participants: participants, client: client, sleep: sleep, republish: republishEvery}
}

// Run serves until ctx ends: it puts the list on every bot, then keeps
// a poll of calls waiting and answers each call it takes (CLI-12), and
// puts the list again every republishEvery for the bots made since. A
// daemon that cannot be reached, or that serves no tools, is waited for:
// the bots chat as before. It reports what failed by failed, never a
// call's arguments or answer.
func (s *Server) Run(ctx context.Context, failed func(error)) {
	var answering sync.WaitGroup
	defer answering.Wait()
	published := false
	var last time.Time
	for ctx.Err() == nil {
		if published && time.Since(last) >= s.republish {
			published = false
		}
		if !published {
			err := s.Publish(ctx)
			if wait, waits := pause(err); waits {
				if s.sleep(ctx, wait) != nil {
					return
				}
				continue
			}
			if err != nil && ctx.Err() == nil {
				failed(err)
			}
			published, last = true, time.Now()
		}
		calls, err := s.client.ToolCalls(ctx, min(v1alpha1.MaxToolCallsWait*time.Second, s.republish))
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			wait, waits := pause(err)
			if !waits {
				failed(fmt.Errorf("take the bots' tool calls: %w", err))
				wait = unreachableWait
			}
			// The daemon may have restarted, and a bot been made since.
			published = false
			if s.sleep(ctx, wait) != nil {
				return
			}
			continue
		}
		for _, call := range calls {
			answering.Add(1)
			go func() {
				defer answering.Done()
				if err := s.answer(ctx, call); err != nil && ctx.Err() == nil {
					failed(err)
				}
			}()
		}
	}
}

// pause says how long to wait for a daemon that cannot serve the tools
// now, and false for any other error.
func pause(err error) (time.Duration, bool) {
	switch {
	case errors.Is(err, place.ErrUnsupported):
		return unsupportedWait, true
	case errors.Is(err, place.ErrUnreachable), errors.Is(err, place.ErrNotAdmitted):
		return unreachableWait, true
	}
	return 0, false
}

// Publish puts the hub's tool list on the hub entry of every bot, and
// first declares the entry on a bot the app wrote before it declared it
// (bot ADR 0062). A bot the app may not write that declares no such
// entry, one read from a file, is passed over.
func (s *Server) Publish(ctx context.Context) error {
	all, err := s.participants.List(ctx)
	if err != nil {
		return err
	}
	list := toolList(s.tools.Tools())
	var failures []error
	for _, p := range all {
		if p.Kind != participant.KindBot {
			continue
		}
		err := s.put(ctx, p.ID, list)
		switch {
		case err == nil, errors.Is(err, place.ErrToolNotDeclared), errors.Is(err, place.ErrNotFound),
			errors.Is(err, place.ErrReadOnly), errors.Is(err, place.ErrOwnerConflict):
		case errors.Is(err, place.ErrUnsupported), errors.Is(err, place.ErrUnreachable),
			errors.Is(err, place.ErrNotAdmitted):
			return err
		default:
			failures = append(failures, fmt.Errorf("put the hub's tools on %s: %w", p.ID, err))
		}
	}
	return errors.Join(failures...)
}

// put puts list on the bot's hub entry, declaring the entry where the
// bot declares none.
func (s *Server) put(ctx context.Context, bot string, list v1alpha1.ToolList) error {
	err := s.client.PutTools(ctx, bot, bottool.Entry, list)
	if !errors.Is(err, place.ErrToolNotDeclared) {
		return err
	}
	if err := s.client.DeclareHub(ctx, bot); err != nil {
		return err
	}
	return s.client.PutTools(ctx, bot, bottool.Entry, list)
}

func toolList(tools []bottool.Tool) v1alpha1.ToolList {
	list := v1alpha1.ToolList{Tools: make([]v1alpha1.Tool, 0, len(tools))}
	for _, t := range tools {
		list.Tools = append(list.Tools, v1alpha1.Tool{Name: t.Name, Description: t.Description, InputSchema: t.Schema})
	}
	return list
}

// answer answers call by its deadline. A call of another entry than the
// hub's is answered a tool error: the hub is the one tool server here.
func (s *Server) answer(ctx context.Context, call v1alpha1.ToolCall) error {
	ctx, cancel := context.WithDeadline(ctx, call.Deadline)
	defer cancel()
	var a bottool.Answer
	if call.Tool != bottool.Entry {
		a = bottool.Answer{Text: fmt.Sprintf("the hub serves no tools entry %q", call.Tool), Failed: true}
	} else {
		a = s.tools.Call(ctx, bottool.Call{Bot: call.Bot, Task: call.Task, Name: call.Name, Arguments: call.Arguments})
	}
	err := s.client.AnswerToolCall(ctx, call.ID, toolAnswer(a))
	// A call that ended before its answer is the harness's to retry.
	if err != nil && !errors.Is(err, place.ErrNotFound) {
		return fmt.Errorf("answer %s's call of %s: %w", call.Bot, call.Name, err)
	}
	return nil
}

// toolAnswer is a as MCP's CallToolResult. An answer too large for the
// daemon is answered a tool error that says so.
func toolAnswer(a bottool.Answer) v1alpha1.ToolAnswer {
	answer := v1alpha1.ToolAnswer{Content: []json.RawMessage{text(a.Text)}, IsError: a.Failed}
	if !a.Failed {
		answer.StructuredContent = a.Structured
	}
	if data, err := json.Marshal(answer); err != nil || len(data) > v1alpha1.MaxToolPayload {
		return v1alpha1.ToolAnswer{
			Content: []json.RawMessage{text("the answer is larger than the daemon carries")}, IsError: true,
		}
	}
	return answer
}

func text(s string) json.RawMessage {
	block, _ := json.Marshal(map[string]string{"type": "text", "text": s})
	return block
}
