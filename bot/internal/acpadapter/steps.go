package acpadapter

import (
	"bytes"
	"cmp"
	"encoding/json"
	"path/filepath"
	"strings"
	"time"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
)

// keptOutput is the most of each end of an output that came in pieces a call's result is made from.
// It is more than an event holds, so the event's cut is what a caller sees (STEP-3).
const keptOutput = 64 << 10

// pieceEvery is how often a running call's output is told: a piece that comes sooner after the last
// one waits and joins the ones after it.
const pieceEvery = 500 * time.Millisecond

// codexKinds is what each tool codex-acp names does (interface 2's STEP-1). It names no other call
// of Codex's own, and a call with no name is of the kind other.
var codexKinds = map[string]v1alpha1.ToolKind{
	"exec_command": v1alpha1.ToolKindCommand,
	"write_stdin":  v1alpha1.ToolKindCommand,
	"view_image":   v1alpha1.ToolKindRead,
}

// opencodeKinds is what each of opencode's own tools does, by its name (STEP-1). bash is shell's
// name before release 2. apply_patch is not here: a server apply's tool patch is named the same, and
// opencode marks no server's tool, so what it does is not known.
var opencodeKinds = map[string]v1alpha1.ToolKind{
	"bash":      v1alpha1.ToolKindCommand,
	"shell":     v1alpha1.ToolKindCommand,
	"read":      v1alpha1.ToolKindRead,
	"edit":      v1alpha1.ToolKindEdit,
	"write":     v1alpha1.ToolKindCreate,
	"glob":      v1alpha1.ToolKindSearch,
	"grep":      v1alpha1.ToolKindSearch,
	"webfetch":  v1alpha1.ToolKindFetch,
	"websearch": v1alpha1.ToolKindWebSearch,
	"task":      v1alpha1.ToolKindSubagent,
	"skill":     v1alpha1.ToolKindSkill,
}

// opencodeResultDirs is where opencode saves a result too large to hand its model: under
// opencode/tool-output in its data folder (bot ADR 0117 decision 10).
func opencodeResultDirs(env []string) []string {
	data := cmp.Or(lastOf(env, "XDG_DATA_HOME"), filepath.Join(lastOf(env, "HOME"), ".local", "share"))
	if !filepath.IsAbs(data) {
		return nil
	}

	return []string{filepath.Join(data, "opencode", "tool-output")}
}

// lastOf is the value a process given env has of name.
func lastOf(env []string, name string) string {
	for i := len(env) - 1; i >= 0; i-- {
		if value, ok := strings.CutPrefix(env[i], name+"="); ok {
			return value
		}
	}

	return ""
}

// step is one tool call of the running task.
type step struct {
	call v1alpha1.ToolCall
	// told is whether the call's event has been emitted, and ended whether its result's has.
	told, ended bool
	// location is the first file the agent named for the call.
	location string
	// whole is the output as the agent last gave it, where it gives all there is each time.
	whole string
	// pieces is the output that came in pieces.
	pieces ends
	exit   *int
	// pending is the output not yet told, sent when the last piece was, and later tells pending.
	pending strings.Builder
	sent    time.Time
	later   *time.Timer
}

// ends keeps both ends of a text that comes in pieces, and counts all of it.
type ends struct {
	head, tail []byte
	total      int
}

func (e *ends) add(s string) {
	e.total += len(s)
	if room := keptOutput - len(e.head); room > 0 {
		n := min(room, len(s))
		e.head, s = append(e.head, s[:n]...), s[n:]
	}
	e.tail = append(e.tail, s...)
	if over := len(e.tail) - keptOutput; over > keptOutput {
		e.tail = append(e.tail[:0], e.tail[over:]...)
	}
}

// text is what was kept, and where something between its ends was not, the cut that says so.
func (e *ends) text() (string, *v1alpha1.Cut) {
	tail := e.tail[max(0, len(e.tail)-keptOutput):]
	text := string(e.head) + string(tail)
	if len(text) == e.total {
		return text, nil
	}

	return text, &v1alpha1.Cut{Bytes: e.total, At: len(e.head)}
}

