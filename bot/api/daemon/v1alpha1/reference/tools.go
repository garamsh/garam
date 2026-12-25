package reference

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"time"

	declaration "github.com/garamsh/garam/bot/api/declaration/v1alpha1"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
)

// tools is what the reference holds of the tools a client serves (TOOLS-1 to CALL-10). Its lists are
// kept across Restart (TOOLS-4); its calls are not.
type tools struct {
	// lists holds each Bot's lists by entry name.
	lists map[string]map[string]v1alpha1.ToolList
	// messages holds the message each Bot's task in hand handles, as its host reports it (CALL-2).
	messages map[string]string
	calls    map[string]*toolCall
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
	ended chan toolEnd
}

// toolEnd is how a call ended: an answer, or no answer at all where the harness's request ends with
// none, as a restart ends it.
type toolEnd struct {
	answer *v1alpha1.ToolAnswer
	err    error
}

// RPCError is a JSON-RPC error MCP answers the harness in place of a result (CALL-10).
type RPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// Pending is the fixture's answer to tool pending: the identifiers of the calls no poll has taken.
type Pending struct {
	IDs []string `json:"ids"`
}

// ToolResult is how a call of the harness ended: Result, or RPCError where MCP answers one.
type ToolResult struct {
	Result   *v1alpha1.ToolAnswer `json:"result,omitempty"`
	RPCError *RPCError            `json:"rpcError,omitempty"`
}

// errInvalidParams is the JSON-RPC code MCP answers an unknown tool with.
const errInvalidParams = -32602

func newTools() tools {
	return tools{lists: map[string]map[string]v1alpha1.ToolList{}, messages: map[string]string{}}
}

// restartToolsLocked ends every open call, as a restart ends the harness's requests, and keeps the
// lists. s.mu is held.
func (s *Server) restartToolsLocked() {
	for _, c := range s.tools.calls {
		c.ended <- toolEnd{err: errors.New("the daemon restarted")}
	}
	s.tools.calls, s.tools.queue, s.tools.messages = map[string]*toolCall{}, nil, map[string]string{}
	if s.tools.arrived != nil {
		close(s.tools.arrived)
	}
	s.tools.arrived = make(chan struct{})
}

// garamToolLocked reports whether bot declares a controller-mode entry named tool: one with no server,
// which interface 1 admits only with no credential either (TOOL-1). s.mu is held.
func (s *Server) garamToolLocked(bot, tool string) bool {
	o, ok := s.objects[v1alpha1.KindBot+"/"+bot]
	if !ok {
		return false
	}
	b, ok := o.value.(*declaration.Bot)
	if !ok {
		return false
	}
	return slices.ContainsFunc(b.Spec.Permissions.Tools, func(t declaration.ToolPermission) bool {
		return t.Name == tool && t.Server == ""
	})
}

// pruneToolsLocked drops the lists of bot's entries that are no longer controller-mode ones, all of them
// where bot is gone (TOOLS-4), and ends its open calls where it is gone. s.mu is held.
func (s *Server) pruneToolsLocked(bot string) {
	for tool := range s.tools.lists[bot] {
		if !s.garamToolLocked(bot, tool) {
			delete(s.tools.lists[bot], tool)
		}
	}
	if _, present := s.objects[v1alpha1.KindBot+"/"+bot]; present {
		return
	}
	delete(s.tools.lists, bot)
	delete(s.tools.messages, bot)
	for _, c := range s.tools.calls {
		if c.Bot == bot {
			s.endCallLocked(c, v1alpha1.ToolError(v1alpha1.ToolErrBotDeleted, "the Bot was deleted"))
		}
	}
}

// ownerTools serves h to the place owner's uids alone (TOOLS-5).
func ownerTools(owners []int, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !v1alpha1.Admitted(r.Context(), owners) {
			fail(w, http.StatusForbidden, v1alpha1.ErrToolForbidden, "the tools are the place owner's")
			return
		}
		h(w, r)
	}
}

