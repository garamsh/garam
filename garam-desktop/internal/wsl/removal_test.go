package wsl_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/wsl"
)

func TestDistributions_RemoveAllTakesWhatGaramMadeAndNoOtherOfItsName(t *testing.T) {
	f := newFake()
	d := distributions(t, f)
	made, err := d.Import(t.Context(), snapshot, system(t, "./a"))
	require.NoError(t, err)
	named := strings.Replace(made, snapshot, "20200101T000000Z", 1)
	require.NotEqual(t, made, named)
	f.distributions[named] = map[string]file{}
	f.distributions["Ubuntu"] = map[string]file{}

	left, err := d.RemoveAll(t.Context())

	require.NoError(t, err)
	assert.Equal(t, []string{named}, left)
	assert.NotContains(t, f.distributions, made)
	assert.Contains(t, f.distributions, named)
	assert.Contains(t, f.distributions, "Ubuntu")
}

func TestDistributions_RemoveAllKeepsAndFailsOnOneWhoseMarkCannotBeRead(t *testing.T) {
	f := newFake()
	d := distributions(t, f)
	made, err := d.Import(t.Context(), snapshot, system(t, "./a"))
	require.NoError(t, err)
	f.broken = made

	left, err := d.RemoveAll(t.Context())

	require.Error(t, err)
	assert.Empty(t, left)
	assert.Contains(t, f.distributions, made)
}

func TestDistributions_RemoveAllGoesOnFailingWhereADiskWasLeft(t *testing.T) {
	f := newFake()
	d := distributions(t, f)
	_, err := d.Import(t.Context(), snapshot, system(t, "./a"))
	require.NoError(t, err)
	f.keeps = true

	_, err = d.RemoveAll(t.Context())
	require.ErrorIs(t, err, wsl.ErrDiskLeft)
	_, err = d.RemoveAll(t.Context())
	require.ErrorIs(t, err, wsl.ErrDiskLeft, "a removal that is tried again")
}
