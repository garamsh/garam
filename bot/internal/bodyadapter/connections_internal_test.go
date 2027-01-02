package bodyadapter

import (
	"testing"

	bodyv1 "github.com/garamsh/adam/sdk/go/contract/adam/body/v1beta1"
	corev1 "github.com/garamsh/adam/sdk/go/contract/adam/core/v1beta1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAdapter_NamesTheConnectionsThatHaveNotJoined(t *testing.T) {
	spec, err := ReadSpec(`{"name":"b","host":{"from":"desk"},"plugins":[
		{"name":"brain","remembers":true},
		{"name":"computer"},
		{"name":"desk"},
		{"name":"tools-0","settings":{"url":"https://tools.example/tools/hub"}},
		{"name":"tools-1","settings":{"url":"https://tools.example/tools/docs"}}]}`)
	require.NoError(t, err)
	a, err := New(Config{Spec: spec})
	require.NoError(t, err)
	reachable := []*corev1.Device{{Reachable: true}}

	computer, answers, tools := a.missing(&bodyv1.Status{})
	assert.True(t, computer)
	assert.True(t, answers)
	assert.Equal(t, []string{"hub", "docs"}, names(tools))

	// A connection may name its units below its own name, and "tools-1x" is not one of "tools-1".
	computer, answers, tools = a.missing(&bodyv1.Status{Units: []*bodyv1.UnitState{
		{Unit: "computer/one", Registered: true, Devices: reachable},
		{Unit: "desk", Registered: true},
		{Unit: "tools-0", Registered: true},
		{Unit: "tools-1x", Registered: true},
	}})
	assert.False(t, computer)
	assert.False(t, answers)
	assert.Equal(t, []string{"docs"}, names(tools))
}
