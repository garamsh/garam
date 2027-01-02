package message_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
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

// TestAskers_ABotTakenOffTheListIsReadNoMore holds that what was started
// is read out no more.
func TestAskers_ABotTakenOffTheListIsReadNoMore(t *testing.T) {
	h, start := unsandboxedNoor(t)
	require.NoError(t, h.SetAsker(t.Context(), "noor", message.Asker{Bot: "mira", ByItself: true}))
	sent := h.mail(t, start, "one")
	h.deliver(t)
	h.deliver(t)
	require.Len(t, h.wakes(t, "noor"), 1)
	require.Len(t, h.askersOf(t, "noor", sent.ID), 1)

	require.NoError(t, h.RemoveAsker(t.Context(), "noor", "mira"))
	h.deliver(t)
	h.deliver(t)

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
	h.deliver(t)
	require.Len(t, h.askersOf(t, "noor", sent.ID), 1)

	require.NoError(t, h.ForgetWakes(t.Context(), "noor"))
	require.NoError(t, h.SetAsker(t.Context(), "noor", message.Asker{Bot: "mira"}))

	assert.Empty(t, h.askersOf(t, "noor", sent.ID))
}

// pass puts the request p1 of from's before noor, as a task's hand-over
// does.
func (h *hub) pass(t *testing.T, start message.Message, from string) {
	t.Helper()
	o, err := h.Origin(t.Context(), "mira", start.ID)
	require.NoError(t, err)
	require.NoError(t, h.kept.AddTaskEvent(t.Context(), message.WakeEvent{
		Bot: "noor", Sender: from, Ref: "p1", Task: true, Origin: o,
	}))
	h.deliver(t)
	h.deliver(t)
}

// TestAskers_ATaskOfTwoAskersIsStartedByEachAlone holds that one asker's
// request on a task starts none of another's words on it.
func TestAskers_ATaskOfTwoAskersIsStartedByEachAlone(t *testing.T) {
	h, start := unsandboxedNoor(t)
	_, err := h.participants.CreateBot(t.Context(),
		participant.NewBot{Name: "kit", Role: "Writer", Harness: "claude-code"})
	require.NoError(t, err)
	require.NoError(t, h.SetAsker(t.Context(), "noor", message.Asker{Bot: "mira", ByItself: true}))
	require.NoError(t, h.SetAsker(t.Context(), "noor", message.Asker{Bot: "kit"}))

	h.pass(t, start, "kit")
	assert.Empty(t, h.wakes(t, "noor"))
	h.pass(t, start, "mira")
	require.Len(t, h.wakes(t, "noor"), 1)
	assert.Equal(t, []string{"mira"}, h.askersOf(t, "noor", "p1"))

	h.end(t, "noor", h.wakes(t, "noor")[0].ID, v1alpha1.OutcomeDone)
	require.NoError(t, h.SetAsker(t.Context(), "noor", message.Asker{Bot: "kit", ByItself: true}))
	assert.Equal(t, []string{"mira"}, h.askersOf(t, "noor", "p1"), "choosing starts nothing sent before")
	h.pass(t, start, "kit")
	assert.Equal(t, []string{"kit", "mira"}, h.askersOf(t, "noor", "p1"))

	require.NoError(t, h.RemoveAsker(t.Context(), "noor", "mira"))
	assert.Equal(t, []string{"kit"}, h.askersOf(t, "noor", "p1"))

	h.unwakeable = map[string]bool{"kit": true}
	assert.Empty(t, h.askersOf(t, "noor", "p1"), "one registered since asks no more")
}

