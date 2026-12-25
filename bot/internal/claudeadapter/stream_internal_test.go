package claudeadapter

import (
	"bytes"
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

	readStream(strings.NewReader(stream), slog.New(slog.DiscardHandler), false, func(e v1alpha1.Event) { got = append(got, e) })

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

const (
	answerLine = `{"type":"assistant","message":{"content":[{"type":"text","text":"the answer"}]}}`
	resultLine = `{"type":"result","subtype":"success","is_error":false,"result":"the answer"}`
)

// read reads the stream and returns the texts said, how it ended and what was logged.
func read(r io.Reader) (said []string, end outcome, logged string) {
	var log bytes.Buffer
	end = readStream(r, slog.New(slog.NewTextHandler(&log, nil)), false, func(e v1alpha1.Event) { said = append(said, e.Text) })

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
