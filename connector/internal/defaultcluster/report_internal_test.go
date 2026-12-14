package defaultcluster

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/connector/internal/declaration"
	"github.com/garamsh/garam/connector/internal/report"
)

func TestCompose_ReportsTheReasonOfARefusalPastThePlansCap(t *testing.T) {
	encoded, err := compose("1.0.0", time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC),
		map[string]declaration.Outcome{
			"past": {Generation: 1, Result: declaration.Refused, Message: "the plan admits 1",
				Reason: declaration.ReasonConcurrentBotCap},
			"pool": {Generation: 1, Result: declaration.Refused, Message: "a pod does not run a user's code"},
		}, Observation{})
	require.NoError(t, err)

	var got report.Report
	require.NoError(t, json.Unmarshal(encoded, &got))
	require.Len(t, got.Declarations, 2)
	assert.Equal(t, "concurrentBotCap", got.Declarations[0].Reason, "garam acts on it (DECL-12, release 0.7.0)")
	assert.Empty(t, got.Declarations[1].Reason, "a refusal garam does not act on carries none")
}