// begin reports the tool_call u: its event at once, or, of a pending call, when the agent next tells
// of it, which is when opencode tells the call's input. s.mu is held.
func (s *session) begin(u sessionUpdate) {
	s.flush()
	st := &step{call: s.describe(u)}
	s.steps[u.ToolCallID] = st
	s.order = append(s.order, st)
	st.merge(u)
	if u.Status != toolPending {
		s.tell(st)
		s.progress(st, u)
	}
}

// advance reports the tool_call_update u. s.mu is held.
func (s *session) advance(u sessionUpdate) {
	st := s.steps[u.ToolCallID]
	if st == nil {
		// An agent's update of a call it never told of ends it all the same.
		st = &step{call: v1alpha1.ToolCall{ID: u.ToolCallID}, told: true}
		s.steps[u.ToolCallID] = st
	}
	if st.ended {
		return
	}
	before := st.call.Input
	st.merge(u)
	if !st.told {
		s.tell(st)
	} else if !bytes.Equal(before, st.call.Input) {
		s.emit(v1alpha1.Event{Type: v1alpha1.EventToolUpdate, Update: &v1alpha1.ToolUpdate{ID: st.call.ID, Input: st.call.Input}})
	}
	s.progress(st, u)
}

// describe says what the call u starts is: its names, whether it is a tool server's, and its kind,
// read off the tool's name and never off ACP's kind or a title (STEP-1).
func (s *session) describe(u sessionUpdate) v1alpha1.ToolCall {
	name := u.Name
	if name == "" && s.cfg.Profile.TitledTools {
		name = u.Title
	}
	call := v1alpha1.ToolCall{ID: u.ToolCallID, Name: name, Kind: cmp.Or(s.cfg.Profile.Kinds[name], v1alpha1.ToolKindOther)}
	// A server's tool is told by its name, which an agent that gives none may put in the title.
	named := cmp.Or(u.Name, u.Title)
	if server, tool := splitTool(named); server != "" {
		call.Tool, call.Name, call.Server, call.Kind = server, tool, true, v1alpha1.ToolKindOther
	}
	if server, tool, ok := s.serverNamed(named); ok {
		call.Tool, call.Name, call.Server, call.Kind = server, tool, true, v1alpha1.ToolKindOther
	}
	if u.Meta.IsMCPToolCall {
		call.Server, call.Kind = true, v1alpha1.ToolKindOther
		var mcp struct {
			Server string `json:"server"`
			Tool   string `json:"tool"`
		}
		if json.Unmarshal(u.RawInput, &mcp) == nil && mcp.Tool != "" {
			call.Tool, call.Name = mcp.Server, mcp.Tool
		}
	}
	if call.Name == "" {
		call.Name = u.Title
	}

	return call
}

// serverNamed reads name as a tool of one of the session's MCP servers, where the agent names such a
// tool after its server.
func (s *session) serverNamed(name string) (server, tool string, ok bool) {
	if !s.cfg.Profile.ServerNamedTools {
		return "", "", false
	}
	for server := range s.tools {
		if tool, ok := strings.CutPrefix(name, server+"_"); ok {
			return server, tool, true
		}
	}

	return "", "", false
}

// merge takes into the step what u says of the call's input, files and title.
func (st *step) merge(u sessionUpdate) {
	if len(u.Locations) > 0 && u.Locations[0].Path != "" {
		st.location = u.Locations[0].Path
	}
	raw := input(u.RawInput)
	if u.Meta.IsMCPToolCall {
		var mcp struct {
			Arguments json.RawMessage `json:"arguments"`
		}
		if json.Unmarshal(raw, &mcp) == nil && mcp.Arguments != nil {
			raw = input(mcp.Arguments)
		}
	}
	if raw != nil {
		st.call.Input = raw
	}
	if st.told {
		return
	}
	if u.Title != "" && u.Title != st.call.Name && !st.call.Server {
		st.call.Title = u.Title
	}
}

