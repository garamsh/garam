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
		big      uint64
		reserve  uint64
	}{
		{pc: 8 * gib, all: 4 * gib, bot: 4 * gib, command: 3 * gib, big: 4 * gib, reserve: gib},
		{pc: 16 * gib, all: 8 * gib, bot: 8 * gib, command: 3 * gib, big: 8 * gib, reserve: 2 * gib},
		{pc: 32 * gib, all: 16 * gib, bot: 8 * gib, command: 3 * gib, big: 8 * gib, reserve: 4 * gib},
		{pc: 64 * gib, all: 32 * gib, bot: 8 * gib, command: 3 * gib, big: 8 * gib, reserve: 4 * gib},
		{pc: 4 * gib, all: 2 * gib, bot: 2 * gib, command: 2 * gib, big: 2 * gib, reserve: gib / 2},
	} {
		got := PCLimits(test.pc, 12)

		assert.Equal(t, Limits{
			All: test.all, Bot: Bound{Memory: test.bot, CPUs: 4},
			Conversation: gib, Command: Bound{Memory: test.command, CPUs: 2},
			Big: Bound{Memory: test.big, CPUs: 4}, Reserve: test.reserve,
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

	got := pc.Of(v1alpha1.Resources{CPU: 1, MemoryBytes: 2 * gib})

	assert.Equal(t, Limits{
		All: 16 * gib, Bot: Bound{Memory: 2 * gib, CPUs: 1},
		Conversation: gib, Command: Bound{Memory: 2 * gib, CPUs: 1},
		Big: Bound{Memory: 2 * gib, CPUs: 1}, Reserve: 4 * gib,
	}, got)
}

func TestLimitsOf_WhatABotStatesBringsItNoLowerThanTheLeast(t *testing.T) {
	got := PCLimits(32*gib, 12).Of(v1alpha1.Resources{MemoryBytes: 64 << 20})

	assert.Equal(t, gib, got.Bot.Memory)
	assert.Equal(t, gib, got.Conversation)
	assert.Equal(t, gib, got.Command.Memory)

	small := PCLimits(gib, 2).Of(v1alpha1.Resources{MemoryBytes: 64 << 20})

	assert.Equal(t, gib/2, small.Bot.Memory, "a PC whose limit of all Bots is less than the least")
}

// A person waits for the Bot that a worker works for, and not for the worker.
func TestBoundOf_GivesAWorkerLessOfTheCPUsThanABot(t *testing.T) {
	limits := PCLimits(32<<30, 12)

	assert.Equal(t, limits.Bot, boundOf(limits, v1alpha1.Spec{}), "the usual weight, 100")
	worker := boundOf(limits, v1alpha1.Spec{Labels: map[string]string{LabelWorker: "true"}})
	assert.Equal(t, Bound{Memory: limits.Bot.Memory, CPUs: limits.Bot.CPUs, Weight: 50}, worker)
}
