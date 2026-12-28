package message_test

import (
	"testing"
	"time"

	v1alpha1 "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
)

func (h *hub) waitsFor(t *testing.T, bot string) []message.HeldRequest {
	t.Helper()
	held, err := h.HeldRequests(t.Context(), bot)
	require.NoError(t, err)
	return held
}

func (h *hub) pressedFor(t *testing.T, bot, task, ref string) bool {
	t.Helper()
	pressed, err := h.PressedFor(t.Context(), bot, task, ref)
	require.NoError(t, err)
	return pressed
}

// allow approves every send that waits for the owner, as a marked turn's
// does (ADR-0450).
func (h *hub) allow(t *testing.T) {
	t.Helper()
	for _, m := range h.held(t) {
		require.NoError(t, h.Approve(t.Context(), m.ID, false))
	}
}

// eachTime is a hub where noor runs with no sandbox and mira, on noor's
// list, asks each time.
func eachTime(t *testing.T) (*hub, message.Message) {
	t.Helper()
	h, start := unsandboxedNoor(t)
	require.NoError(t, h.SetAsker(t.Context(), "noor", message.Asker{Bot: "mira"}))
	return h, start
}

// press presses the only request noor holds and answers the turn it
// started.
func (h *hub) press(t *testing.T, r message.HeldRequest) string {
	t.Helper()
	require.NoError(t, h.Start(t.Context(), "noor", r.Ref, r.Digest))
	h.deliver(t)
	wakes := h.wakes(t, "noor")
	require.NotEmpty(t, wakes)
	return wakes[len(wakes)-1].ID
}

// TestPress_StartsTheOneRequestForItsOneTurn holds ADR-0451 decision 13:
// the owner sees who asks and the whole text, and the press starts that
// request, which is read out in that turn alone.
func TestPress_StartsTheOneRequestForItsOneTurn(t *testing.T) {
	h, start := eachTime(t)
	first := h.mail(t, start, "the first")
	second := h.mail(t, start, "the second")
	h.deliver(t)
	require.Empty(t, h.wakes(t, "noor"))
	held := h.waitsFor(t, "noor")
	require.Len(t, held, 2)
	assert.Equal(t, message.HeldRequest{
		Ref: first.ID, Sender: "mira", Text: "the first", Digest: held[0].Digest,
	}, held[0])

	turn := h.press(t, held[0])

	assert.True(t, h.pressedFor(t, "noor", turn, first.ID))
	assert.False(t, h.pressedFor(t, "noor", turn, second.ID), "not pressed")
	assert.Empty(t, h.askersOf(t, "noor", first.ID), "read out in no later turn")
	require.Len(t, h.waitsFor(t, "noor"), 1)
	assert.ErrorIs(t, h.Start(t.Context(), "noor", first.ID, held[0].Digest), message.ErrUnknown, "one press")

	h.end(t, "noor", turn, v1alpha1.OutcomeDone)

	assert.False(t, h.pressedFor(t, "noor", turn, first.ID), "the turn is over")
}

// A press starts its own turn alone, also for a request of the same text
// as one pressed before.
func TestPress_ALaterTurnIsNotReadTheRequestPressedBefore(t *testing.T) {
	h, start := eachTime(t)
	first := h.mail(t, start, "the same")
	second := h.mail(t, start, "the same")
	h.deliver(t)
	turn := h.press(t, h.waitsFor(t, "noor")[0])
	h.end(t, "noor", turn, v1alpha1.OutcomeDone)

	later := h.press(t, h.waitsFor(t, "noor")[0])

	assert.True(t, h.pressedFor(t, "noor", later, second.ID))
	assert.False(t, h.pressedFor(t, "noor", later, first.ID))
}

// What began away from this PC is not held for a press.
func TestPress_IsNotOfferedOfWhatBeganAway(t *testing.T) {
	h, start := eachTime(t)
	_, err := h.Send(t.Context(), message.Draft{
		Kind: message.KindMail, Sender: "mira", Recipient: "noor", Body: "from a phone", Task: start.ID,
		Marks: message.MarkAway,
	})
	require.NoError(t, err)
	h.deliver(t)

	assert.Empty(t, h.waitsFor(t, "noor"))
}

