package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	declaration "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/toolproxy"
)

// The refusals of the tool routes (TOOLS-2, CALL-10).
var (
	// ErrToolNotDeclared is a Bot that declares no controller-mode tools entry of the name (TOOLS-2).
	ErrToolNotDeclared = errors.New("tool not declared")
	// ErrUnknownTool is a call of an MCP tool absent from the list the daemon holds, which the harness
	// is answered as MCP answers an unknown tool (CALL-10).
	ErrUnknownTool = toolproxy.ErrUnknownTool
)

// tools is what the daemon holds of the tools its owner's client serves (TOOLS-1 to CALL-10). The lists
// are kept across restarts (TOOLS-4); the calls are not, since a restart ends the harness's requests.
type tools struct {
	// lists holds each Bot's lists by entry name.
	lists map[string]map[string]v1alpha1.ToolList
	calls map[string]*toolCall
	// queue holds the calls no poll has taken, oldest first (CALL-3).
	queue []*toolCall
	// arrived is closed, and replaced, when a call arrives or the tools are handed over.
	arrived chan struct{}
	// awaited is until when a call waits for the next client that serves tools, zero where one serves (CALL-11).
	awaited time.Time
	// handed counts the handovers, each of which ends the polls that wait (CALL-11).
	handed int
}

// toolCall is one open call.
type toolCall struct {
	v1alpha1.ToolCall
	taken bool
	// ended takes the call's one end: an answer, or nil where the daemon stops.
	ended chan *v1alpha1.ToolAnswer
}

func newTools() tools {
	return tools{
		lists: map[string]map[string]v1alpha1.ToolList{}, calls: map[string]*toolCall{},
		arrived: make(chan struct{}),
	}
}

// garamToolLocked reports whether the Bot name declares a controller-mode tools entry named tool: one with
// no server, which interface 1 admits only with no credential either (TOOL-1). s.mu is held.
func (s *service) garamToolLocked(name, tool string) bool {
	o, ok := s.objects[v1alpha1.KindBot+"/"+name]
	if !ok {
		return false
	}
	b, ok := o.value.(*declaration.Bot)
	return ok && slices.ContainsFunc(b.Spec.Permissions.Tools, func(t declaration.ToolPermission) bool {
		return t.Name == tool && t.Server == ""
	})
}

// pruneToolsLocked drops the lists of name's entries that are no longer controller-mode ones, all of them
// where the Bot is gone (TOOLS-4), and ends its open calls where it is gone (CALL-7). s.mu is held.
func (s *service) pruneToolsLocked(name string) {
	for tool := range s.tools.lists[name] {
		if !s.garamToolLocked(name, tool) {
			delete(s.tools.lists[name], tool)
		}
	}
	if len(s.tools.lists[name]) == 0 {
		delete(s.tools.lists, name)
	}
	if _, present := s.objects[v1alpha1.KindBot+"/"+name]; present {
		return
	}
	for _, c := range s.tools.calls {
		if c.Bot == name {
			s.endCallLocked(c, v1alpha1.ToolError(v1alpha1.ToolErrBotDeleted, "the Bot was deleted"))
		}
	}
}

// keptToolsLocked is the lists DMN-4 keeps: those of controller-mode entries of Bots the place holds. s.mu
// is held.
func (s *service) keptToolsLocked() map[string]map[string]v1alpha1.ToolList {
	var kept map[string]map[string]v1alpha1.ToolList
	for name, lists := range s.tools.lists {
		for tool, list := range lists {
			if !s.garamToolLocked(name, tool) {
				continue
			}
			if kept == nil {
				kept = map[string]map[string]v1alpha1.ToolList{}
			}
			if kept[name] == nil {
				kept[name] = map[string]v1alpha1.ToolList{}
			}
			kept[name][tool] = list
		}
	}
	return kept
}

// restoreToolsLocked takes the lists DMN-4 kept, dropping those of an entry that is no longer a
// controller-mode one or that break TOOLS-1, and reports whether it dropped any. s.mu is held.
func (s *service) restoreToolsLocked(kept map[string]map[string]v1alpha1.ToolList) bool {
	dropped := false
	for name, lists := range kept {
		_, held := s.objects[v1alpha1.KindBot+"/"+name]
		for tool, list := range lists {
			if (held || !s.unread) && !s.garamToolLocked(name, tool) || v1alpha1.CheckToolList(list) != nil {
				dropped = true
				continue
			}
			if s.tools.lists[name] == nil {
				s.tools.lists[name] = map[string]v1alpha1.ToolList{}
			}
			s.tools.lists[name][tool] = list
			// A client served them before the daemon ended, and asks again.
			s.awaitToolClientLocked()
		}
	}
	return dropped
}

