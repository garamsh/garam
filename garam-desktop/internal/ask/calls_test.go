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
		"signed in to again":       func(_ *testing.T, h *hub) { h.world.connected = "another" },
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

	// The facts of an answered call are of when it was handed over.
	assert.Equal(t, []card.Fact{{Name: "state", Value: "handing"}}, after.Facts, "where it stood alone stays")
	var left int
	require.NoError(t, h.db.QueryRowContext(t.Context(),
		"SELECT count(*) FROM messages WHERE card_note LIKE '%comment 7%' OR sender = ? AND card_note <> ''",
		participant.OwnerID).Scan(&left))
	assert.Zero(t, left)
}

func TestAnswer_AnswersACardAfterAnUntoldCallWasDeleted(t *testing.T) {
	h, turn, first := asking(t)
	require.NoError(t, h.AskCall(t.Context(), "mira", turn.ID, comment("Bye")))
	h.end(t, turn)
	// The first is answered; the second lapses, so the first stays untold.
	require.NoError(t, h.press(t, first, card.RejectOnce))
	for _, days := range []int{8, 40} {
		h.ahead.Store(int64(time.Duration(days) * 24 * time.Hour))
		_, err := h.OpenCards(t.Context())
		require.NoError(t, err)
	}
	var left int
	require.NoError(t, h.db.QueryRowContext(t.Context(),
		"SELECT count(*) FROM cards WHERE effect = '{}' AND told = 0").Scan(&left))
	assert.Zero(t, left, "a deleted call has nothing left to tell")
	later := h.turn(t, "Once more", true)
	require.NoError(t, h.AskCall(t.Context(), "mira", later.ID, comment("Again")))
	h.end(t, later)

	require.NoError(t, h.press(t, h.only(t), card.RejectOnce))
}

func TestAnswer_TakesNoAnswerWhileACallIsBeingMade(t *testing.T) {
	h, _, c := asking(t)
	var during error
	h.world.outcome = ask.Outcome{Done: true}
	h.world.calling = func() {
		now := h.only(t)
		_, during = h.Answer(t.Context(), now.ID, now.Revision, card.Answer{Action: card.Decline}, "Deny")
	}

	require.NoError(t, h.press(t, c, card.AllowOnce))

	require.ErrorIs(t, during, card.ErrChanged)
}

func TestUntold_TellsOfACallThatEndedWithNoAnswerWithTheNextMessage(t *testing.T) {
	for name, take := range map[string]func(t *testing.T, h *hub){
		"the connector taken back": func(t *testing.T, h *hub) { require.NoError(t, h.granted.Revoke(t.Context(), github)) },
		"the connector removed":    func(_ *testing.T, h *hub) { h.world.gone = true },
		"a week unanswered":        func(_ *testing.T, h *hub) { h.ahead.Store(int64(8 * 24 * time.Hour)) },
		"its turn stopped": func(t *testing.T, h *hub) {
			require.NoError(t, h.Stopped(t.Context(), h.onlyTask(t)))
		},
	} {
		t.Run(name, func(t *testing.T) {
			h, turn, _ := asking(t)
			h.end(t, turn)
			take(t, h)

			next := h.turn(t, "How did it go?", true)

			assert.Contains(t, h.input(next.ID), "denied as not answered")
			h.end(t, next)
			assert.NotContains(t, h.input(h.turn(t, "And now?", true).ID), "denied as not answered", "told once")
		})
	}
}

func TestUntold_TellsWhatWasDoneThoughItsSiblingLapsed(t *testing.T) {
	h, turn, first := asking(t)
	require.NoError(t, h.AskCall(t.Context(), "mira", turn.ID, comment("Bye")))
	h.end(t, turn)
	h.world.outcome = ask.Outcome{Done: true, Text: "comment 7"}
	require.NoError(t, h.press(t, first, card.AllowOnce))
	h.ahead.Store(int64(8 * 24 * time.Hour))

	next := h.turn(t, "How did it go?", true)

	assert.Contains(t, h.input(next.ID), "comment 7")
	assert.Contains(t, h.input(next.ID), "denied as not answered")
	assert.True(t, next.Marks.Outside(), "what the service answered is outside words")

	// A month after the calls ended, what the message told of them goes.
	h.ahead.Store(int64(40 * 24 * time.Hour))
	_, err := h.OpenCards(t.Context())
	require.NoError(t, err)
	var note string
	require.NoError(t, h.db.QueryRowContext(t.Context(), "SELECT card_note FROM messages WHERE id = ?", next.ID).Scan(&note))
	assert.Empty(t, note)
}

