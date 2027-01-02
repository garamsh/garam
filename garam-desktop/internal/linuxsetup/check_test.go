//go:build unix

package linuxsetup

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/wsl"
)

func TestSetUp_BringsNothingToAWindowsPCThatWSLStandsInTheWayOf(t *testing.T) {
	for found, reason := range map[wsl.Finding]Reason{
		wsl.VirtualizationOff: VirtualizationOff,
		wsl.Forbidden:         Forbidden,
		wsl.Missing:           WSLMissing,
		wsl.Old:               WSLOld,
		wsl.Restart:           Restart,
		wsl.FullDisk:          Space,
		wsl.Other:             WSLFailed,
		"of-a-newer-app":      WSLFailed,
	} {
		s, p := setupOf(t)
		s.Check = func(context.Context) error { return Checked(wsl.State{Finding: found}) }

		s.SetUp(t.Context())
		over(t, s)

		assert.Equal(t, Status{State: Failed, Reason: reason}, s.Status(t.Context()), found)
		assert.False(t, p.There(), found)
	}
	require.NoError(t, Checked(wsl.State{Finding: wsl.Ready}))
}