func (s *service) PutToolList(name, tool string, list v1alpha1.ToolList) (v1alpha1.ToolList, error) {
	if list.Tools == nil {
		list.Tools = []v1alpha1.Tool{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.objects[v1alpha1.KindBot+"/"+name]; !ok {
		return v1alpha1.ToolList{}, fmt.Errorf("%w: no Bot %s", ErrNotFound, name)
	}
	if !s.garamToolLocked(name, tool) {
		return v1alpha1.ToolList{}, fmt.Errorf("%w: the Bot declares no controller-mode tool %s", ErrToolNotDeclared, tool)
	}
	if err := v1alpha1.CheckToolList(list); err != nil {
		return v1alpha1.ToolList{}, fmt.Errorf("%w: %v", ErrInvalidRequest, err)
	}
	was, held := s.tools.lists[name][tool]
	if s.tools.lists[name] == nil {
		s.tools.lists[name] = map[string]v1alpha1.ToolList{}
	}
	s.tools.lists[name][tool] = list
	if err := s.saveLocked(); err != nil {
		if held {
			s.tools.lists[name][tool] = was
		} else {
			delete(s.tools.lists[name], tool)
		}
		return v1alpha1.ToolList{}, err
	}
	return list, nil
}

func (s *service) ToolList(name, tool string) (v1alpha1.ToolList, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	list, ok := s.tools.lists[name][tool]
	if !ok {
		return v1alpha1.ToolList{}, fmt.Errorf("%w: no tool list %s of %s", ErrNotFound, tool, name)
	}
	return list, nil
}

func (s *service) DeleteToolList(name, tool string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	was, ok := s.tools.lists[name][tool]
	if !ok {
		return fmt.Errorf("%w: no tool list %s of %s", ErrNotFound, tool, name)
	}
	delete(s.tools.lists[name], tool)
	if err := s.saveLocked(); err != nil {
		s.tools.lists[name][tool] = was
		return err
	}
	return nil
}

// awaitToolClientLocked has the calls nobody takes wait for the client that serves next. s.mu is held.
func (s *service) awaitToolClientLocked() {
	s.tools.awaited = s.opts.Now().Add(v1alpha1.ToolHandoverWindow)
}

func (s *service) HandOverTools() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.awaitToolClientLocked()
	s.tools.handed++
	close(s.tools.arrived)
	s.tools.arrived = make(chan struct{})
}

func (s *service) TakeToolCalls(ctx context.Context, wait time.Duration) []v1alpha1.ToolCall {
	timer := time.NewTimer(wait)
	defer timer.Stop()
	s.mu.Lock()
	handed := s.tools.handed
	s.mu.Unlock()
	for {
		if ctx.Err() != nil {
			return nil
		}
		s.mu.Lock()
		if handed != s.tools.handed {
			s.mu.Unlock()
			return []v1alpha1.ToolCall{} // the calls are the next client's
		}
		s.tools.awaited = time.Time{}
		taken := []v1alpha1.ToolCall{}
		for _, c := range s.tools.queue {
			c.taken = true
			taken = append(taken, c.ToolCall)
		}
		s.tools.queue = nil
		arrived := s.tools.arrived
		s.mu.Unlock()
		if len(taken) > 0 {
			return taken
		}
		select {
		case <-arrived:
		case <-timer.C:
			return taken
		case <-ctx.Done():
			return taken
		}
	}
}

func (s *service) ReturnToolCalls(calls []v1alpha1.ToolCall) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var back []*toolCall
	for _, call := range calls {
		if c := s.tools.calls[call.ID]; c != nil && c.taken {
			c.taken = false
			back = append(back, c)
		}
	}
	if len(back) == 0 {
		return
	}
	s.tools.queue = append(back, s.tools.queue...)
	close(s.tools.arrived)
	s.tools.arrived = make(chan struct{})
}

func (s *service) AnswerToolCall(id string, answer v1alpha1.ToolAnswer) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.tools.calls[id]
	if c == nil || !c.taken {
		return fmt.Errorf("%w: no open call %s", ErrNotFound, id)
	}
	s.endCallLocked(c, answer)
	return nil
}

// endCallLocked ends an open call with answer. s.mu is held.
func (s *service) endCallLocked(c *toolCall, answer v1alpha1.ToolAnswer) {
	if !s.dropCallLocked(c) {
		return
	}
	c.ended <- &answer
}

// dropCallLocked takes c from the open calls, and reports whether it was open. s.mu is held.
func (s *service) dropCallLocked(c *toolCall) bool {
	if s.tools.calls[c.ID] != c {
		return false
	}
	delete(s.tools.calls, c.ID)
	s.tools.queue = slices.DeleteFunc(s.tools.queue, func(q *toolCall) bool { return q == c })
	return true
}

