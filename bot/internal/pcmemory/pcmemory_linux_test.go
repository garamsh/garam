package pcmemory_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/internal/pcmemory"
	"github.com/garamsh/garam/bot/internal/pctold"
	"github.com/garamsh/garam/bot/internal/pctold/pctoldtest"
)

func TestNow_IsWhatThePCTellsAndNothingThatIsNoMemory(t *testing.T) {
	file := filepath.Join(t.TempDir(), "pc-memory")
	t.Setenv(pcmemory.Variable, file)
	told := pcmemory.FromEnvironment()

	pctoldtest.Tell(t, file, `"total":16,"available":4`, 20*time.Second)
	m, err := told.Now()
	require.NoError(t, err)
	assert.Equal(t, pcmemory.Memory{Total: 16, Available: 4}, m)

	for name, members := range map[string]string{
		"none":             `"later":1`,
		"more than all":    `"total":16,"available":17`,
		"less than none":   `"total":16,"available":-1`,
		"another's number": `"total":"16","available":4`,
	} {
		pctoldtest.Tell(t, file, members, 20*time.Second)
		_, err := told.Now()
		require.ErrorIs(t, err, pctold.Err, name)
	}
}
