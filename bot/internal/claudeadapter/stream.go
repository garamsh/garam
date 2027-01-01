package claudeadapter

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"reflect"
	"strings"
	"unicode"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
)

// streamLine is one line of `claude -p --output-format stream-json --verbose`, of which the
// adapter reads what the events need.
type streamLine struct {
	Type    string `json:"type"`
	Subtype string `json:"subtype"`
	// IsError and Result are the final `result` line's.
	IsError bool   `json:"is_error"`
	Result  string `json:"result"`
	// Errors are the final `result` line's where the harness ended before a turn, such as for a
	// conversation it does not find.
	Errors []string `json:"errors"`
	// APIErrorStatus is the status of the model API's refusal that the final `result` line ended on.
	APIErrorStatus int `json:"api_error_status"`
	// Error is the kind the harness gives the refusal, on the line of its notice of it.
	Error   string `json:"error"`
	Message struct {
		// Model is the model that wrote the line, noticeModel for one the harness wrote itself.
		Model string `json:"model"`
		// Content is an array of blocks, or a string for a user line that replays a prompt.
		Content json.RawMessage `json:"content"`
	} `json:"message"`
	// ParentToolUseID is the ID of the subagent call whose run made the line, empty for a line of
	// the harness's own (interface 2's SUB-1).
	ParentToolUseID string `json:"parent_tool_use_id"`
	// RateLimit is a `rate_limit_event` line's.
	RateLimit rateLimit `json:"rate_limit_info"`
	// Suggestion is a `prompt_suggestion` line's.
	Suggestion string `json:"suggestion"`
}

// taskLine is a `system` line of a subtype that says how a task of the harness's own stands, such as
// a subagent it runs in the background.
type taskLine struct {
	Subtype   string `json:"subtype"`
	TaskID    string `json:"task_id"`
	ToolUseID string `json:"tool_use_id"`
	// Backgrounded is nil where the line does not say.
	Backgrounded *bool `json:"is_backgrounded"`
	// Status is a `task_notification` line's.
	Status string `json:"status"`
}

const (
	taskStarted      = "task_started"
	taskNotification = "task_notification"
	// tasksChanged is the line that names every background task that runs, in place of the last one.
	tasksChanged = "background_tasks_changed"
	// turnStarted is the line that begins each turn of the harness.
	turnStarted = "init"
)

// subagent is a call that started a subagent.
type subagent struct {
	// parent is the parent of the call itself, background whether the harness runs it on past the
	// call's result, and ended whether its end has been said.
	parent            string
	background, ended bool
}

// noticeModel is the model a line of the harness's own names: a notice of what stopped the turn, such
// as a conversation too long for the model, and not the model's words.
const noticeModel = "<synthetic>"

type block struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Input     json.RawMessage `json:"input"`
	ToolUseID string          `json:"tool_use_id"`
	IsError   bool            `json:"is_error"`
	// Content is a tool_result block's.
	Content json.RawMessage `json:"content"`
}

// outcome is how a run of the harness ended, read from its `result` line.
type outcome struct {
	// Seen is whether the harness reported an end at all.
	Seen    bool
	Outcome v1alpha1.Outcome
	Reason  string
	Cause   v1alpha1.Cause
	// Notices are the harness's own notices of the run, which readStream keeps here where it is asked
	// to, not emitted.
	Notices []v1alpha1.Event
	// Answered is whether the model said or did anything, or may have in a line that could not be read.
	Answered bool
	// Silent is whether the harness started and ended without reporting an end, and Killed whether a
	// signal ended it then.
	Silent, Killed bool
	// Suggestion is what the harness suggests the person says next. No log holds it.
	Suggestion string
}

