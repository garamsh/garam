package bottool

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestTools_EveryOneIsJudgedForAWokenTurn holds that a tool the hub
// serves a bot of the owner's is named in wokenTargets, so that adding
// one does not leave it unjudged.
func TestTools_EveryOneIsJudgedForAWokenTurn(t *testing.T) {
	for _, tool := range tools {
		if tool.Name == workTool.Name {
			continue
		}
		_, judged := wokenTargets[tool.Name]
		assert.True(t, judged, tool.Name)
	}
}
