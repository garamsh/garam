package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestMayQuit_AHeldQuitShowsTheWindowThePageAsksIn(t *testing.T) {
	shown := 0
	show := func() { shown++ }

	assert.False(t, mayQuit(func() bool { return true }, show))
	assert.Equal(t, 1, shown)
	assert.True(t, mayQuit(func() bool { return false }, show))
	assert.Equal(t, 1, shown)
}