// readStream turns the harness's output into events, calling emit for each in order, until the
// stream ends. A line of a type the adapter does not read is skipped: the stream is the harness's,
// and carries more than the interface reports. A line that cannot be read is skipped and logged by
// its length and what is wrong with it, never by its words, and the lines after it are read.
//
// With hold the harness's own notices are kept in the outcome instead, for a caller that may run the
// task again. answered, where it is not nil, is told each time the harness comes to have answered,
// with a `result` line said and no task of its own open, after which the stream may carry a
// suggestion, and each time it stops being so: it has then another turn to take.
func readStream(r io.Reader, log *slog.Logger, hold bool, emit func(v1alpha1.Event), answered func(bool)) outcome {
	s := stream{hold: hold, told: answered, subagents: map[string]*subagent{}, open: map[string]bool{}}
	lines := bufio.NewReader(r)
	for {
		raw, err := lines.ReadBytes('\n')
		if len(bytes.TrimSpace(raw)) > 0 {
			if unread := s.read(raw, emit); unread != nil {
				s.skipped, s.answered = true, true
				log.Warn("a line of the harness's output could not be read and was skipped", "bytes", len(raw), "error", wordless(unread))
			}
			s.tell()
		}
		if err != nil {
			if !errors.Is(err, io.EOF) {
				log.Warn("the harness's output broke off", "error", err)
			}

			end := s.end
			if end.Outcome == v1alpha1.OutcomeCompleted {
				end.Suggestion = s.suggestion
			}
			end.Notices, end.Answered = s.notices, s.answered

			return end
		}
	}
}

// stream is what was read of one run's output.
type stream struct {
	end outcome
	// said is the harness's own last text, not a subagent's, and skipped whether a line after it was
	// not read.
	said    string
	skipped bool

	// refusal is the kind of the model API's refusal that the harness's last line said, empty for a
	// line that said none.
	refusal string

	// usage is what the harness last said of its account's usage limits.
	usage *v1alpha1.Usage

	// subagents are the calls that started one, by the call's ID.
	subagents map[string]*subagent

	hold     bool
	notices  []v1alpha1.Event
	answered bool

	// resulted is whether a turn's `result` line is the last thing of the turns that was read.
	resulted bool
	// open are the tasks of the harness's own that started in the background and whose end it has not
	// said, and listed how many it last said run there. It has another turn to take, or may, while
	// either says one is open.
	open   map[string]bool
	listed int

	told       func(bool)
	quiet      bool
	suggestion string
}

// tell says whether the harness has answered, where that changed.
func (s *stream) tell() {
	quiet := s.resulted && len(s.open) == 0 && s.listed == 0
	if quiet == s.quiet {
		return
	}
	s.quiet = quiet
	if s.told != nil {
		s.told(quiet)
	}
}

// turn says another turn of the harness's runs: what was suggested after the one before is not for
// the answer to come.
func (s *stream) turn() {
	s.resulted, s.suggestion = false, ""
}

