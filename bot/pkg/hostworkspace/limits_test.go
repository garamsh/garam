package hostworkspace

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

func TestPCLimits_TheNumbersOfEachSizeOfPC(t *testing.T) {
	for _, test := range []struct {
		pc       uint64
		all, bot uint64
		command  uint64
	}{
		{pc: 8 * gib, all: 4 * gib, bot: 4 * gib, command: 3 * gib},
		{pc: 16 * gib, all: 8 * gib, bot: 8 * gib, command: 3 * gib},
		{pc: 32 * gib, all: 16 * gib, bot: 8 * gib, command: 3 * gib},
		{pc: 64 * gib, all: 32 * gib, bot: 8 * gib, command: 3 * gib},
		{pc: 4 * gib, all: 2 * gib, bot: 2 * gib, command: 2 * gib},
	} {
		got := PCLimits(test.pc, 12)

		assert.Equal(t, Limits{
			All: test.all, Bot: Bound{Memory: test.bot, CPUs: 4},
			Conversation: gib, Command: Bound{Memory: test.command, CPUs: 2},
		}, got, "a PC of %d GiB", test.pc/gib)
	}
}

func TestPCLimits_NoneHasMoreCPUsThanThePC(t *testing.T) {
	got := PCLimits(32*gib, 1)

	assert.Equal(t, 1, got.Bot.CPUs)
	assert.Equal(t, 1, got.Command.CPUs)
}

func TestLimitsOf_WhatABotStatesLowersItsNumbersAndRaisesNone(t *testing.T) {
	pc := PCLimits(32*gib, 12)

	assert.Equal(t, pc, pc.Of(v1alpha1.Resources{}), "a Bot that states nothing")
	assert.Equal(t, pc, pc.Of(v1alpha1.Resources{CPU: 64, MemoryBytes: 64 * gib}), "a Bot that states more")

	got := pc.Of(v1alpha1.Resources{CPU: 1, MemoryBytes: gib / 2})

	assert.Equal(t, Limits{
		All: 16 * gib, Bot: Bound{Memory: gib / 2, CPUs: 1},
		Conversation: gib / 2, Command: Bound{Memory: gib / 2, CPUs: 1},
	}, got)
}
