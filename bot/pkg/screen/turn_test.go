package screen

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// What one turn read of a page is void for the next one that drives the target.
func TestRunning_AnotherTurnHasNoneOfTheRefs(t *testing.T) {
	r := newRunning(nil)
	require.NoError(t, r.drive(Turn{UID: "a", Task: "1"}))
	r.current, r.refs["tab"] = "tab", map[string]int64{"e1": 1}

	require.NoError(t, r.drive(Turn{UID: "a", Task: "1"}))
	assert.NotEmpty(t, r.refs, "control")
	require.NoError(t, r.drive(Turn{UID: "b", Task: "2"}))
	assert.Empty(t, r.refs)
	assert.Empty(t, r.current)
}
