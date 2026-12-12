package daemon

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

func TestHarnessLabel_IsTheOneTheHostSandboxReads(t *testing.T) {
	assert.Equal(t, hostworkspace.HarnessLabel, labelHarness)
}