// read reads one line and emits its events.
func (s *stream) read(raw []byte, emit func(v1alpha1.Event)) error {
	// The type is read alone first: a line of another type may give a field of streamLine another
	// shape.
	var kind struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(raw, &kind); err != nil {
		return err
	}
	if kind.Type == "system" {
		return s.task(raw, emit)
	}
	if kind.Type != "assistant" && kind.Type != "user" && kind.Type != "result" && kind.Type != usageLine && kind.Type != suggestionLine {
		return nil
	}
	var line streamLine
	if err := json.Unmarshal(raw, &line); err != nil {
		if kind.Type == usageLine || kind.Type == suggestionLine {
			// It says nothing of the task, so nothing of the answer is missing with it.
			return nil
		}
		return err
	}
	if line.Type == usageLine {
		if usage := line.RateLimit.usage(s.usage); usage != nil && !reflect.DeepEqual(usage, s.usage) {
			s.usage = usage
			emit(v1alpha1.Event{Type: v1alpha1.EventUsage, Usage: usage})
		}

		return nil
	}
	if line.Type == suggestionLine {
		s.suggestion = suggestion(line.Suggestion)

		return nil
	}
	if line.Type == "result" {
		s.end = outcome{Seen: true, Outcome: v1alpha1.OutcomeCompleted}
		s.resulted, s.suggestion = true, ""
		if line.IsError || line.Subtype != "success" {
			s.end.Outcome, s.end.Reason = v1alpha1.OutcomeFailed, failure(line)
			s.end.Cause = causeOf(s.refusal, line.APIErrorStatus)
		} else if s.skipped && line.Result != "" && line.Result != s.said {
			// The line that said the answer may be the one skipped, and the result repeats it.
			emit(v1alpha1.Event{Type: v1alpha1.EventMessage, Text: line.Result})
		}

		return nil
	}
	s.turn()
	if line.ParentToolUseID == "" {
		s.refusal = line.Error
	}
	bs, err := blocks(line.Message.Content)
	if err != nil {
		return err
	}
	for _, b := range bs {
		if e, ok := b.event(line.Type); ok {
			e.Parent = line.ParentToolUseID
			if e.Type == v1alpha1.EventToolCall && e.Call.Agent != "" {
				s.subagents[e.Call.ID] = &subagent{parent: e.Parent}
			}
			// A backgrounded subagent's call is answered as soon as it starts, and that answer is not
			// its end (SUB-1).
			if e.Type == v1alpha1.EventToolResult {
				if a := s.subagents[e.Result.ID]; a != nil && a.background {
					continue
				}
			}
			if e.Type == v1alpha1.EventMessage && e.Parent == "" {
				s.said, s.skipped = e.Text, false
			}
			notice := line.Message.Model == noticeModel
			e.Notice = notice && e.Type == v1alpha1.EventMessage
			if notice && s.hold {
				s.notices = append(s.notices, e)
				continue
			}
			s.answered = s.answered || !notice
			emit(e)
		}
	}

	return nil
}

// task reads a `system` line: which tasks of the harness's own run, that a turn began, and the end of a backgrounded subagent is said by the notification of its
// task, and is the result of the call that started it. A line of another subtype, and one of a call
// that started no subagent, such as a background shell command's, says nothing to the interface.
func (s *stream) task(raw []byte, emit func(v1alpha1.Event)) error {
	var subtype struct {
		Subtype string `json:"subtype"`
	}
	if err := json.Unmarshal(raw, &subtype); err != nil {
		return nil
	}
	switch subtype.Subtype {
	case turnStarted:
		s.turn()
		return nil
	case tasksChanged:
		var changed struct {
			Tasks []json.RawMessage `json:"tasks"`
		}
		if err := json.Unmarshal(raw, &changed); err != nil {
			return err
		}
		s.listed = len(changed.Tasks)
		return nil
	case taskStarted, taskNotification:
	default:
		return nil
	}
	var line taskLine
	if err := json.Unmarshal(raw, &line); err != nil {
		return err
	}
	switch {
	case line.Subtype == taskNotification:
		// The notice of an end is given to the harness's model, in a turn of its own.
		delete(s.open, line.TaskID)
		s.resulted = false
	case line.Backgrounded == nil || *line.Backgrounded:
		s.open[line.TaskID] = true
	}
	a := s.subagents[line.ToolUseID]
	switch {
	case a == nil:
	case line.Subtype == taskStarted:
		a.background = a.background || line.Backgrounded != nil && *line.Backgrounded
	case a.background && !a.ended:
		a.ended = true
		emit(v1alpha1.Event{Type: v1alpha1.EventToolResult, Parent: a.parent, Result: &v1alpha1.ToolResult{ID: line.ToolUseID, IsError: line.Status != "completed"}})
	}

	return nil
}

// wordless is err without the value a type error quotes from the line.
func wordless(err error) error {
	var mismatch *json.UnmarshalTypeError
	if !errors.As(err, &mismatch) {
		return err
	}
	shape, _, _ := strings.Cut(mismatch.Value, " ")

	return fmt.Errorf("the field %q holds a %s", mismatch.Field, shape)
}