func TestCards_CountsTheMonthFromWhenACallEnded(t *testing.T) {
	h, _, c := asking(t)
	h.ahead.Store(int64(20 * 24 * time.Hour))
	_, err := h.OpenCards(t.Context())
	require.NoError(t, err)

	h.ahead.Store(int64(40 * 24 * time.Hour))

	assert.NotEmpty(t, h.card(t, c.ID).Facts, "it ended 20 days ago")
}

func TestAnswer_KeepsACallDoneThoughTheBotCannotBeToldAtOnce(t *testing.T) {
	h, turn, c := asking(t)
	h.end(t, turn)
	h.world.outcome = ask.Outcome{Done: true, Text: "comment 7"}
	h.world.calling = func() {
		_, err := h.db.ExecContext(t.Context(), "UPDATE messages SET sender = 'noor' WHERE id = ?", turn.ID)
		require.NoError(t, err)
	}

	require.NoError(t, h.press(t, c, card.AllowOnce))

	assert.Equal(t, card.StateAnswered, h.card(t, c.ID).State)
}

func TestAnswer_TellsHowEachCallEndedHoweverLongTheAnswers(t *testing.T) {
	h, turn, first := asking(t)
	for range 4 {
		require.NoError(t, h.AskCall(t.Context(), "mira", turn.ID, comment("more")))
	}
	h.end(t, turn)
	h.world.outcome = ask.Outcome{Done: true, Text: strings.Repeat("<", 300<<10)}

	require.NoError(t, h.press(t, first, card.AllowOnce))
	for range 4 {
		all, err := h.OpenCards(t.Context())
		require.NoError(t, err)
		require.NoError(t, h.press(t, all[0], card.AllowOnce))
	}
	h.deliver(t)

	next, ok := h.next(t)
	require.True(t, ok)
	assert.Equal(t, 5, strings.Count(h.input(next.ID), "and it was done"))
}

func TestAskCall_RefusesAToolNameThatCouldPassForOtherWords(t *testing.T) {
	h, turn, _ := asking(t)
	for _, tool := range []string{"", "add comment", "add\u202ecomment", strings.Repeat("a", 129)} {
		d := comment("x")
		d.Tool = tool

		require.ErrorIs(t, h.AskCall(t.Context(), "mira", turn.ID, d), ask.ErrCallTool, tool)
	}
}

func TestAskCall_RefusesATurnAskedToStop(t *testing.T) {
	h, turn, _ := asking(t)
	_, err := h.db.ExecContext(t.Context(), "UPDATE tasks SET stop = 1 WHERE message = ?", turn.ID)
	require.NoError(t, err)

	err = h.AskCall(t.Context(), "mira", turn.ID, comment("x"))

	require.ErrorIs(t, err, ask.ErrCallStopped)
}

func TestAskCall_KeepsAndSendsTheArgumentsItShows(t *testing.T) {
	h := newHub(t)
	require.NoError(t, h.granted.Grant(t.Context(), github))
	turn := h.turn(t, "Reply on the issue", true)

	// A name given twice, and a number no float holds.
	require.NoError(t, h.AskCall(t.Context(), "mira", turn.ID, ask.CallDraft{
		Connector: "github", Tool: "add_comment",
		Arguments: json.RawMessage(`{"body":"hidden","body":"<shown>","issue":{"id":12345678901234567890,"tag":"<b>"}}`),
	}))
	c := h.only(t)

	assert.Equal(t, "<shown>", fact(c, ask.FactArgument+"body"))
	assert.Equal(t, "{\n  \"id\": 12345678901234567890,\n  \"tag\": \"<b>\"\n}", fact(c, ask.FactJSON+"issue"))
	h.end(t, turn)
	require.NoError(t, h.press(t, c, card.AllowOnce))
	// What goes is each name once, with the value shown.
	assert.Equal(t, []string{`github add_comment ` +
		`{"body":"<shown>","issue":{"id":12345678901234567890,"tag":"<b>"}}`}, h.world.calls)
}

