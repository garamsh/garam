package secretservice

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestGate_ARefusalIsNotAskedAgainUntilThePersonDoes(t *testing.T) {
	locked := errors.New("locked")
	var g gate
	asked := 0
	refuse := func() error { asked++; return locked }

	assert.ErrorIs(t, g.pass(locked, refuse), locked)
	assert.ErrorIs(t, g.pass(locked, refuse), locked)
	assert.Equal(t, 1, asked)
	assert.True(t, g.refused())

	g.open()

	assert.NoError(t, g.pass(locked, func() error { asked++; return nil }))
	assert.Equal(t, 2, asked)
	assert.False(t, g.refused())
}

func TestGate_AnotherFailureLeavesItOpen(t *testing.T) {
	var g gate
	failed := errors.New("failed")

	assert.ErrorIs(t, g.pass(errors.New("locked"), func() error { return failed }), failed)
	assert.False(t, g.refused())
}