// TestPress_IsForTheTextTheOwnerSaw holds that a press for another text
// starts nothing, and that nothing else is read out than was pressed.
func TestPress_IsForTheTextTheOwnerSaw(t *testing.T) {
	h, start := eachTime(t)
	sent := h.mail(t, start, "one")
	h.deliver(t)

	assert.ErrorIs(t, h.Start(t.Context(), "noor", sent.ID, "other"), message.ErrRequestChanged)
	h.deliver(t)
	assert.Empty(t, h.wakes(t, "noor"))

	require.NoError(t, h.kept.PressRequest(t.Context(), "noor", sent.ID, "other", h.now()))
	h.deliver(t)
	wakes := h.wakes(t, "noor")
	require.Len(t, wakes, 1)
	assert.False(t, h.pressedFor(t, "noor", wakes[0].ID, sent.ID))
}

// TestPress_AloneStartsWhatIsMarked holds decision 15: a marked request
// waits also where its sender starts by itself, the turn bears the mark,
// and what that turn asks of another such bot waits in its turn.
func TestPress_AloneStartsWhatIsMarked(t *testing.T) {
	h, start := unsandboxedNoor(t)
	h.unsandboxed["mira"] = false
	require.NoError(t, h.SetAsker(t.Context(), "noor", message.Asker{Bot: "mira", ByItself: true}))
	require.NoError(t, h.SetAsker(t.Context(), "mira", message.Asker{Bot: "noor", ByItself: true}))
	require.NoError(t, h.MarkTurn(t.Context(), "mira", start.ID, message.MarkOutside))
	sent := h.mail(t, start, "from the web")
	h.allow(t)
	h.deliver(t)
	require.Empty(t, h.wakes(t, "noor"))
	held := h.waitsFor(t, "noor")
	require.Len(t, held, 1)
	require.True(t, held[0].Marked)
	h.end(t, "mira", start.ID, v1alpha1.OutcomeDone)

	turn := h.press(t, held[0])

	assert.True(t, h.pressedFor(t, "noor", turn, sent.ID))
	marks, err := h.TurnMarked(t.Context(), "noor", turn)
	require.NoError(t, err)
	assert.True(t, marks.Outside())
	// Given to noor, what was pressed is not kept as what its sender started,
	// which a later turn would read.
	h.deliver(t)
	_, given := h.turns.Load(turn)
	require.True(t, given)
	assert.Empty(t, h.askersOf(t, "noor", sent.ID))

	h.unsandboxed["mira"] = true
	_, err = h.Send(t.Context(), message.Draft{Kind: message.KindMail, Sender: "noor", Recipient: "mira", Body: "on", Task: turn})
	require.NoError(t, err)
	// What a marked turn sends waits for the owner's allow (ADR-0450).
	h.allow(t)
	h.deliver(t)

	assert.Empty(t, h.wakes(t, "mira"), "not by itself")
	require.Len(t, h.waitsFor(t, "mira"), 1)
	assert.True(t, h.waitsFor(t, "mira")[0].Marked)
}

// TestPress_IsOfferedForABotOnTheListAlone holds that nothing is held of
// another's, and that a bot taken off takes what it asked with it.
func TestPress_IsOfferedForABotOnTheListAlone(t *testing.T) {
	h, start := unsandboxedNoor(t)
	h.mail(t, start, "before it was chosen")
	h.deliver(t)
	require.NoError(t, h.SetAsker(t.Context(), "noor", message.Asker{Bot: "mira"}))
	h.deliver(t)
	assert.Empty(t, h.waitsFor(t, "noor"))

	sent := h.mail(t, start, "one")
	h.deliver(t)
	held := h.waitsFor(t, "noor")
	require.Len(t, held, 1)

	require.NoError(t, h.RemoveAsker(t.Context(), "noor", "mira"))
	assert.Empty(t, h.waitsFor(t, "noor"))
	assert.ErrorIs(t, h.Start(t.Context(), "noor", sent.ID, held[0].Digest), message.ErrUnknown)
	require.NoError(t, h.SetAsker(t.Context(), "noor", message.Asker{Bot: "mira"}))
	assert.Empty(t, h.waitsFor(t, "noor"), "not offered again")
}

