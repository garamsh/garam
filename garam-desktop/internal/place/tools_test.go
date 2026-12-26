package place_test

import (
	"encoding/json"
	"testing"
	"time"

	v1alpha1 "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/api/daemon/v1alpha1/reference"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// serveTools is serveOwned with the Bot mira declaring the garam-mode
// entry hub.
func serveTools(t *testing.T) *reference.Server {
	t.Helper()
	daemon := serveOwned(t)
	require.NoError(t, daemon.AddFile([]byte(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot",`+
		`"metadata":{"name":"mira","namespace":"default"},"spec":{"persona":{"role":"Lead"},`+
		`"agent":{"harness":"claude-code"},"permissions":{"tools":[{"name":"hub"}]}}}`)))
	return daemon
}

var echo = v1alpha1.ToolList{Tools: []v1alpha1.Tool{{Name: "echo", InputSchema: json.RawMessage(`{"type":"object"}`)}}}

func TestTools_AreThePlaceOwnersAlone(t *testing.T) {
	daemon := serve(t)
	addBot(t, daemon, "mira", "Lead")

	err := place.New(nil).PutTools(t.Context(), "mira", "hub", echo)

	assert.ErrorIs(t, err, place.ErrNotAdmitted)
}

func TestTools_AHandoverEndsThePollThatWaits(t *testing.T) {
	serveTools(t)
	client := place.New(nil)
	ended := make(chan time.Duration, 1)
	go func() {
		began := time.Now()
		_, err := client.ToolCalls(t.Context(), 20*time.Second)
		assert.NoError(t, err)
		ended <- time.Since(began)
	}()
	require.EventuallyWithT(t, func(c *assert.CollectT) {
		assert.NoError(c, client.HandOverToolCalls(t.Context()))
		assert.NotEmpty(c, ended)
	}, 10*time.Second, 50*time.Millisecond)
	assert.Less(t, <-ended, 15*time.Second)
}

func TestTools_CarryACallAndItsAnswer(t *testing.T) {
	daemon := serveTools(t)
	client := place.New(nil)
	require.ErrorIs(t, client.PutTools(t.Context(), "mira", "nope", echo), place.ErrToolNotDeclared)
	require.NoError(t, client.PutTools(t.Context(), "mira", "hub", echo))
	calls, err := client.ToolCalls(t.Context(), 0)
	require.NoError(t, err)
	assert.Empty(t, calls)
	require.NoError(t, daemon.StartMessageTask("mira", "work", "m1"))

	result := make(chan reference.ToolResult, 1)
	go func() {
		r, err := daemon.CallTool(t.Context(), "mira", "hub", "echo", json.RawMessage(`{"say":"hi"}`))
		assert.NoError(t, err)
		result <- r
	}()
	calls, err = client.ToolCalls(t.Context(), 5*time.Second)
	require.NoError(t, err)
	require.Len(t, calls, 1)
	assert.Equal(t, "mira", calls[0].Bot)
	assert.Equal(t, "m1", calls[0].Task)
	assert.JSONEq(t, `{"say":"hi"}`, string(calls[0].Arguments))
	answer := v1alpha1.ToolAnswer{Content: []json.RawMessage{json.RawMessage(`{"type":"text","text":"hi"}`)}}
	require.NoError(t, client.AnswerToolCall(t.Context(), calls[0].ID, answer))

	got := <-result
	require.NotNil(t, got.Result)
	assert.Equal(t, answer.Content, got.Result.Content)
	assert.ErrorIs(t, client.AnswerToolCall(t.Context(), calls[0].ID, answer), place.ErrNotFound,
		"a call is answered once")
}
