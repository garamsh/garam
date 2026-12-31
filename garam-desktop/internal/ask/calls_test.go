package ask_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/ask"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
	"github.com/garamsh/garam/lib/card"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var github = permission.Grant{Principal: "mira", Action: permission.ActionToolCall, Resource: "github"}

func comment(body string) ask.CallDraft {
	return ask.CallDraft{Connector: "github", Tool: "add_comment", Arguments: json.RawMessage(`{"body":"` + body + `"}`)}
}

// asking is a hub where mira, given github, asked one call of it.
func asking(t *testing.T) (*hub, message.Message, ask.Card) {
	t.Helper()
	h := newHub(t)
	require.NoError(t, h.granted.Grant(t.Context(), github))
	turn := h.turn(t, "Reply on the issue", true)
	require.NoError(t, h.AskCall(t.Context(), "mira", turn.ID, comment("Thanks")))
	return h, turn, h.only(t)
}

func TestAnswer_AnAllowedCallIsMadeOnceAndItsAnswerTold(t *testing.T) {
	h, turn, c := asking(t)
	assert.Equal(t, card.KindCall, c.Kind)
	assert.Equal(t, "add_comment", fact(c, ask.FactTool))
	assert.Equal(t, `{"body":"Thanks"}`, fact(c, ask.FactArguments))
	assert.Empty(t, h.world.calls, "nothing goes before the press")
	h.end(t, turn)
	h.world.outcome = ask.Outcome{Done: true, Text: "comment 7"}

	require.NoError(t, h.press(t, c, card.AllowOnce))
	require.ErrorIs(t, h.press(t, c, card.AllowOnce), card.ErrAnswered)

	assert.Equal(t, []string{`github add_comment {"body":"Thanks"}`}, h.world.calls)
	h.deliver(t)
	next, ok := h.next(t)
	require.True(t, ok)
	assert.Contains(t, h.input(next.ID), "comment 7")
	assert.True(t, next.Marks.Outside(), "what the service answered is outside words")
}

func TestAnswer_ADeniedCallIsNotMade(t *testing.T) {
	h, turn, c := asking(t)
	h.end(t, turn)

	require.NoError(t, h.press(t, c, card.RejectOnce))

	assert.Empty(t, h.world.calls)
	h.deliver(t)
	next, ok := h.next(t)
	require.True(t, ok)
	assert.Contains(t, h.input(next.ID), "nothing was done")
	assert.False(t, next.Marks.Outside())
}

func TestAnswer_OneTurnBeginsOnceTheLastCallOfATurnIsAnswered(t *testing.T) {
	h, turn, first := asking(t)
	require.NoError(t, h.AskCall(t.Context(), "mira", turn.ID, comment("Bye")))
	h.end(t, turn)

	require.NoError(t, h.press(t, first, card.RejectOnce))
	h.deliver(t)
	_, ok := h.next(t)
	assert.False(t, ok)
	require.NoError(t, h.press(t, h.only(t), card.RejectOnce))
	h.deliver(t)

	_, ok = h.next(t)
	assert.True(t, ok)
}

func TestAnswer_ACallNotSentIsAllowedAgainByAPressOfItsNewRevision(t *testing.T) {
	h, _, c := asking(t)
	h.world.outcome = ask.Outcome{NotSent: true, Text: "422"}
	require.NoError(t, h.press(t, c, card.AllowOnce))
	after := h.only(t)
	assert.Equal(t, "not_sent", fact(after, ask.FactState))
	assert.Equal(t, "422", fact(after, ask.FactReason))

	// A press left open on another screen, made after the row changed.
	require.ErrorIs(t, h.press(t, c, card.AllowOnce), card.ErrChanged)
	assert.Len(t, h.world.calls, 1)

	require.NoError(t, h.press(t, after, card.AllowOnce))
	assert.Len(t, h.world.calls, 2)
}