// blocks reads a line's content; a string, which replays a prompt, and no content hold no block.
func blocks(raw json.RawMessage) ([]block, error) {
	if raw = bytes.TrimSpace(raw); len(raw) == 0 || raw[0] == '"' {
		return nil, nil
	}
	var bs []block
	if err := json.Unmarshal(raw, &bs); err != nil {
		return nil, err
	}

	return bs, nil
}

// event is the interface's event for a block, without its sequence number or task.
func (b block) event(line string) (v1alpha1.Event, bool) {
	switch {
	case line == "assistant" && b.Type == "text" && b.Text != "":
		return v1alpha1.Event{Type: v1alpha1.EventMessage, Text: b.Text}, true
	case line == "assistant" && b.Type == "tool_use":
		server, name := splitTool(b.Name)
		call := &v1alpha1.ToolCall{ID: b.ID, Tool: server, Name: name, Input: b.Input}
		if server != "" {
			call.Server, call.Kind = true, v1alpha1.ToolKindOther
		} else {
			describe(call)
			if subagentTools[name] {
				call.Agent = subagentOf(b.Input)
			}
		}

		return v1alpha1.Event{Type: v1alpha1.EventToolCall, Call: call}, true
	case line == "user" && b.Type == "tool_result":
		return v1alpha1.Event{Type: v1alpha1.EventToolResult, Result: &v1alpha1.ToolResult{ID: b.ToolUseID, IsError: b.IsError, Output: resultText(b.Content)}}, true
	}

	return v1alpha1.Event{}, false
}

// subagentTools are the harness's own tools that start a subagent: Task, which later releases of
// Claude Code name Agent.
var subagentTools = map[string]bool{"Task": true, "Agent": true}

// defaultSubagent is the kind Claude Code runs where a call names none.
const defaultSubagent = "general-purpose"

// subagentOf is the name of the subagent a call starts: its subagent_type, or the default where it
// names none. The call's prompt and description are not read (SUB-1).
func subagentOf(input json.RawMessage) string {
	var args struct {
		Type string `json:"subagent_type"`
	}
	_ = json.Unmarshal(input, &args)
	name := strings.TrimSpace(args.Type)
	if name == "" || len(name) > maxSubagentName || strings.ContainsFunc(name, unicode.IsControl) {
		return defaultSubagent
	}

	return name
}

// maxSubagentName bounds the subagent's name the adapter passes on.
const maxSubagentName = 64

// splitTool reads the name Claude Code gives a tool: an MCP tool is mcp__<server>__<tool>, and
// the server is empty for a tool of the harness's own, such as Bash.
func splitTool(name string) (server, tool string) {
	rest, ok := strings.CutPrefix(name, "mcp__")
	if !ok {
		return "", name
	}
	server, tool, ok = strings.Cut(rest, "__")
	if !ok {
		return "", name
	}

	return server, tool
}

// The kinds Claude Code gives a refusal of the model API, read from release 2.1.358.
const (
	refusedBilling = "billing_error"
	refusedRate    = "rate_limit"
)

// causeOf is what the model API's refusal that ended a turn means for the account: by the kind the
// harness gives it, and by its status where that says none. A 400 is of many things, a spent credit
// among them, which its kind alone tells apart. The kind authentication_failed is a 403's too, of a
// credential that is taken and may not do this, so a refused credential is told by its status.
func causeOf(kind string, status int) v1alpha1.Cause {
	switch {
	case kind == refusedBilling || status == http.StatusPaymentRequired:
		return v1alpha1.CauseBalanceEmpty
	case kind == refusedRate || status == http.StatusTooManyRequests:
		return v1alpha1.CauseUsageLimit
	case status == http.StatusUnauthorized:
		return v1alpha1.CauseCredentialRefused
	}

	return ""
}

func failure(line streamLine) string {
	if line.Result != "" {
		return line.Result
	}

	if len(line.Errors) > 0 {
		return strings.Join(line.Errors, "; ")
	}

	return "the harness ended with " + line.Subtype
}
