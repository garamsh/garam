package claudeadapter

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
)

func TestReadStream_NamesASubagentAndTheEventsOfItsRun(t *testing.T) {
	stream := strings.Join([]string{
		`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"toolu_1","name":"Task","input":{"description":"Look","prompt":"secret words","subagent_type":"Explore"}}]}}`,
		`{"type":"assistant","parent_tool_use_id":"toolu_1","message":{"content":[{"type":"tool_use","id":"toolu_2","name":"Grep","input":{}}]}}`,
		`{"type":"user","parent_tool_use_id":"toolu_1","message":{"content":[{"type":"tool_result","tool_use_id":"toolu_2"}]}}`,
		`{"type":"assistant","parent_tool_use_id":"toolu_1","message":{"content":[{"type":"text","text":"found it"}]}}`,
		`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"toolu_1"}]}}`,
		`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"toolu_3","name":"Agent","input":{"prompt":"more"}}]}}`,
		`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"toolu_4","name":"mcp__garam__Task","input":{}}]}}`,
	}, "\n")
	var got []v1alpha1.Event

	readStream(strings.NewReader(stream), slog.New(slog.DiscardHandler), false, func(e v1alpha1.Event) { got = append(got, e) }, nil)

	require.Len(t, got, 7)
	assert.Equal(t, "Explore", got[0].Call.Agent)
	assert.Empty(t, got[0].Parent)
	assert.NotContains(t, got[0].Call.Agent, "secret")
	for _, e := range got[1:4] {
		assert.Equal(t, "toolu_1", e.Parent, e.Type)
	}
	assert.Empty(t, got[1].Call.Agent)
	assert.Empty(t, got[4].Parent)
	assert.Equal(t, "general-purpose", got[5].Call.Agent, "a call that names no kind runs the default")
	// Control: a tool of an MCP server that happens to be called Task starts no subagent.
	assert.Empty(t, got[6].Call.Agent)
	// STEP-1: a tool server's call says so, and a tool of Claude Code's own does not.
	assert.True(t, got[6].Call.Server)
	assert.Equal(t, v1alpha1.ToolKindOther, got[6].Call.Kind)
	assert.False(t, got[1].Call.Server)
}

// The lines Claude Code 2.1.329 and 2.1.354 wrote for a subagent they ran in the background.
func background(status string) []string {
	return []string{
		`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"toolu_1","name":"Agent","input":{"description":"Look at logs","prompt":"look","subagent_type":"general-purpose"}}]}}`,
		`{"type":"system","subtype":"task_started","tool_use_id":"toolu_1","is_backgrounded":true}`,
		`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"toolu_1","content":"Async agent launched successfully"}]}}`,
		`{"type":"assistant","parent_tool_use_id":"toolu_1","message":{"content":[{"type":"text","text":"found it"}]}}`,
		`{"type":"system","subtype":"task_notification","tool_use_id":"toolu_1","status":"` + status + `"}`,
	}
}

func events(lines []string) (got []v1alpha1.Event) {
	readStream(strings.NewReader(strings.Join(lines, "\n")), slog.New(slog.DiscardHandler), false, func(e v1alpha1.Event) { got = append(got, e) }, nil)

	return got
}

func TestReadStream_EndsABackgroundedSubagentAtItsNotification(t *testing.T) {
	for status, failed := range map[string]bool{"completed": false, "failed": true, "stopped": true} {
		t.Run(status, func(t *testing.T) {
			got := events(background(status))

			require.Len(t, got, 3)
			assert.Equal(t, v1alpha1.EventMessage, got[1].Type, "the subagent's own event comes before its end")
			require.Equal(t, v1alpha1.EventToolResult, got[2].Type)
			assert.Equal(t, v1alpha1.ToolResult{ID: "toolu_1", IsError: failed}, *got[2].Result)
		})
	}
}

func TestReadStream_EndsASubagentInTheForegroundAtItsResult(t *testing.T) {
	lines := background("completed")
	for name, started := range map[string]string{
		"no task_started":  "",
		"not backgrounded": `{"type":"system","subtype":"task_started","tool_use_id":"toolu_1","is_backgrounded":false}`,
	} {
		t.Run(name, func(t *testing.T) {
			got := events([]string{lines[0], started, lines[2]})

			require.Len(t, got, 2)
			assert.Equal(t, v1alpha1.EventToolResult, got[1].Type)
		})
	}
}

func TestReadStream_HoldsNoResultOfABackgroundShellCommand(t *testing.T) {
	got := events([]string{
		`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"toolu_1","name":"Bash","input":{"command":"sleep 9","run_in_background":true}}]}}`,
		`{"type":"system","subtype":"task_started","tool_use_id":"toolu_1","is_backgrounded":true}`,
		`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"toolu_1"}]}}`,
		`{"type":"system","subtype":"task_notification","tool_use_id":"toolu_1","status":"completed"}`,
	})

	require.Len(t, got, 2)
	assert.Equal(t, v1alpha1.EventToolResult, got[1].Type)
}