// TestPress_ABotTakenOffAfterThePressIsReadNoMore holds it for a wake not
// yet given and for a turn that runs.
func TestPress_ABotTakenOffAfterThePressIsReadNoMore(t *testing.T) {
	h, start := eachTime(t)
	sent := h.mail(t, start, "one")
	h.deliver(t)
	held := h.waitsFor(t, "noor")
	require.NoError(t, h.Start(t.Context(), "noor", sent.ID, held[0].Digest))
	require.NoError(t, h.RemoveAsker(t.Context(), "noor", "mira"))
	h.deliver(t)
	assert.Empty(t, h.wakes(t, "noor"))

	require.NoError(t, h.SetAsker(t.Context(), "noor", message.Asker{Bot: "mira"}))
	sent = h.mail(t, start, "two")
	h.deliver(t)
	turn := h.press(t, h.waitsFor(t, "noor")[0])
	require.True(t, h.pressedFor(t, "noor", turn, sent.ID))

	require.NoError(t, h.RemoveAsker(t.Context(), "noor", "mira"))

	assert.False(t, h.pressedFor(t, "noor", turn, sent.ID))
}

// TestPress_NothingIsHeldForAnIsolatedBot, whose words wake it or do not.
func TestPress_NothingIsHeldForAnIsolatedBot(t *testing.T) {
	h, start := working(t)
	require.NoError(t, h.SetAsker(t.Context(), "noor", message.Asker{Bot: "mira"}))
	require.NoError(t, h.MarkTurn(t.Context(), "mira", start.ID, message.MarkOutside))
	h.mail(t, start, "one")
	h.deliver(t)

	assert.Empty(t, h.waitsFor(t, "noor"))
	assert.Empty(t, h.wakes(t, "noor"))
}

// TestPress_ABotThatIsGoneTakesWhatItAskedWithIt.
func TestPress_ABotThatIsGoneTakesWhatItAskedWithIt(t *testing.T) {
	h, start := eachTime(t)
	h.mail(t, start, "one")
	h.deliver(t)
	require.Len(t, h.waitsFor(t, "noor"), 1)

	require.NoError(t, h.ForgetWakes(t.Context(), "mira"))
	require.NoError(t, h.SetAsker(t.Context(), "noor", message.Asker{Bot: "mira"}))

	assert.Empty(t, h.waitsFor(t, "noor"))
}

// TestPress_IsTheOwnersOwnStart holds that neither the switch over what
// wakes by itself nor the hour's limit of two bots holds a press.
func TestPress_IsTheOwnersOwnStart(t *testing.T) {
	h, start := unsandboxedNoor(t)
	require.NoError(t, h.SetAsker(t.Context(), "noor", message.Asker{Bot: "mira", ByItself: true}))
	for range message.PairWakesPerHour {
		h.mail(t, start, "by itself")
		h.deliver(t)
		h.end(t, "noor", h.wakes(t, "noor")[len(h.wakes(t, "noor"))-1].ID, v1alpha1.OutcomeDone)
	}
	require.NoError(t, h.SetAsker(t.Context(), "noor", message.Asker{Bot: "mira"}))
	require.NoError(t, h.SetWakesFromBots(t.Context(), "noor", false))
	sent := h.mail(t, start, "by a press")
	h.deliver(t)
	held := h.waitsFor(t, "noor")
	require.Len(t, held, 1)

	turn := h.press(t, held[0])

	assert.Len(t, h.wakes(t, "noor"), message.PairWakesPerHour+1)
	assert.True(t, h.pressedFor(t, "noor", turn, sent.ID))
}

