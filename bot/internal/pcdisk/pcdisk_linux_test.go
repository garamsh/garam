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

func TestRead_IsWhatThePCTellsAndNothingItDoesNotName(t *testing.T) {
	file := filepath.Join(t.TempDir(), "pc-disk")
	t.Setenv(pcdisk.Variable, file)
	told := pcdisk.FromEnvironment()

	pctoldtest.Tell(t, file, `"free":0`, 20*time.Second)
	disk, err := told.Read()
	require.NoError(t, err)
	assert.Equal(t, pcdisk.Disk{}, disk)

	pctoldtest.Tell(t, file, `"free":4,"full":true`, 20*time.Second)
	disk, err = told.Read()
	require.NoError(t, err)
	assert.Equal(t, pcdisk.Disk{Free: 4, Full: true}, disk)

	for name, members := range map[string]string{
		"none":             `"later":1`,
		"less than none":   `"free":-1`,
		"another's number": `"free":"4"`,
	} {
		pctoldtest.Tell(t, file, members, 20*time.Second)
		_, err := told.Read()
		require.ErrorIs(t, err, pctold.Err, name)
	}
}