const (
	answerLine = `{"type":"assistant","message":{"content":[{"type":"text","text":"the answer"}]}}`
	resultLine = `{"type":"result","subtype":"success","is_error":false,"result":"the answer"}`
)

// read reads the stream and returns the texts said, how it ended and what was logged.
func read(r io.Reader) (said []string, end outcome, logged string) {
	var log bytes.Buffer
	end = readStream(r, slog.New(slog.NewTextHandler(&log, nil)), false, func(e v1alpha1.Event) { said = append(said, e.Text) }, nil)

	return said, end, log.String()
}

func TestReadStream_ReadsOnPastALineItCannotReadAndLogsItWithoutItsWords(t *testing.T) {
	cases := map[string]string{
		"not JSON":                           `private words`,
		"JSON cut short":                     `{"type":"assistant","message":{"content":[{"type":"text","text":"private words`,
		"a message of another shape":         `{"type":"assistant","message":"private words"}`,
		"content of another shape":           `{"type":"assistant","message":{"content":{"text":"private words"}}}`,
		"a number where a word belongs":      `{"type":"assistant","message":{"content":[{"type":"text","text":4111111111111111}]}}`,
		"a result of another shape":          `{"type":"result","subtype":"success","result":{"text":"private words"}}`,
		"a value that is no object":          `4111111111111111`,
		"JSON followed by words on its line": `{"type":"system"} private words`,
	}
	for name, line := range cases {
		t.Run(name, func(t *testing.T) {
			said, end, logged := read(strings.NewReader(line + "\n" + answerLine + "\n" + resultLine + "\n"))

			assert.Equal(t, []string{"the answer"}, said)
			assert.Equal(t, outcome{Seen: true, Outcome: v1alpha1.OutcomeCompleted, Answered: end.Answered}, end)
			assert.Equal(t, 1, strings.Count(logged, "level=WARN"), logged)
			assert.Contains(t, logged, "bytes=")
			assert.Contains(t, logged, "error=")
			assert.NotContains(t, logged, "private")
			assert.NotContains(t, logged, "4111")
		})
	}
}

func TestReadStream_SaysTheResultsTextWhereTheLineThatHeldItCannotBeRead(t *testing.T) {
	said, end, _ := read(strings.NewReader(answerLine[:40] + "\n" + resultLine))

	assert.Equal(t, []string{"the answer"}, said)
	assert.Equal(t, v1alpha1.OutcomeCompleted, end.Outcome)
}

func TestReadStream_LogsNothingOfALineOfATypeItDoesNotRead(t *testing.T) {
	said, end, logged := read(strings.NewReader(
		`{"type":"system","subtype":"notice","message":"a word","result":{}}` + "\n" +
			`{"type":"user","message":{"content":"a prompt replayed"}}` + "\n\n" + answerLine + "\n" + resultLine))

	assert.Equal(t, []string{"the answer"}, said)
	assert.True(t, end.Seen)
	assert.Empty(t, logged)
}

func TestReadStream_EndsUnseenWhereTheResultCannotBeRead(t *testing.T) {
	_, end, logged := read(strings.NewReader(answerLine + "\n" + resultLine[:30]))

	assert.False(t, end.Seen)
	assert.Contains(t, logged, "level=WARN")
}

func TestReadStream_LogsOutputThatBreaksOff(t *testing.T) {
	said, end, logged := read(io.MultiReader(strings.NewReader(answerLine+"\n"), iotest.ErrReader(errors.New("the pipe broke"))))

	assert.Equal(t, []string{"the answer"}, said)
	assert.False(t, end.Seen)
	assert.Contains(t, logged, "the pipe broke")
}

