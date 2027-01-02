package daemon

import (
	"testing"

	"github.com/stretchr/testify/assert"

	v1alpha1 "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
)

func TestMade_KeepsThatTheTaskReachedGitHub(t *testing.T) {
	assert.True(t, made("mira", v1alpha1.ToolCall{GitHubReached: true}).GitHubReached)
}
