package claudeadapter

import (
	"strings"
	"testing"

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

	readStream(strings.NewReader(stream), func(e v1alpha1.Event) { got = append(got, e) })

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
}
