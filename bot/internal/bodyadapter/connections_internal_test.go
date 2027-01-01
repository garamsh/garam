package bodyadapter

import (
	"testing"

	bodyv1 "github.com/garamsh/adam/pkg/sdk/contract/adam/body/v1alpha1"
	corev1 "github.com/garamsh/adam/pkg/sdk/contract/adam/core/v1alpha1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAdapter_NamesTheConnectionsThatHaveNotJoined(t *testing.T) {
	spec, err := ReadSpec(`{"name":"b","plugins":[
		{"name":"brain","brain":{"settings":{}}},
		{"name":"computer","connection":{}},
		{"name":"tools-0","connection":{},"settings":{"url":"https://tools.example/tools/hub"}},
		{"name":"tools-1","connection":{},"settings":{"url":"https://tools.example/tools/docs"}}]}`)
	require.NoError(t, err)
	a := New(Config{Spec: spec})
	reachable := []*corev1.Device{{Reachable: true}}

	computer, tools := a.missing(&bodyv1.Status{})
	assert.True(t, computer)
	assert.Equal(t, []string{"hub", "docs"}, names(tools))

	// A connection may name its units below its own name, and "tools-1x" is not one of "tools-1".
	computer, tools = a.missing(&bodyv1.Status{Units: []*bodyv1.UnitState{
		{Unit: "computer.one", Registered: true, Devices: reachable},
		{Unit: "tools-0", Registered: true},
		{Unit: "tools-1x", Registered: true},
	}})
	assert.False(t, computer)
	assert.Equal(t, []string{"docs"}, names(tools))
}