// TestPress_IsNotOfferedOnceTheBotIsIsolatedAgain.
func TestPress_IsNotOfferedOnceTheBotIsIsolatedAgain(t *testing.T) {
	h, start := eachTime(t)
	sent := h.mail(t, start, "one")
	h.deliver(t)
	held := h.waitsFor(t, "noor")
	require.Len(t, held, 1)

	h.unsandboxed["noor"] = false

	assert.Empty(t, h.waitsFor(t, "noor"))
	assert.ErrorIs(t, h.Start(t.Context(), "noor", sent.ID, held[0].Digest), message.ErrUnknown)
}

// wakeCount answers how many turns noor was woken for.
func (h *hub) wakeCount(t *testing.T) int {
	t.Helper()
	return len(h.wakes(t, "noor"))
}

// A letter the bot has read, as while it ran isolated, starts by a press
// all the same.
func TestPress_StartsALetterTheBotHasRead(t *testing.T) {
	h, start := eachTime(t)
	sent := h.mail(t, start, "one")
	h.deliver(t)
	held := h.waitsFor(t, "noor")
	require.Len(t, held, 1)
	require.NoError(t, h.MarkRead(t.Context(), "noor", sent.ID))

	turn := h.press(t, held[0])

	assert.True(t, h.pressedFor(t, "noor", turn, sent.ID))
}

// A press is one start: a turn that reached the bot and failed or was
// stopped is not made again, and the request waits for another press.
func TestPress_ATurnThatDidNotEndWaitsForAnotherPress(t *testing.T) {
	for name, cut := range map[string]func(t *testing.T, h *hub, turn string){
		"failed": func(t *testing.T, h *hub, turn string) { h.end(t, "noor", turn, v1alpha1.OutcomeFailed) },
		"stopped": func(t *testing.T, h *hub, turn string) {
			h.deliver(t)
			require.NoError(t, h.StopWork(t.Context(), turn))
			h.deliver(t)
		},
	} {
		t.Run(name, func(t *testing.T) {
			h, start := eachTime(t)
			sent := h.mail(t, start, "one")
			h.deliver(t)
			turn := h.press(t, h.waitsFor(t, "noor")[0])

			cut(t, h, turn)
			h.later = 2 * time.Hour
			h.deliver(t)
			h.deliver(t)

			assert.Equal(t, 1, h.wakeCount(t), "not made again")
			held := h.waitsFor(t, "noor")
			require.Len(t, held, 1)
			assert.True(t, held[0].Unfinished)

			again := h.press(t, held[0])

			assert.NotEqual(t, turn, again)
			assert.True(t, h.pressedFor(t, "noor", again, sent.ID))
		})
	}
}

// What the daemon was never given is still to be started.
func TestPress_ATurnNotGivenIsMadeStill(t *testing.T) {
	h, start := eachTime(t)
	h.mail(t, start, "one")
	h.deliver(t)
	held := h.waitsFor(t, "noor")
	t.Setenv(v1alpha1.SocketEnv, h.socket+".gone")
	require.NoError(t, h.Start(t.Context(), "noor", held[0].Ref, held[0].Digest))
	h.deliver(t)
	h.deliver(t)
	require.Equal(t, 1, h.wakeCount(t))

	t.Setenv(v1alpha1.SocketEnv, h.socket)
	h.deliver(t)

	turn := h.wakes(t, "noor")[0].ID
	_, given := h.given(turn)
	assert.True(t, given)
	assert.Empty(t, h.waitsFor(t, "noor"))
	assert.True(t, h.pressedFor(t, "noor", turn, held[0].Ref))
}

