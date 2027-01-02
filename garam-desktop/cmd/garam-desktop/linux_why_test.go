package main

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/garam-desktop/internal/app"
)

func TestWhyNoWindows_RunsBotsOnlyWhereTheAppCanHoldALinux(t *testing.T) {
	assert.Equal(t, app.NoBots(""), whyNoWindows("amd64", 16<<30, true))
	assert.Equal(t, app.NoBotsNotYet, whyNoWindows("amd64", 16<<30, false))
	assert.Equal(t, app.NoBotsChip, whyNoWindows("arm64", 16<<30, true))
	assert.Equal(t, app.NoBotsMemory, whyNoWindows("amd64", 4<<30, true))
}
