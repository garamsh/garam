package main

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/internal/pcdisk"
	"github.com/garamsh/garam/bot/internal/pctold/pctoldtest"
)

func TestDiskRefuses_BelowTheRoomThatThePCKeepsAndNeverWhereItRunsItsBotsItself(t *testing.T) {
	assert.Nil(t, diskRefuses(pcdisk.FromEnvironment()))
	file := filepath.Join(t.TempDir(), "pc-disk")
	t.Setenv(pcdisk.Variable, file)
	refuses := diskRefuses(pcdisk.FromEnvironment())
	require.NotNil(t, refuses)
	assert.Empty(t, refuses(), "a disk that is not told refuses none")

	pctoldtest.Tell(t, file, `"free":10737418239`, 20*time.Second)
	assert.Contains(t, refuses(), "low on room")

	pctoldtest.Tell(t, file, `"free":10737418240`, 20*time.Second)
	assert.Empty(t, refuses())
}
