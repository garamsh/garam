package message_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/message"
)

// unsandboxedNoor is a hub whose bot noor runs with no sandbox, with a
// task of mira's to send from.
func unsandboxedNoor(t *testing.T) (*hub, message.Message) {
	t.Helper()
	h, start := working(t)
	h.unsandboxed = map[string]bool{"noor": true}
	return h, start
}

func (h *hub) askersOf(t *testing.T, bot, ref string) []string {
	t.Helper()
	ids, err := h.AskersOf(t.Context(), bot, ref)
	require.NoError(t, err)
	return ids
}

// TestAskers_ABotWithNoSandboxIsWokenByNoneButThoseThatStartByThemselves
// holds ADR-0451 decisions 11 and 13: the list is empty at first, and one
// added asks its owner each time until they say otherwise.
func TestAskers_ABotWithNoSandboxIsWokenByNoneButThoseThatStartByThemselves(t *testing.T) {
	for name, one := range map[string]struct {
		asker *message.Asker
		woken bool
	}{
		"not on the list":  {nil, false},
		"asks each time":   {&message.Asker{Bot: "mira"}, false},
		"starts by itself": {&message.Asker{Bot: "mira", ByItself: true}, true},
	} {
		h, start := unsandboxedNoor(t)
		if one.asker != nil {
			require.NoError(t, h.SetAsker(t.Context(), "noor", *one.asker), name)
		}

		sent := h.mail(t, start, "one")
		h.deliver(t)

		assert.Equal(t, one.woken, len(h.wakes(t, "noor")) == 1, name)
		assert.Equal(t, one.woken, len(h.askersOf(t, "noor", sent.ID)) == 1, "%s: read out", name)
	}
}

// TestAskers_WhatWasSentBeforeItsSenderWasChosenIsNotStarted holds that
// choosing a bot starts nothing it sent before.
func TestAskers_WhatWasSentBeforeItsSenderWasChosenIsNotStarted(t *testing.T) {
	h, start := unsandboxedNoor(t)
	before := h.mail(t, start, "before")
	h.deliver(t)

	require.NoError(t, h.SetAsker(t.Context(), "noor", message.Asker{Bot: "mira", ByItself: true}))
	h.deliver(t)

	assert.Empty(t, h.wakes(t, "noor"))
	assert.Empty(t, h.askersOf(t, "noor", before.ID))
}

// TestAskers_ABotTakenOffTheListIsReadNoMore holds that a pending wake is
// taken back, and what was started is read out no more.
func TestAskers_ABotTakenOffTheListIsReadNoMore(t *testing.T) {
	h, start := unsandboxedNoor(t)
	require.NoError(t, h.SetAsker(t.Context(), "noor", message.Asker{Bot: "mira", ByItself: true}))
	sent := h.mail(t, start, "one")
	h.deliver(t)
	require.Len(t, h.wakes(t, "noor"), 1)

	require.NoError(t, h.RemoveAsker(t.Context(), "noor", "mira"))
	h.deliver(t)
	h.deliver(t)

	assert.Empty(t, h.wakes(t, "noor"), "taken back")
	assert.Empty(t, h.askersOf(t, "noor", sent.ID))
}

// TestAskers_AreAnotherOfTheOwnersBots holds what may be put on the list,
// and that a bot that is gone leaves it.
func TestAskers_AreAnotherOfTheOwnersBots(t *testing.T) {
	h, _ := working(t)
	for _, asker := range []string{"noor", "owner", "nobody"} {
		assert.Error(t, h.SetAsker(t.Context(), "noor", message.Asker{Bot: asker}), asker)
	}
	require.NoError(t, h.SetAsker(t.Context(), "noor", message.Asker{Bot: "mira"}))
	require.NoError(t, h.SetAsker(t.Context(), "noor", message.Asker{Bot: "mira", ByItself: true}))
	got, err := h.Askers(t.Context(), "noor")
	require.NoError(t, err)
	assert.Equal(t, []message.Asker{{Bot: "mira", ByItself: true}}, got)

	require.NoError(t, h.ForgetWakes(t.Context(), "mira"))

	got, err = h.Askers(t.Context(), "noor")
	require.NoError(t, err)
	assert.Empty(t, got)
}

// A bot made later by the name of one that is gone is read nothing that
// was started for that one.
func TestAskers_WhatWasStartedGoesWithItsBot(t *testing.T) {
	h, start := unsandboxedNoor(t)
	require.NoError(t, h.SetAsker(t.Context(), "noor", message.Asker{Bot: "mira", ByItself: true}))
	sent := h.mail(t, start, "one")
	h.deliver(t)
	require.Len(t, h.askersOf(t, "noor", sent.ID), 1)

	require.NoError(t, h.ForgetWakes(t.Context(), "noor"))
	require.NoError(t, h.SetAsker(t.Context(), "noor", message.Asker{Bot: "mira"}))

	assert.Empty(t, h.askersOf(t, "noor", sent.ID))
}
