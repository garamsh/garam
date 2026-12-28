package message_test

import (
	"testing"

	v1alpha1 "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/message"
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
