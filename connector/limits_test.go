package connector_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/connector"
)

const limitsFile = `{"workspaceProvider": "mvmd"}`

func TestParseLimits_AnswersTheWorkspaceProvider(t *testing.T) {
	limits, err := connector.ParseLimits(strings.NewReader(limitsFile))

	require.NoError(t, err)
	assert.Equal(t, "mvmd", limits.WorkspaceProvider)
}

func TestParseLimits_Refuses(t *testing.T) {
	for name, content := range map[string]string{
		"not json":      `[`,
		"no provider":   `{}`,
		"two documents": limitsFile + limitsFile,
		"a plan table": `{"workspaceProvider": "mvmd", "defaultPlan": "free",
			"plans": {"free": {"concurrentBots": 1, "cpu": "1", "memory": "2Gi", "disk": "10Gi"}}}`,
	} {
		t.Run(name, func(t *testing.T) {
			_, err := connector.ParseLimits(strings.NewReader(content))

			assert.Error(t, err)
		})
	}
}
