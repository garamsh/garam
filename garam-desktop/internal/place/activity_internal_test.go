package place

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
)

func TestActivityOf_CopiesTheItemsReadingAStateItDoesNotKnowAsUnknown(t *testing.T) {
	at := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
	got := activityOf(&v1alpha1.Activity{Items: []v1alpha1.WorkItem{
		{ID: "i-2", Summary: "Subagent Explore", State: v1alpha1.ItemRunning, StartedAt: at, Steps: []string{"Grep"}},
		{ID: "i-1", Summary: "Subagent Plan", State: "paused", StartedAt: at},
		{ID: "i-0", Summary: "Subagent Plan", State: v1alpha1.OutcomeFailed, StartedAt: at, EndedAt: &at},
	}})

	assert.Equal(t, []string{v1alpha1.ItemRunning, "unknown", v1alpha1.OutcomeFailed},
		[]string{got.Items[0].State, got.Items[1].State, got.Items[2].State})
	assert.Equal(t, []string{"Grep"}, got.Items[0].Steps)
	// Control: what the daemon reports of the rest is kept as it is.
	assert.Equal(t, "Subagent Plan", got.Items[2].Summary)
	assert.Equal(t, &at, got.Items[2].EndedAt)
}