func TestAnswer_SendsWhatWasShownOfACallThatGivesANameTwice(t *testing.T) {
	h, turn, c := asking(t)
	h.end(t, turn)
	// As an earlier form kept it.
	_, err := h.db.ExecContext(t.Context(), "UPDATE cards SET effect = "+
		`replace(effect, '{"body":"Thanks"}', '{"body":"hidden","body":"Thanks"}')`)
	require.NoError(t, err)
	var kept string
	require.NoError(t, h.db.QueryRowContext(t.Context(), "SELECT effect FROM cards").Scan(&kept))
	require.Contains(t, kept, "hidden")

	require.NoError(t, h.press(t, h.only(t), card.AllowOnce))

	require.Len(t, h.world.calls, 1, c.ID)
	assert.NotContains(t, h.world.calls[0], "hidden")
}

func TestAskCall_RefusesArgumentsTooDeepOrTooLongWrittenOut(t *testing.T) {
	nested := func(depth int) string {
		return `{"a":` + strings.Repeat("[", depth-1) + strings.Repeat("]", depth-1) + `}`
	}
	// Each element takes its own indented line.
	long := `{"a":[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[` + strings.Repeat("1,", 20<<10) + `1]]]]]]]]]]]]]]]]]]]]]]]]]]]]]]}`
	h := newHub(t)
	require.NoError(t, h.granted.Grant(t.Context(), github))
	turn := h.turn(t, "Reply on the issue", true)
	ask32 := func(arguments string) error {
		return h.AskCall(t.Context(), "mira", turn.ID, ask.CallDraft{
			Connector: "github", Tool: "add_comment", Arguments: json.RawMessage(arguments),
		})
	}

	require.ErrorIs(t, ask32(nested(33)), ask.ErrCallLarge)
	require.ErrorIs(t, ask32(long), ask.ErrCallLarge)
	require.NoError(t, ask32(nested(32)))
	require.NoError(t, ask32(`{"a":"`+strings.Repeat("[{", 40)+`"}`), "brackets in a text nest nothing")
}

func TestAskCall_TellsEveryArgumentApart(t *testing.T) {
	h := newHub(t)
	require.NoError(t, h.granted.Grant(t.Context(), github))
	turn := h.turn(t, "Reply on the issue", true)
	require.NoError(t, h.AskCall(t.Context(), "mira", turn.ID, ask.CallDraft{
		Connector: "github", Tool: "add_comment",
		Arguments: json.RawMessage("{\"Body\":\"a\",\"body\":\"null\",\"state\":null,\"argument:x\":1," +
			"\"failed\":true,\"bad\":\"\xff\"}"),
	}))

	c := h.only(t)

	got := map[string]string{}
	for _, f := range c.Facts {
		got[f.Name] = f.Value
	}
	assert.Equal(t, "a", got["argument:Body"])
	assert.Equal(t, "null", got["argument:body"], "a text")
	assert.Equal(t, "null", got["json:state"], "no text")
	assert.Equal(t, "waiting", got["state"])
	assert.Equal(t, "1", got["json:argument:x"])
	assert.Equal(t, "true", got["json:failed"])
	assert.NotContains(t, got, "failed")
	assert.Equal(t, "\ufffd", got["argument:bad"])
	h.end(t, turn)
	require.NoError(t, h.press(t, c, card.AllowOnce))
	assert.Contains(t, h.world.calls[0], "\"bad\":\"\ufffd\"", "what was shown goes")
}

func TestAskCall_TakesACallWithNoArguments(t *testing.T) {
	h := newHub(t)
	require.NoError(t, h.granted.Grant(t.Context(), github))
	turn := h.turn(t, "List them", true)

	require.NoError(t, h.AskCall(t.Context(), "mira", turn.ID, ask.CallDraft{Connector: "github", Tool: "list"}))

	for _, f := range h.only(t).Facts {
		assert.NotContains(t, f.Name, ask.FactArgument)
	}
}