func (s *Server) putToolList(w http.ResponseWriter, r *http.Request) {
	bot, tool := r.PathValue("name"), r.PathValue("tool")
	data, err := io.ReadAll(r.Body)
	if err != nil {
		failWith(w, err)
		return
	}
	var list v1alpha1.ToolList
	if err := json.Unmarshal(data, &list); err != nil {
		failWith(w, err)
		return
	}
	if list.Tools == nil {
		list.Tools = []v1alpha1.Tool{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case s.objects[v1alpha1.KindBot+"/"+bot] == nil:
		fail(w, http.StatusNotFound, v1alpha1.ErrNotFound, "no such Bot")
	case !s.garamToolLocked(bot, tool):
		fail(w, http.StatusConflict, v1alpha1.ErrToolNotDeclared, "the Bot declares no controller-mode tool of that name")
	default:
		if err := v1alpha1.CheckToolList(list); err != nil {
			fail(w, http.StatusBadRequest, v1alpha1.ErrInvalidRequest, err.Error())
			return
		}
		if s.tools.lists[bot] == nil {
			s.tools.lists[bot] = map[string]v1alpha1.ToolList{}
		}
		s.tools.lists[bot][tool] = list
		answer(w, http.StatusOK, list)
	}
}

func (s *Server) getToolList(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if list, ok := s.tools.lists[r.PathValue("name")][r.PathValue("tool")]; ok {
		answer(w, http.StatusOK, list)
		return
	}
	fail(w, http.StatusNotFound, v1alpha1.ErrNotFound, "no such tool list")
}

func (s *Server) deleteToolList(w http.ResponseWriter, r *http.Request) {
	bot, tool := r.PathValue("name"), r.PathValue("tool")
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.tools.lists[bot][tool]; !ok {
		fail(w, http.StatusNotFound, v1alpha1.ErrNotFound, "no such tool list")
		return
	}
	delete(s.tools.lists[bot], tool)
	w.WriteHeader(http.StatusNoContent)
}

// pollToolCalls takes the calls no poll has taken, holding the request up to wait seconds for one
// (CALL-3, CALL-4).
func (s *Server) pollToolCalls(w http.ResponseWriter, r *http.Request) {
	wait := v1alpha1.MaxToolCallsWait
	if raw := r.URL.Query().Get("wait"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 || n > v1alpha1.MaxToolCallsWait {
			fail(w, http.StatusBadRequest, v1alpha1.ErrInvalidRequest, "wait is from 0 to 50")
			return
		}
		wait = n
	}
	timer := time.NewTimer(time.Duration(wait) * time.Second)
	defer timer.Stop()
	s.mu.Lock()
	handed := s.tools.handed
	s.mu.Unlock()
	for {
		if r.Context().Err() != nil {
			return // a poll that ended takes no call: it could not be given it (CALL-4)
		}
		s.mu.Lock()
		if handed != s.tools.handed {
			s.mu.Unlock()
			answer(w, http.StatusOK, v1alpha1.ToolCalls{Calls: []v1alpha1.ToolCall{}}) // they are the next client's
			return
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
			answer(w, http.StatusOK, v1alpha1.ToolCalls{Calls: taken})
			return
		}
		select {
		case <-arrived:
		case <-timer.C:
			answer(w, http.StatusOK, v1alpha1.ToolCalls{Calls: taken})
			return
		case <-r.Context().Done():
			return
		}
	}
}

// handOverTools has the calls no poll takes wait for the client that serves next (CALL-11).
func (s *Server) handOverTools(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tools.awaited = s.now().Add(v1alpha1.ToolHandoverWindow)
	s.tools.handed++
	close(s.tools.arrived)
	s.tools.arrived = make(chan struct{})
	w.WriteHeader(http.StatusNoContent)
}

// answerToolCall takes the client's answer to a call it was given (CALL-5).
func (s *Server) answerToolCall(w http.ResponseWriter, r *http.Request) {
	data, err := io.ReadAll(io.LimitReader(r.Body, v1alpha1.MaxToolPayload+1))
	if err != nil {
		failWith(w, err)
		return
	}
	given, err := v1alpha1.ReadToolAnswer(data)
	if err != nil {
		fail(w, http.StatusBadRequest, v1alpha1.ErrInvalidRequest, err.Error())
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.tools.calls[r.PathValue("id")]
	if c == nil || !c.taken {
		fail(w, http.StatusNotFound, v1alpha1.ErrNotFound, "no open call of that identifier")
		return
	}
	s.endCallLocked(c, given)
	w.WriteHeader(http.StatusNoContent)
}

// endCallLocked ends an open call with result. s.mu is held.
func (s *Server) endCallLocked(c *toolCall, result v1alpha1.ToolAnswer) {
	if s.tools.calls[c.ID] != c {
		return
	}
	delete(s.tools.calls, c.ID)
	s.tools.queue = slices.DeleteFunc(s.tools.queue, func(q *toolCall) bool { return q == c })
	c.ended <- toolEnd{answer: &result}
}

// CallTool is bot's harness calling the MCP tool name of its controller-mode entry tool through the
// daemon's tool proxy (DMN-9). It waits for the call to end, or for ctx's, which ends the call.
func (s *Server) CallTool(ctx context.Context, bot, tool, name string, arguments json.RawMessage) (ToolResult, error) {
	s.mu.Lock()
	if !s.garamToolLocked(bot, tool) {
		s.mu.Unlock()
		return ToolResult{}, fmt.Errorf("%s declares no controller-mode tool %q", bot, tool)
	}
	refuse := func(code, text string) (ToolResult, error) {
		s.mu.Unlock()
		result := v1alpha1.ToolError(code, text)
		return ToolResult{Result: &result}, nil
	}
	list := s.tools.lists[bot][tool]
	open := 0
	for _, c := range s.tools.calls {
		if c.Bot == bot {
			open++
		}
	}
	message, inHand := s.tools.messages[bot]
	switch {
	case !slices.ContainsFunc(list.Tools, func(t v1alpha1.Tool) bool { return t.Name == name }):
		s.mu.Unlock()
		return ToolResult{RPCError: &RPCError{Code: errInvalidParams, Message: "unknown tool: " + name}}, nil
	case !inHand || message == "":
		return refuse(v1alpha1.ToolErrNoTask, "the Bot has no task in hand")
	case len(arguments) > v1alpha1.MaxToolPayload:
		return refuse(v1alpha1.ToolErrTooLarge, "the arguments are larger than 1 MiB")
	case open >= v1alpha1.MaxOpenToolCalls:
		return refuse(v1alpha1.ToolErrTooManyCalls, "the Bot holds 16 open calls")
	}
	c := &toolCall{ToolCall: v1alpha1.ToolCall{
		ID: randomHex(16), Bot: bot, Task: message, Tool: tool, Name: name, Arguments: arguments,
		Deadline: s.now().Add(v1alpha1.ToolCallTimeout),
	}, ended: make(chan toolEnd, 1)}
	s.tools.calls[c.ID] = c
	s.tools.queue = append(s.tools.queue, c)
	close(s.tools.arrived)
	s.tools.arrived = make(chan struct{})
	var unclaimed *time.Timer
	unclaimed = time.AfterFunc(max(v1alpha1.ToolClaimWindow, s.tools.awaited.Sub(s.now())), func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if c.taken || s.tools.calls[c.ID] != c {
			return
		}
		if left := s.tools.awaited.Sub(s.now()); left > 0 {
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
	case end := <-c.ended:
		if end.err != nil {
			return ToolResult{}, end.err
		}
		return ToolResult{Result: end.answer}, nil
	case <-ctx.Done():
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.tools.calls[c.ID] == c {
			delete(s.tools.calls, c.ID)
			s.tools.queue = slices.DeleteFunc(s.tools.queue, func(q *toolCall) bool { return q == c })
		}
		return ToolResult{}, ctx.Err()
	}
}

// PendingToolCalls answers the identifiers of bot's open calls no poll has taken, oldest first.
func (s *Server) PendingToolCalls(bot string) []string {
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

// lapse ends c unanswered, as its deadline passing does (CALL-7).
func (s *Server) lapse(c *toolCall) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.endCallLocked(c, v1alpha1.ToolError(v1alpha1.ToolErrTimedOut, "no answer came by the deadline"))
}

// LapseToolCalls has the deadline of every open call pass now (CALL-7).
func (s *Server) LapseToolCalls() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range s.tools.calls {
		s.endCallLocked(c, v1alpha1.ToolError(v1alpha1.ToolErrTimedOut, "no answer came by the deadline"))
	}
}