// TestReadStream_SaysWhatACallOfTheHarnessesOwnToolDoes holds STEP-1's kind, label and subject for
// Claude Code, read off the tool's name.
func TestReadStream_SaysWhatACallOfTheHarnessesOwnToolDoes(t *testing.T) {
	for _, c := range []struct {
		name, input    string
		kind           v1alpha1.ToolKind
		label, subject string
	}{
		{"Read", `{"file_path":"/w/a.go"}`, v1alpha1.ToolKindRead, "", "/w/a.go"},
		{"Edit", `{"file_path":"/w/a.go","old_string":"a","new_string":"b"}`, v1alpha1.ToolKindEdit, "", "/w/a.go"},
		{"MultiEdit", `{"file_path":"/w/a.go"}`, v1alpha1.ToolKindEdit, "", "/w/a.go"},
		{"NotebookEdit", `{"notebook_path":"/w/a.ipynb"}`, v1alpha1.ToolKindEdit, "", "/w/a.ipynb"},
		{"Write", `{"file_path":"/w/b.go","content":"words"}`, v1alpha1.ToolKindCreate, "", "/w/b.go"},
		{"Glob", `{"pattern":"**/*.go"}`, v1alpha1.ToolKindSearch, "", "**/*.go"},
		{"Grep", `{"pattern":"TODO","path":"/w"}`, v1alpha1.ToolKindSearch, "", "TODO"},
		{"Bash", `{"command":"go test ./...","description":"Run the tests"}`, v1alpha1.ToolKindCommand, "Run the tests", "go test ./..."},
		{"WebFetch", `{"url":"https://example.com","prompt":"words"}`, v1alpha1.ToolKindFetch, "", "https://example.com"},
		{"WebSearch", `{"query":"a question"}`, v1alpha1.ToolKindWebSearch, "", "a question"},
		{"Task", `{"description":"Look around","prompt":"words"}`, v1alpha1.ToolKindSubagent, "Look around", ""},
		{"Agent", `{"description":"Look around"}`, v1alpha1.ToolKindSubagent, "Look around", ""},
		{"Skill", `{"skill":"review"}`, v1alpha1.ToolKindSkill, "", "review"},
		{"TodoWrite", `{"description":"words","command":"words"}`, v1alpha1.ToolKindOther, "", ""},
		{"Read", `"not an object"`, v1alpha1.ToolKindRead, "", ""},
		{"mcp__garam__Read", `{"file_path":"/w/a.go"}`, v1alpha1.ToolKindOther, "", ""},
	} {
		t.Run(c.name+" "+c.input, func(t *testing.T) {
			e, ok := block{Type: "tool_use", ID: "toolu_1", Name: c.name, Input: json.RawMessage(c.input)}.event("assistant")

			require.True(t, ok)
			assert.Equal(t, c.kind, e.Call.Kind)
			assert.Equal(t, c.label, e.Call.Label)
			assert.Equal(t, c.subject, e.Call.Subject)
			assert.Equal(t, strings.HasPrefix(c.name, "mcp__"), e.Call.Server)
		})
	}
}

// TestReadStream_CarriesTheWordsACallAnswered holds STEP-1's output: the text of a result's content,
// in either shape the harness gives it, and nothing of its other blocks.
func TestReadStream_CarriesTheWordsACallAnswered(t *testing.T) {
	for _, c := range []struct{ content, output string }{
		{`"one\ntwo"`, "one\ntwo"},
		{`[{"type":"text","text":"one"},{"type":"image","source":{"data":"aaaa"}},{"type":"text","text":"two"}]`, "one\ntwo"},
		{`{"unknown":"shape"}`, ""},
		{`null`, ""},
	} {
		t.Run(c.content, func(t *testing.T) {
			var got []v1alpha1.Event
			line := `{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"toolu_1","content":` + c.content + `}]}}`

			readStream(strings.NewReader(line), slog.New(slog.DiscardHandler), false, func(e v1alpha1.Event) { got = append(got, e) }, nil)

			require.Len(t, got, 1)
			assert.Equal(t, &v1alpha1.ToolResult{ID: "toolu_1", Output: c.output}, got[0].Result)
		})
	}
}

func TestReadStream_SaysWhenTheHarnessHasAnsweredAndKeepsTheLastTurnsSuggestion(t *testing.T) {
	const (
		turn       = `{"type":"system","subtype":"init"}`
		said       = `{"type":"assistant","message":{"content":[{"type":"text","text":"ok"}]}}`
		result     = `{"type":"result","subtype":"success","result":"ok"}`
		suggest    = `{"type":"prompt_suggestion","suggestion":"run the tests"}`
		started    = `{"type":"system","subtype":"task_started","task_id":"b1","is_backgrounded":true}`
		unsaid     = `{"type":"system","subtype":"task_started","task_id":"b1"}`
		foreground = `{"type":"system","subtype":"task_started","task_id":"b1","is_backgrounded":false}`
		ended      = `{"type":"system","subtype":"task_notification","task_id":"b1","status":"completed"}`
		listed     = `{"type":"system","subtype":"background_tasks_changed","tasks":[{"task_id":"b1"}]}`
		none       = `{"type":"system","subtype":"background_tasks_changed","tasks":[]}`
	)
	for name, c := range map[string]struct {
		lines      []string
		told       []bool
		suggestion string
	}{
		"one turn":                           {lines: []string{turn, said, result, suggest}, told: []bool{true}, suggestion: "run the tests"},
		"a turn after it":                    {lines: []string{said, result, suggest, turn, said, result}, told: []bool{true, false, true}},
		"a result after it":                  {lines: []string{result, suggest, result}, told: []bool{true}},
		"a task started and not ended":       {lines: []string{started, said, result, suggest}, suggestion: "run the tests"},
		"a task that does not say where":     {lines: []string{unsaid, result}},
		"a task in the foreground":           {lines: []string{foreground, result}, told: []bool{true}},
		"a task listed alone":                {lines: []string{listed, result}},
		"a task listed and then not":         {lines: []string{listed, result, none}, told: []bool{true}},
		"one signal of two says it is open":  {lines: []string{listed, started, result, none}},
		"a task ended, and its turn to come": {lines: []string{started, result, ended}},
		"a task ended and answered":          {lines: []string{started, result, ended, turn, said, result, suggest}, told: []bool{true}, suggestion: "run the tests"},
		"a task's end after the answer":      {lines: []string{result, ended}, told: []bool{true, false}},
	} {
		var told []bool
		end := readStream(strings.NewReader(strings.Join(c.lines, "\n")), slog.New(slog.DiscardHandler), false, func(v1alpha1.Event) {}, func(quiet bool) { told = append(told, quiet) })

		assert.Equal(t, c.told, told, name)
		assert.Equal(t, c.suggestion, end.Suggestion, name)
	}
}

