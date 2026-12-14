package naruworkspace

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/mvmd/lib/machineapi"
)

// TestProcessOf_WordsHowASessionEnded holds what a caller restarting the runtime reads: a running
// session, an exit code as the command gave it, and a signal as 128 plus its number, as a shell does.
func TestProcessOf_WordsHowASessionEnded(t *testing.T) {
	assert.Equal(t, Process{Running: true}, processOf(machineapi.ExecSession{State: machineapi.ExecRunning}))
	assert.Equal(t, Process{ExitCode: 3}, processOf(machineapi.ExecSession{State: machineapi.ExecExited, ExitCode: 3}))
	assert.Equal(t, Process{ExitCode: 137, Reason: "killed"},
		processOf(machineapi.ExecSession{State: machineapi.ExecExited, Signal: 9, Reason: "killed"}))
}