// Taking the sender off the list, the bot being isolated again, or the
// sender being gone ends what is held and what was pressed, and putting it
// back brings neither.
func TestPress_WhatIsTakenAwayDoesNotComeBack(t *testing.T) {
	for name, takeAndPutBack := range map[string]func(t *testing.T, h *hub){
		"off the list": func(t *testing.T, h *hub) {
			require.NoError(t, h.RemoveAsker(t.Context(), "noor", "mira"))
			require.NoError(t, h.SetAsker(t.Context(), "noor", message.Asker{Bot: "mira"}))
		},
		"isolated again": func(t *testing.T, h *hub) {
			h.unsandboxed["noor"] = false
			h.deliver(t)
			h.unsandboxed["noor"] = true
		},
		"the sender is gone": func(t *testing.T, h *hub) {
			require.NoError(t, h.ForgetWakes(t.Context(), "mira"))
			require.NoError(t, h.SetAsker(t.Context(), "noor", message.Asker{Bot: "mira"}))
		},
	} {
		t.Run(name, func(t *testing.T) {
			h, start := eachTime(t)
			// noor is busy with a pressed turn, so what is pressed next
			// waits for it.
			h.mail(t, start, "first")
			h.deliver(t)
			busy := h.press(t, h.waitsFor(t, "noor")[0])
			h.mail(t, start, "pressed")
			h.mail(t, start, "held")
			h.deliver(t)
			held := h.waitsFor(t, "noor")
			require.Len(t, held, 2)
			require.NoError(t, h.Start(t.Context(), "noor", held[0].Ref, held[0].Digest))

			takeAndPutBack(t, h)
			h.end(t, "noor", busy, v1alpha1.OutcomeDone)
			h.deliver(t)

			assert.Equal(t, 1, h.wakeCount(t), "the press is gone")
			assert.Empty(t, h.waitsFor(t, "noor"), "and what was held")
		})
	}
}

// Every letter that waits for the owner is theirs to start, also one that
// wakes nobody, and also while the bot works.
func TestPress_IsOfferedOfEveryLetterThatWaits(t *testing.T) {
	t.Run("of a status alone", func(t *testing.T) {
		h, start := unsandboxedNoor(t)
		require.NoError(t, h.SetAsker(t.Context(), "noor", message.Asker{Bot: "mira", ByItself: true}))
		h.grant(t, "mira", permission.ActionMailSend, "noor")
		_, err := h.Send(t.Context(), message.Draft{
			Kind: message.KindMail, Sender: "mira", Recipient: "noor", Body: "done", Task: start.ID, StatusOnly: true,
		})
		require.NoError(t, err)
		h.deliver(t)
		h.deliver(t)

		assert.Zero(t, h.wakeCount(t))
		require.Len(t, h.waitsFor(t, "noor"), 1)
		assert.Equal(t, "done", h.waitsFor(t, "noor")[0].Text)
	})
	t.Run("while the bot works", func(t *testing.T) {
		h, start := eachTime(t)
		h.mail(t, start, "first")
		h.deliver(t)
		h.press(t, h.waitsFor(t, "noor")[0])

		h.mail(t, start, "second")
		h.deliver(t)

		require.Len(t, h.waitsFor(t, "noor"), 1)
		assert.Equal(t, "second", h.waitsFor(t, "noor")[0].Text)
	})
}

// A press has a turn to itself: not with another press, nor with what
// starts by itself.
func TestPress_HasATurnToItself(t *testing.T) {
	h, start := eachTime(t)
	h.mail(t, start, "first")
	h.deliver(t)
	busy := h.press(t, h.waitsFor(t, "noor")[0])
	one := h.mail(t, start, "one")
	two := h.mail(t, start, "two")
	h.deliver(t)
	for _, r := range h.waitsFor(t, "noor") {
		require.NoError(t, h.Start(t.Context(), "noor", r.Ref, r.Digest))
	}
	require.NoError(t, h.SetAsker(t.Context(), "noor", message.Asker{Bot: "mira", ByItself: true}))
	own := h.mail(t, start, "by itself")

	h.end(t, "noor", busy, v1alpha1.OutcomeDone)
	for i, ref := range []string{one.ID, two.ID} {
		require.Equal(t, i+2, h.wakeCount(t))
		turn := h.wakes(t, "noor")[i+1].ID
		assert.True(t, h.pressedFor(t, "noor", turn, ref))
		assert.Contains(t, h.wakes(t, "noor")[i+1].Body, " 1 new message:")
		h.end(t, "noor", turn, v1alpha1.OutcomeDone)
	}

	require.Equal(t, 4, h.wakeCount(t))
	h.deliver(t)
	assert.NotEmpty(t, h.askersOf(t, "noor", own.ID))
}