func (s *service) Tools(name, tool string) ([]v1alpha1.Tool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.objects[v1alpha1.KindBot+"/"+name]; !ok {
		return nil, fmt.Errorf("%w: no Bot %s", ErrNotFound, name)
	}
	if !s.garamToolLocked(name, tool) {
		return nil, fmt.Errorf("%w: the Bot declares no controller-mode tool %s", ErrToolNotDeclared, tool)
	}
	return slices.Clone(s.tools.lists[name][tool].Tools), nil
}

func (s *service) CallTool(ctx context.Context, name, tool, mcpName string, arguments json.RawMessage) (v1alpha1.ToolAnswer, error) {
	s.mu.Lock()
	if !s.garamToolLocked(name, tool) {
		s.mu.Unlock()
		return v1alpha1.ToolAnswer{}, fmt.Errorf("%w: %s declares no controller-mode tool %s", ErrNotFound, name, tool)
	}
	open := 0
	for _, c := range s.tools.calls {
		if c.Bot == name {
			open++
		}
	}
	message := s.activity[name].message()
	var refused *v1alpha1.ToolAnswer
	refuse := func(code, text string) { e := v1alpha1.ToolError(code, text); refused = &e }
	switch {
	case !slices.ContainsFunc(s.tools.lists[name][tool].Tools, func(t v1alpha1.Tool) bool { return t.Name == mcpName }):
		s.mu.Unlock()
		return v1alpha1.ToolAnswer{}, fmt.Errorf("%w: %s", ErrUnknownTool, mcpName)
	case message == "":
		refuse(v1alpha1.ToolErrNoTask, "the Bot has no task in hand")
	case len(arguments) > v1alpha1.MaxToolPayload:
		refuse(v1alpha1.ToolErrTooLarge, "the arguments are larger than 1 MiB")
	case open >= v1alpha1.MaxOpenToolCalls:
		refuse(v1alpha1.ToolErrTooManyCalls, "the Bot holds 16 open calls")
	}
	if refused != nil {
		s.mu.Unlock()
		return *refused, nil
	}
	if len(arguments) == 0 {
		arguments = json.RawMessage(`{}`)
	}
	c := &toolCall{ToolCall: v1alpha1.ToolCall{
		ID: randomHex(16), Bot: name, Task: message, Tool: tool, Name: mcpName, Arguments: arguments,
		Deadline: s.opts.Now().UTC().Add(v1alpha1.ToolCallTimeout),
	}, ended: make(chan *v1alpha1.ToolAnswer, 1)}
	s.tools.calls[c.ID] = c
	s.tools.queue = append(s.tools.queue, c)
	close(s.tools.arrived)
	s.tools.arrived = make(chan struct{})
	var unclaimed *time.Timer
	unclaimed = time.AfterFunc(max(v1alpha1.ToolClaimWindow, s.tools.awaited.Sub(s.opts.Now())), func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if c.taken || s.tools.calls[c.ID] != c {
			return
		}
		if left := s.tools.awaited.Sub(s.opts.Now()); left > 0 {
			unclaimed.Reset(left) // a client handed over since the call arrived
			return
		}
		s.endCallLocked(c, v1alpha1.ToolError(v1alpha1.ToolErrNoClient, "no client serves this tool"))
	})
	s.mu.Unlock()
	defer unclaimed.Stop()
	deadline := time.AfterFunc(v1alpha1.ToolCallTimeout, func() { s.lapse(c) })
	defer deadline.Stop()
	select {
	case answer := <-c.ended:
		if answer == nil {
			return v1alpha1.ToolAnswer{}, errors.New("the daemon stopped")
		}
		return *answer, nil
	case <-ctx.Done():
		s.mu.Lock()
		defer s.mu.Unlock()
		s.dropCallLocked(c)
		return v1alpha1.ToolAnswer{}, ctx.Err()
	}
}

// lapse ends c unanswered, as its deadline passing does (CALL-7).
func (s *service) lapse(c *toolCall) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.endCallLocked(c, v1alpha1.ToolError(v1alpha1.ToolErrTimedOut, "no answer came by the deadline"))
}

func (s *service) PendingToolCalls(bot string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	ids := []string{}
	for _, c := range s.tools.queue {
		if c.Bot == bot {
			ids = append(ids, c.ID)
		}
	}
	return ids
}

func (s *service) LapseToolCalls() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range s.tools.calls {
		s.endCallLocked(c, v1alpha1.ToolError(v1alpha1.ToolErrTimedOut, "no answer came by the deadline"))
	}
}

// stopToolsLocked ends every open call with no answer, as the daemon's stop ends the harness's
// requests (CALL-7). s.mu is held.
func (s *service) stopToolsLocked() {
	for _, c := range s.tools.calls {
		if s.dropCallLocked(c) {
			c.ended <- nil
		}
	}
}