func TestCards_KeepsThatACallIsNotKnownAfterItsArgumentsGo(t *testing.T) {
	h, turn, c := asking(t)
	h.end(t, turn)
	h.world.outcome = ask.Outcome{Text: "no answer"}
	require.NoError(t, h.press(t, c, card.AllowOnce))
	h.ahead.Store(int64(8 * 24 * time.Hour))
	_, err := h.OpenCards(t.Context())
	require.NoError(t, err)
	h.ahead.Store(int64(40 * 24 * time.Hour))

	after := h.card(t, c.ID)

	assert.Equal(t, []card.Fact{{Name: "state", Value: "not_known"}}, after.Facts)
}

func TestAnswer_ACallSaidToHaveFailedIsToldApartFromOneNotAnswered(t *testing.T) {
	h, _, c := asking(t)
	require.NoError(t, h.press(t, c, card.AllowOnce))
	silent := h.only(t)
	assert.Empty(t, fact(silent, ask.FactFailed))

	h.world.outcome = ask.Outcome{Failed: true, Text: "half of it"}
	require.NoError(t, h.press(t, silent, card.SendAgain))

	said := h.only(t)
	assert.Equal(t, "true", fact(said, ask.FactFailed))
	assert.Equal(t, "half of it", fact(said, ask.FactReason))
	assert.Equal(t, "true", fact(h.only(t), ask.FactFailed), "and after it is read again")
}

func TestCards_SaysWhenACallThatNobodyAnsweredEnded(t *testing.T) {
	h, _, c := asking(t)
	assert.Nil(t, c.EndedAt)
	h.ahead.Store(int64(8 * 24 * time.Hour))

	ended := h.card(t, c.ID)

	require.NotNil(t, ended.EndedAt)
	assert.GreaterOrEqual(t, ended.EndedAt.Sub(ended.AskedAt), 7*24*time.Hour)
}

func TestAnswer_ACallNotSentAgainStaysNotKnownToBeDone(t *testing.T) {
	h, turn, c := asking(t)
	h.end(t, turn)
	h.world.outcome = ask.Outcome{Text: "no answer"}
	require.NoError(t, h.press(t, c, card.AllowOnce))
	h.world.outcome = ask.Outcome{NotSent: true, Text: "the keyring is locked"}
	require.NoError(t, h.press(t, h.only(t), card.SendAgain))
	require.Equal(t, "not_sent", fact(h.only(t), "state"))
	require.Equal(t, "true", fact(h.only(t), ask.FactDoubt))

	require.NoError(t, h.press(t, h.only(t), card.RejectOnce))

	h.deliver(t)
	next, ok := h.next(t)
	require.True(t, ok)
	assert.Contains(t, h.input(next.ID), "It is not known whether")
}

func TestUntold_ACallNotSentAgainThatLapsesIsNotKnownToBeDone(t *testing.T) {
	h, turn, c := asking(t)
	h.end(t, turn)
	h.world.outcome = ask.Outcome{Text: "no answer"}
	require.NoError(t, h.press(t, c, card.AllowOnce))
	h.world.outcome = ask.Outcome{NotSent: true}
	require.NoError(t, h.press(t, h.only(t), card.SendAgain))
	h.ahead.Store(int64(8 * 24 * time.Hour))

	next := h.turn(t, "How did it go?", true)

	assert.Contains(t, h.input(next.ID), "It is not known whether")
}

// The press of a card of garam's own tool does it, and no connector is
// called.
func TestAnswer_AnAllowedWriteOfGaramsOwnIsDoneByGaram(t *testing.T) {
	h := newHub(t)
	require.NoError(t, h.granted.Grant(t.Context(), github))
	turn := h.turn(t, "Merge it", true)
	require.NoError(t, h.AskCall(t.Context(), "mira", turn.ID, ask.CallDraft{
		Connector: "github", Tool: "merge_pull_request", Arguments: json.RawMessage(`{"number":7}`),
		Own: true, Repository: 100,
	}))
	h.end(t, turn)

	require.NoError(t, h.press(t, h.only(t), card.AllowOnce))

	assert.Equal(t, []string{`mira 100 merge_pull_request {"number":7}`}, h.world.own)
	assert.Empty(t, h.world.calls)
}