func TestAnswer_ACallNotKnownIsSentAgainOnlyByThatPress(t *testing.T) {
	h, _, c := asking(t)
	require.NoError(t, h.press(t, c, card.AllowOnce))
	after := h.only(t)
	assert.Equal(t, "not_known", fact(after, ask.FactState))
	assert.Equal(t, []string{card.SendAgain, card.EndCall}, picks(after))
	require.ErrorIs(t, h.press(t, after, card.AllowOnce), card.ErrAnswer)
	assert.Len(t, h.world.calls, 1)

	require.NoError(t, h.press(t, after, card.EndCall))

	assert.Len(t, h.world.calls, 1)
	assert.Equal(t, card.StateAnswered, h.card(t, c.ID).State)
}

func TestCards_ACallCutShortIsNotKnownAndNotMadeAgain(t *testing.T) {
	h, _, c := asking(t)
	var seen ask.Card
	// The app starts again while the service has yet to answer.
	h.world.calling = func() {
		first := h.Service
		h.start()
		seen = h.only(t)
		h.Service = first
	}

	require.NoError(t, h.press(t, c, card.AllowOnce))

	assert.Equal(t, "not_known", fact(seen, ask.FactState))
	assert.Len(t, h.world.calls, 1)
}

func TestAnswer_ACallTheBotMayNoLongerMakeIsRefused(t *testing.T) {
	for name, take := range map[string]func(t *testing.T, h *hub){
		"the connector taken back": func(t *testing.T, h *hub) { require.NoError(t, h.granted.Revoke(t.Context(), github)) },
		"the connector removed":    func(_ *testing.T, h *hub) { h.world.gone = true },
		"a week unanswered":        func(_ *testing.T, h *hub) { h.ahead.Store(int64(8 * 24 * time.Hour)) },
		"its turn stopped": func(t *testing.T, h *hub) {
			require.NoError(t, h.Stopped(t.Context(), h.onlyTask(t)))
		},
	} {
		t.Run(name, func(t *testing.T) {
			h, _, c := asking(t)
			take(t, h)

			require.ErrorIs(t, h.press(t, c, card.AllowOnce), card.ErrWithdrawn)

			assert.Empty(t, h.world.calls)
		})
	}
}

func (h *hub) onlyTask(t *testing.T) string {
	t.Helper()
	return h.only(t).Task
}

func TestAnswerAway_DoesNotPressACall(t *testing.T) {
	h, _, c := asking(t)

	_, err := h.AnswerAway(t.Context(), c.ID, c.Revision,
		card.Answer{Action: card.Accept, Pick: card.AllowOnce}, "Allow", ask.Away{Device: "phone", Press: "p1"})

	require.ErrorIs(t, err, ask.ErrHere)
	assert.Empty(t, h.world.calls)
}

func TestAskCall_RefusesMoreThanOneCanLookThrough(t *testing.T) {
	h, turn, _ := asking(t)

	err := h.AskCall(t.Context(), "mira", turn.ID, comment(strings.Repeat("a", 64<<10)))
	require.ErrorIs(t, err, ask.ErrCallLarge)

	for range 19 {
		require.NoError(t, h.AskCall(t.Context(), "mira", turn.ID, comment("more")))
	}
	require.ErrorIs(t, h.AskCall(t.Context(), "mira", turn.ID, comment("one too many")), ask.ErrCallsFull)
}

func TestAskCall_RefusesATurnThatIsNotTheBots(t *testing.T) {
	h, _, _ := asking(t)

	err := h.AskCall(t.Context(), "mira", "another", comment("Thanks"))

	require.ErrorIs(t, err, ask.ErrCallElsewhere)
}

func TestCards_DeletesTheArgumentsAndAnswerOfACallEndedAMonthAgo(t *testing.T) {
	h, turn, c := asking(t)
	h.end(t, turn)
	h.world.outcome = ask.Outcome{Done: true, Text: "comment 7"}
	require.NoError(t, h.press(t, c, card.AllowOnce))
	h.ahead.Store(int64(31 * 24 * time.Hour))

	after := h.card(t, c.ID)

	assert.Empty(t, after.Facts)
	var left int
	require.NoError(t, h.db.QueryRowContext(t.Context(),
		"SELECT count(*) FROM messages WHERE card_note LIKE '%comment 7%' OR sender = ? AND card_note <> ''",
		participant.OwnerID).Scan(&left))
	assert.Zero(t, left)
}