// The stop switch holds what wakes by itself and not a press, and what
// arrives while it is on is offered.
func TestPress_GoesThroughTheStopSwitch(t *testing.T) {
	h, start := eachTime(t)
	h.flip(t, true)
	sent := h.mail(t, start, "one")
	h.deliver(t)
	held := h.waitsFor(t, "noor")
	require.Len(t, held, 1)

	turn := h.press(t, held[0])

	assert.True(t, h.pressedFor(t, "noor", turn, sent.ID))
	h.deliver(t)
	_, given := h.given(turn)
	assert.True(t, given)
}

// A press does not wait out the pause after a wake that failed.
func TestPress_DoesNotWaitAfterAFailedWake(t *testing.T) {
	h, start := unsandboxedNoor(t)
	require.NoError(t, h.SetAsker(t.Context(), "noor", message.Asker{Bot: "mira", ByItself: true}))
	h.mail(t, start, "by itself")
	h.deliver(t)
	h.end(t, "noor", h.wakes(t, "noor")[0].ID, v1alpha1.OutcomeFailed)
	require.NoError(t, h.SetAsker(t.Context(), "noor", message.Asker{Bot: "mira"}))
	sent := h.mail(t, start, "by a press")
	h.deliver(t)
	var held message.HeldRequest
	for _, r := range h.waitsFor(t, "noor") {
		if r.Ref == sent.ID {
			held = r
		}
	}
	require.Equal(t, sent.ID, held.Ref)

	turn := h.press(t, held)

	assert.True(t, h.pressedFor(t, "noor", turn, sent.ID))
}

// A press whose request went between the reading and the writing answers
// that there is none.
func TestPress_OfNothingHeldAnswersUnknown(t *testing.T) {
	h, _ := eachTime(t)

	assert.ErrorIs(t, h.kept.PressRequest(t.Context(), "noor", "gone", "d", h.now()), message.ErrUnknown)
}

// A letter beyond the depth that wakes by itself is offered too.
func TestPress_IsOfferedBeyondTheDepthThatWakes(t *testing.T) {
	h, start := working(t)
	h.unsandboxed = map[string]bool{}
	from := start
	bot, to := "mira", "noor"
	for sent := range message.WakeDepth + 1 {
		if sent == message.WakeDepth {
			// The next letter is noor's, and it now runs without isolation.
			require.Equal(t, "noor", to)
			h.unsandboxed["noor"] = true
			require.NoError(t, h.SetAsker(t.Context(), "noor", message.Asker{Bot: "mira", ByItself: true}))
		}
		_, err := h.act(t, from, message.KindMail, to, "again", "")
		require.NoError(t, err)
		h.end(t, bot, from.ID, v1alpha1.OutcomeDone)
		if sent == message.WakeDepth {
			break
		}
		wakes := h.wakes(t, to)
		require.NotEmpty(t, wakes)
		from = wakes[len(wakes)-1].Message
		bot, to = to, bot
		h.deliver(t)
	}
	h.deliver(t)

	require.Len(t, h.waitsFor(t, "noor"), 1)
}

// The result of a task noor gave, as a bot gave one before, is offered too.
func TestPress_IsOfferedOfAResult(t *testing.T) {
	h, start := unsandboxedNoor(t)
	require.NoError(t, h.SetAsker(t.Context(), "noor", message.Asker{Bot: "mira"}))
	h.end(t, "mira", start.ID, v1alpha1.OutcomeDone)
	asked := h.legacy(t, start, "noor", "mira", "look", true)
	h.deliver(t)

	require.NoError(t, h.api.FinishMessage("mira", asked.ID, v1alpha1.OutcomeDone, "found it"))
	h.deliver(t)
	h.deliver(t)

	assert.Zero(t, h.wakeCount(t))
	held := h.waitsFor(t, "noor")
	require.Len(t, held, 1)
	assert.Equal(t, "found it", held[0].Text)
}