// TestAskers_WhatTheOwnerTakesBackStaysTakenBack holds that asking each
// time, and taking a bot off and on again, leave nothing it started
// before, whether its wake was still to be given or had been.
func TestAskers_WhatTheOwnerTakesBackStaysTakenBack(t *testing.T) {
	byItself := message.Asker{Bot: "mira", ByItself: true}
	for name, back := range map[string]func(*hub) error{
		"woken by none":  func(h *hub) error { return h.SetWakesFromBots(t.Context(), "noor", false) },
		"asks each time": func(h *hub) error { return h.SetAsker(t.Context(), "noor", message.Asker{Bot: "mira"}) },
		"taken off":      func(h *hub) error { return h.RemoveAsker(t.Context(), "noor", "mira") },
	} {
		for _, given := range []bool{false, true} {
			h, start := unsandboxedNoor(t)
			require.NoError(t, h.SetAsker(t.Context(), "noor", byItself), name)
			sent := h.mail(t, start, "one")
			h.deliver(t)
			if given {
				h.deliver(t)
				require.Len(t, h.askersOf(t, "noor", sent.ID), 1, name)
			}

			require.NoError(t, back(h), name)
			h.deliver(t)
			h.deliver(t)

			if name == "woken by none" {
				// A wake taken back before it was given started nothing;
				// one given did.
				assert.Equal(t, given, len(h.askersOf(t, "noor", sent.ID)) == 1, "%s, given %v", name, given)
				continue
			}
			if !given {
				assert.Empty(t, h.wakes(t, "noor"), "%s: taken back", name)
			}
			assert.Empty(t, h.askersOf(t, "noor", sent.ID), "%s, given %v", name, given)
			require.NoError(t, h.SetAsker(t.Context(), "noor", byItself), name)
			assert.Empty(t, h.askersOf(t, "noor", sent.ID), "%s, given %v: chosen again", name, given)
		}
	}
}

// TestAskers_WhatIsMarkedStartsNothingAndHoldsBackNothing holds ADR-0451
// decisions 12 and 15 over the list: a request marked as outside still
// asks the owner to be sent, and neither it nor one that began away from
// this PC wakes, while the asker's other requests do.
func TestAskers_WhatIsMarkedStartsNothingAndHoldsBackNothing(t *testing.T) {
	h, start := unsandboxedNoor(t)
	require.NoError(t, h.SetAsker(t.Context(), "noor", message.Asker{Bot: "mira", ByItself: true}))
	marked := func(marks message.Marks) message.Message {
		sent, err := h.Send(t.Context(), message.Draft{
			Kind: message.KindMail, Sender: "mira", Recipient: "noor", Body: "marked", Task: start.ID, Marks: marks,
		})
		require.NoError(t, err)
		return sent
	}
	away := marked(message.MarkAway)
	plain := h.mail(t, start, "plain")
	outside := marked(message.MarkOutside)
	require.Len(t, h.held(t), 1, "the marked one asks the owner")
	require.NoError(t, h.Approve(t.Context(), outside.ID, false))

	h.deliver(t)
	h.deliver(t)

	require.Len(t, h.wakes(t, "noor"), 1)
	_, given := h.given(h.wakes(t, "noor")[0].ID)
	assert.True(t, given)
	assert.Equal(t, []string{"mira"}, h.askersOf(t, "noor", plain.ID))
	assert.Empty(t, h.askersOf(t, "noor", away.ID))
	assert.Empty(t, h.askersOf(t, "noor", outside.ID))
}

// TestAskers_IsolationTurnedOffBeforeAWakeIsGiven holds that a wake made
// while the bot ran isolated is judged, and its request started, as the
// bot runs when it is given.
func TestAskers_IsolationTurnedOffBeforeAWakeIsGiven(t *testing.T) {
	for _, byItself := range []bool{false, true} {
		h, start := working(t)
		h.unsandboxed = map[string]bool{}
		require.NoError(t, h.SetAsker(t.Context(), "noor", message.Asker{Bot: "mira", ByItself: byItself}))
		sent := h.mail(t, start, "one")
		h.deliver(t)
		require.Len(t, h.wakes(t, "noor"), 1)

		h.unsandboxed["noor"] = true
		h.deliver(t)
		h.deliver(t)

		assert.Equal(t, byItself, len(h.askersOf(t, "noor", sent.ID)) == 1, "by itself %v", byItself)
		if byItself {
			assert.Len(t, h.wakes(t, "noor"), 1)
		} else {
			assert.Empty(t, h.wakes(t, "noor"), "taken back")
			assert.Len(t, h.waitsFor(t, "noor"), 1, "and held for a press")
		}
	}
}