// subject fills in what the call acts on and the phrase the model wrote for it, from its input.
func (st *step) subject() {
	var args struct {
		Description string          `json:"description"`
		Command     json.RawMessage `json:"command"`
		FilePath    string          `json:"filePath"`
		Path        string          `json:"path"`
		Pattern     string          `json:"pattern"`
		URL         string          `json:"url"`
		Query       string          `json:"query"`
		Name        string          `json:"name"`
	}
	// An input of another shape says neither.
	_ = json.Unmarshal(st.call.Input, &args)
	call := &st.call
	switch call.Kind {
	case v1alpha1.ToolKindCommand:
		var words []string
		switch {
		case json.Unmarshal(args.Command, &call.Subject) == nil:
			words, _ = shellWords(call.Subject)
		case json.Unmarshal(args.Command, &words) == nil:
			call.Subject = strings.Join(words, " ")
		}
		// Codex runs the model's command in a shell, which is not what the model asked for.
		if call.Name == "exec_command" {
			if command, ok := wrapped(words); ok {
				call.Subject = command
			}
		}
		// Codex says a command that reads a file as the file alone.
		call.Label, call.Subject = args.Description, cmp.Or(call.Subject, st.location)
	case v1alpha1.ToolKindSubagent:
		call.Label = args.Description
	case v1alpha1.ToolKindRead, v1alpha1.ToolKindEdit, v1alpha1.ToolKindCreate:
		call.Subject = cmp.Or(args.FilePath, args.Path, st.location)
	case v1alpha1.ToolKindSearch:
		call.Subject = args.Pattern
	case v1alpha1.ToolKindFetch:
		call.Subject = args.URL
	case v1alpha1.ToolKindWebSearch:
		call.Subject = args.Query
	case v1alpha1.ToolKindSkill:
		call.Subject = args.Name
	}
	if call.Title == call.Subject {
		call.Title = ""
	}
}

// wrapped is the command words run in a shell of their own.
func wrapped(words []string) (string, bool) {
	if len(words) != 3 || words[1] != "-lc" && words[1] != "-c" {
		return "", false
	}
	switch filepath.Base(words[0]) {
	case "bash", "sh", "zsh":
		return words[2], true
	}

	return "", false
}

// shellWords splits line as a POSIX shell reads its quoting. It answers false for a line a shell would
// do more with than take the words as written: an operator, an expansion or a quote left open.
func shellWords(line string) ([]string, bool) {
	var words []string
	var word strings.Builder
	var quote byte
	begun := false
	for i := 0; i < len(line); i++ {
		switch c := line[i]; {
		case quote == '\'':
			if c == quote {
				quote = 0
			} else {
				word.WriteByte(c)
			}
		case quote == '"':
			switch {
			case c == quote:
				quote = 0
			case c == '$' || c == '`':
				return nil, false
			case c == '\\' && i+1 < len(line) && strings.IndexByte("$`\"\\\n", line[i+1]) >= 0:
				i++
				if line[i] != '\n' {
					word.WriteByte(line[i])
				}
			default:
				word.WriteByte(c)
			}
		case c == '\'' || c == '"':
			quote, begun = c, true
		case c == '\\':
			if i+1 == len(line) {
				return nil, false
			}
			i++
			if line[i] != '\n' {
				word.WriteByte(line[i])
				begun = true
			}
		case c == ' ' || c == '\t':
			if begun || word.Len() > 0 {
				words = append(words, word.String())
				word.Reset()
				begun = false
			}
		case strings.IndexByte("|&;<>()$`\n", c) >= 0:
			return nil, false
		default:
			word.WriteByte(c)
		}
	}
	if quote != 0 {
		return nil, false
	}
	if begun || word.Len() > 0 {
		words = append(words, word.String())
	}

	return words, true
}

// tell emits the step's call. s.mu is held.
func (s *session) tell(st *step) {
	s.flush()
	st.subject()
	st.told = true
	call := st.call
	s.emit(v1alpha1.Event{Type: v1alpha1.EventToolCall, Call: &call})
}