// The lines are what Claude Code 2.1.358 wrote of each answer of a model API.
func TestReadStream_NamesWhatTheModelAPIRefusedATurnFor_EVT4(t *testing.T) {
	const answered = `{"type":"assistant","message":{"model":"claude","content":[{"type":"text","text":"I looked."}]}}`
	notice := func(kind, status, text string) string {
		return `{"type":"assistant","error":"` + kind + `","api_error_status":` + status + `,"message":{"model":"<synthetic>","content":[{"type":"text","text":"` + text + `"}]}}`
	}
	result := func(status, text string) string {
		return `{"type":"result","subtype":"success","is_error":true,"api_error_status":` + status + `,"result":"` + text + `"}`
	}
	for name, c := range map[string]struct {
		lines []string
		cause v1alpha1.Cause
	}{
		"a spent credit":                 {[]string{notice("billing_error", "400", "Credit balance is too low"), result("400", "Credit balance is too low")}, v1alpha1.CauseBalanceEmpty},
		"a spent credit by its status":   {[]string{notice("unknown", "402", "API Error: 402 x"), result("402", "API Error: 402 x")}, v1alpha1.CauseBalanceEmpty},
		"a refused key":                  {[]string{notice("authentication_failed", "401", "Invalid API key"), result("401", "Invalid API key")}, v1alpha1.CauseCredentialRefused},
		"a limit":                        {[]string{notice("rate_limit", "429", "API Error: Request rejected (429)"), result("429", "API Error: Request rejected (429)")}, v1alpha1.CauseUsageLimit},
		"a limit by its status":          {[]string{result("429", "API Error: Request rejected (429)")}, v1alpha1.CauseUsageLimit},
		"a key that may not do this":     {[]string{notice("authentication_failed", "403", "API Error: 403 nope"), result("403", "API Error: 403 nope")}, ""},
		"a request of a form not taken":  {[]string{notice("unknown", "400", "API Error: 400 bad"), result("400", "API Error: 400 bad")}, ""},
		"the words of a spent credit":    {[]string{result("400", "Credit balance is too low")}, ""},
		"a provider that is overloaded":  {[]string{notice("server_error", "529", "Overloaded"), result("529", "Overloaded")}, ""},
		"a refusal the turn outlived":    {[]string{notice("rate_limit", "429", "x"), answered, `{"type":"result","subtype":"error_max_turns","is_error":true}`}, ""},
		"a refusal of a subagent's turn": {[]string{`{"type":"assistant","error":"rate_limit","parent_tool_use_id":"toolu_1","message":{"model":"<synthetic>","content":[]}}`, `{"type":"result","subtype":"error_max_turns","is_error":true}`}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			end := readStream(strings.NewReader(strings.Join(c.lines, "\n")), slog.New(slog.DiscardHandler), false, func(v1alpha1.Event) {}, nil)

			assert.Equal(t, v1alpha1.OutcomeFailed, end.Outcome)
			assert.Equal(t, c.cause, end.Cause)
		})
	}
}

func TestReadStream_MarksTheHarnesssOwnWords_EVT5(t *testing.T) {
	var got []v1alpha1.Event
	readStream(strings.NewReader(`{"type":"assistant","message":{"model":"claude","content":[{"type":"text","text":"I looked."}]}}
{"type":"assistant","message":{"model":"<synthetic>","content":[{"type":"text","text":"Credit balance is too low"}]}}`),
		slog.New(slog.DiscardHandler), false, func(e v1alpha1.Event) { got = append(got, e) }, nil)

	assert.Equal(t, []v1alpha1.Event{
		{Type: v1alpha1.EventMessage, Text: "I looked."},
		{Type: v1alpha1.EventMessage, Text: "Credit balance is too low", Notice: true},
	}, got)
}
