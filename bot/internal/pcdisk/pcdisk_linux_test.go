package pcdisk_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/internal/pcdisk"
	"github.com/garamsh/garam/bot/internal/pctold"
	"github.com/garamsh/garam/bot/internal/pctold/pctoldtest"
)

func TestFree_IsWhatThePCTellsAndNothingItDoesNotName(t *testing.T) {
	file := filepath.Join(t.TempDir(), "pc-disk")
	t.Setenv(pcdisk.Variable, file)
	told := pcdisk.FromEnvironment()

	pctoldtest.Tell(t, file, `"free":0`, 20*time.Second)
	free, err := told.Free()
	require.NoError(t, err)
	assert.Zero(t, free)

	for name, members := range map[string]string{
		"none":             `"later":1`,
		"less than none":   `"free":-1`,
		"another's number": `"free":"4"`,
	} {
		pctoldtest.Tell(t, file, members, 20*time.Second)
		_, err := told.Free()
		require.ErrorIs(t, err, pctold.Err, name)
	}
}