// progress takes the output and the end u tells of. s.mu is held.
func (s *session) progress(st *step, u sessionUpdate) {
	if code := cmp.Or(u.Meta.TerminalExit.ExitCode, u.RawOutput.exit()); code != nil {
		st.exit = code
	}
	done := u.Status == toolCompleted || u.Status == toolFailed
	piece := u.Meta.TerminalOutputDelta.Data
	st.pieces.add(piece)
	if s.cfg.Profile.WholeOutput && !done {
		if whole := contentText(u.Content); whole != "" {
			piece = since(st.whole, whole)
			st.whole = whole
		}
	}
	if done {
		s.end(st, u)
		return
	}
	if piece != "" {
		st.pending.WriteString(piece)
		if wait := pieceEvery - time.Since(st.sent); wait <= 0 {
			s.tellOutput(st)
		} else if st.later == nil {
			st.later = time.AfterFunc(wait, func() {
				s.mu.Lock()
				defer s.mu.Unlock()
				if s.emit != nil && s.steps[st.call.ID] == st && !st.ended {
					s.tellOutput(st)
				}
			})
		}
	}
}

// tellOutput emits the output not yet told. s.mu is held.
func (s *session) tellOutput(st *step) {
	st.stopLater()
	if st.pending.Len() == 0 {
		return
	}
	s.flush()
	s.emit(v1alpha1.Event{Type: v1alpha1.EventToolUpdate, Update: &v1alpha1.ToolUpdate{ID: st.call.ID, Output: st.pending.String()}})
	st.pending.Reset()
	st.sent = time.Now()
}

func (st *step) stopLater() {
	if st.later != nil {
		st.later.Stop()
		st.later = nil
	}
}

// since is what whole says that before did not: the rest of it, where it begins as before did, and
// otherwise, where the agent kept only the latest of the output, what follows the longest end of
// before that whole begins with. Where repeating output leaves whole the same as before, nothing tells
// what of it is new, and no piece is told: the result has it all.
func since(before, whole string) string {
	if rest, ok := strings.CutPrefix(whole, before); ok {
		return rest
	}

	return whole[overlap(before, whole):]
}

// overlap is the length of the longest end of before that whole begins with.
func overlap(before, whole string) int {
	if whole == "" {
		return 0
	}
	// border[i] is the length of the longest proper start of whole[:i+1] that also ends it.
	border := make([]int, len(whole))
	for i, n := 1, 0; i < len(whole); i++ {
		for n > 0 && whole[i] != whole[n] {
			n = border[n-1]
		}
		if whole[i] == whole[n] {
			n++
		}
		border[i] = n
	}
	n := 0
	for i := max(0, len(before)-len(whole)); i < len(before); i++ {
		for n > 0 && (n == len(whole) || before[i] != whole[n]) {
			n = border[n-1]
		}
		if before[i] == whole[n] {
			n++
		}
	}

	return n
}

// end reports a call's result, whose output is all the agent gave of it: the pieces not yet told are
// in it. A command that ended with a code other than 0 failed, whatever the agent calls it. s.mu is
// held.
func (s *session) end(st *step, u sessionUpdate) {
	s.flush()
	st.ended = true
	st.stopLater()
	output, cut := st.pieces.text()
	if output == "" {
		output = cmp.Or(contentText(u.Content), u.RawOutput.text(), st.whole)
	}
	failed := u.Status == toolFailed || u.RawOutput.Result.IsError || (st.exit != nil && *st.exit != 0)
	s.emit(v1alpha1.Event{Type: v1alpha1.EventToolResult, Result: &v1alpha1.ToolResult{
		ID: st.call.ID, IsError: failed, Output: output, OutputCut: cut, ExitCode: st.exit,
	}})
	// The result has it all, and a task may make many calls.
	st.pieces, st.whole = ends{}, ""
	st.pending.Reset()
}

// unfinished tells, as the task ends, of the calls still pending and of the output of those not
// ended that waits to be told. s.mu is held.
func (s *session) unfinished() {
	for _, st := range s.order {
		if !st.told {
			s.tell(st)
		}
		if !st.ended {
			s.tellOutput(st)
		}
	}
}

// contentText is the text of a tool call's content, none of its diffs, links or terminals.
func contentText(raw json.RawMessage) string {
	var content []struct {
		Type    string       `json:"type"`
		Content contentBlock `json:"content"`
	}
	if json.Unmarshal(raw, &content) != nil {
		return ""
	}
	var text strings.Builder
	for _, c := range content {
		if c.Type == "content" && c.Content.Type == "text" {
			text.WriteString(c.Content.Text)
		}
	}

	return text.String()
}