// What an isolated bot was given is not started for when it runs without
// isolation.
func TestAskers_WhatAnIsolatedBotWasGivenIsNotStarted(t *testing.T) {
	h, start := working(t)
	h.unsandboxed = map[string]bool{}
	require.NoError(t, h.SetAsker(t.Context(), "noor", message.Asker{Bot: "mira", ByItself: true}))
	sent := h.mail(t, start, "one")
	h.deliver(t)
	h.deliver(t)

	h.unsandboxed["noor"] = true

	assert.Empty(t, h.askersOf(t, "noor", sent.ID))
}

// TestAskers_TheListStandsForTheAllow holds that a bot on the list sends
// with no allow, by letter and in a task, that one not on it asks, and
// that a turn marked as outside asks too.
func TestAskers_TheListStandsForTheAllow(t *testing.T) {
	reach := func(t *testing.T, h *hub) bool {
		t.Helper()
		turn, ok, err := h.turnIn(t, "mira")
		require.NoError(t, err)
		require.True(t, ok)
		held, err := h.ReachInTask(t.Context(), "mira", turn.ID, "noor")
		require.NoError(t, err)
		return held
	}
	t.Run("not on it", func(t *testing.T) {
		h, start := unsandboxedNoor(t)
		h.mail(t, start, "one")
		assert.Len(t, h.held(t), 1)
		assert.True(t, reach(t, h))
	})
	t.Run("on it", func(t *testing.T) {
		h, start := unsandboxedNoor(t)
		require.NoError(t, h.SetAsker(t.Context(), "noor", message.Asker{Bot: "mira"}))
		h.mail(t, start, "one")
		assert.Empty(t, h.held(t))
		assert.False(t, reach(t, h))

		require.NoError(t, h.MarkTurn(t.Context(), "mira", start.ID, message.MarkOutside))

		assert.True(t, reach(t, h), "a marked turn asks")
		h.mail(t, start, "two")
		assert.Len(t, h.held(t), 1)
	})
	t.Run("on an isolated bot's", func(t *testing.T) {
		h, _ := working(t)
		require.NoError(t, h.SetAsker(t.Context(), "noor", message.Asker{Bot: "mira"}))
		assert.True(t, reach(t, h), "the list is of a bot without isolation")
	})
}

// A request is kept as started only of one whose requests start by
// themselves as it is kept, and goes with the bot that asked.
func TestAskers_AStartIsKeptOfOneThatStartsByItselfAndGoesWithIt(t *testing.T) {
	h, _ := working(t)
	starts := []message.Started{{Ref: "p1", Asker: "mira"}}
	require.NoError(t, h.SetAsker(t.Context(), "noor", message.Asker{Bot: "mira"}))
	require.NoError(t, h.kept.StartRequests(t.Context(), "noor", starts))
	assert.Empty(t, h.askersOf(t, "noor", "p1"))

	require.NoError(t, h.SetAsker(t.Context(), "noor", message.Asker{Bot: "mira", ByItself: true}))
	require.NoError(t, h.kept.StartRequests(t.Context(), "noor", starts))
	require.Len(t, h.askersOf(t, "noor", "p1"), 1)
	require.NoError(t, h.ForgetWakes(t.Context(), "mira"))
	require.NoError(t, h.SetAsker(t.Context(), "noor", message.Asker{Bot: "mira", ByItself: true}))

	assert.Empty(t, h.askersOf(t, "noor", "p1"))
}
