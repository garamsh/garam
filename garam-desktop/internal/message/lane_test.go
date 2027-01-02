package message_test

import (
	"context"
	"errors"
	"testing"
	"time"

	v1alpha1 "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/message/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

// sideLane begins another chat with mira by body and gives it a lane of
// its own, as a chat with a side Bot has. Nothing is delivered yet.
func (h *hub) sideLane(t *testing.T, body string) message.Message {
	t.Helper()
	m := h.beginChat(t, body)
	db, err := store.Open(t.Context(), h.path)
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()
	_, err = db.ExecContext(t.Context(), "UPDATE chats SET side_bot = 'mira-2' WHERE id = ?", m.Chat)
	require.NoError(t, err)
	_, err = db.ExecContext(t.Context(), "UPDATE tasks SET lane = 'mira-2' WHERE message = ?", m.ID)
	require.NoError(t, err)
	return m
}

// twoLanes is a hub whose bot has a chat with a lane beside its first.
func twoLanes(t *testing.T) *hub {
	t.Helper()
	h := team(t)
	h.isolated, h.apart = true, true
	h.makeChats(t)
	return h
}

func (h *hub) givenIDs(ms ...message.Message) []bool {
	all := make([]bool, len(ms))
	for i, m := range ms {
		_, all[i] = h.given(m.ID)
	}
	return all
}

func TestDeliver_EachLaneHasItsOwnTurn(t *testing.T) {
	h := twoLanes(t)
	first := h.send(t, "one")
	side := h.sideLane(t, "beside")
	later := h.send(t, "two")

	h.deliver(t)

	assert.Equal(t, []bool{true, true, false}, h.givenIDs(first, side, later), "one chat's words go in order")
	turns, err := h.Turns(t.Context(), "mira")
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{first.ID, side.ID, later.ID}, turns)

	require.NoError(t, h.api.FinishMessage("mira-2", side.ID, v1alpha1.OutcomeDone, "done beside"))
	replies := h.deliver(t)

	require.Len(t, replies, 1, "the side chat answers while the first still works")
	assert.Equal(t, side.ID, replies[0].RepliedTo)
	assert.Equal(t, []bool{false}, h.givenIDs(later))

	require.NoError(t, h.api.FinishMessage("mira", first.ID, v1alpha1.OutcomeDone, ""))
	h.deliver(t)
	h.deliver(t)

	assert.Equal(t, []bool{true}, h.givenIDs(later))
}

// [safety] What one chat's turn does is recorded as that turn's alone,
// and its marks stay with it.
func TestSend_IsOfTheTurnItCameFrom(t *testing.T) {
	h := twoLanes(t)
	first := h.send(t, "one")
	side := h.sideLane(t, "beside")
	behind := h.send(t, "two")
	h.deliver(t)
	require.NoError(t, h.MarkTurn(t.Context(), "mira", first.ID, message.MarkAway))

	marked, err := h.act(t, first, message.KindMail, participant.OwnerID, "from the first", "")
	require.NoError(t, err)
	clean, err := h.act(t, side, message.KindMail, participant.OwnerID, "from beside", "")
	require.NoError(t, err)

	assert.Equal(t, first.ID, marked.Turn)
	assert.True(t, marked.Marks.Away())
	assert.Equal(t, side.ID, clean.Turn)
	assert.False(t, clean.Marks.Away())
	_, ok, err := h.InHandIn(t.Context(), "mira", behind.ID)
	require.NoError(t, err)
	assert.False(t, ok, "one that waits behind its lane's turn is not in hand")
	_, err = h.ReachInTask(t.Context(), "mira", behind.ID, participant.OwnerID)
	assert.ErrorIs(t, err, message.ErrNoTask)
	_, err = h.ReachInTask(t.Context(), "mira", side.ID, participant.OwnerID)
	assert.NoError(t, err)
}

// [safety] No lane is given a task while the bot's isolation is switched.
func TestHoldTurns_HoldsEveryLane(t *testing.T) {
	h := twoLanes(t)
	first := h.send(t, "one")
	side := h.sideLane(t, "beside")
	release := h.HoldTurns([]string{"mira"})

	h.deliver(t)
	h.deliver(t)

	assert.Equal(t, []bool{false, false}, h.givenIDs(first, side))

	release()
	h.deliver(t)

	assert.Equal(t, []bool{true, true}, h.givenIDs(first, side))
}

// Given work is the first chat's, so another lane's turn and words hold
// none of it up.
func TestMayBeginGiven_LooksAtTheFirstChatAlone(t *testing.T) {
	h := twoLanes(t)
	h.sideLane(t, "beside")

	may, err := h.MayBeginGiven(t.Context(), "mira", time.Time{})
	require.NoError(t, err)
	assert.True(t, may, "while another lane waits")

	h.deliver(t)
	may, err = h.MayBeginGiven(t.Context(), "mira", time.Time{})
	require.NoError(t, err)
	assert.True(t, may, "while another lane works")

	h.send(t, "one")
	h.deliver(t)
	may, err = h.MayBeginGiven(t.Context(), "mira", time.Time{})
	require.NoError(t, err)
	assert.False(t, may, "while the first works")
}

// into sends body to the chat of m.
func (h *hub) into(t *testing.T, m message.Message, body string, byItself bool) message.Message {
	t.Helper()
	sent, err := h.Send(t.Context(), message.Draft{
		Kind: message.KindChat, Sender: participant.OwnerID, Recipient: "mira", Chat: m.Chat, Body: body,
		Own: !byItself, ByItself: byItself,
	})
	require.NoError(t, err)
	return sent
}

// A head that waits lets a later task of its own lane go, and of no
// other, whose turn is in hand.
func TestDeliver_AWaitingHeadGivesOfItsOwnLaneAlone(t *testing.T) {
	h := twoLanes(t)
	side := h.sideLane(t, "beside")
	h.deliver(t)
	behind := h.into(t, side, "more", false)
	_, err := h.Send(t.Context(), message.Draft{
		Kind: message.KindChat, Sender: participant.OwnerID, Recipient: "mira", Body: "by an automation",
		ByItself: true, Automation: "payments",
	})
	require.NoError(t, err)
	h.onKey, h.givenKey = false, true

	h.deliver(t)

	assert.Equal(t, []bool{false}, h.givenIDs(behind))
}

// Given work of one lane goes before what that lane began by itself, and
// before nothing of another.
func TestDeliver_GivenWorkHoldsItsOwnLaneAlone(t *testing.T) {
	h := twoLanes(t)
	side := h.sideLane(t, "beside")
	h.deliver(t) // the side lane works
	h.startGiven(t, "answered", message.GivenWork{Calls: []string{"call-1"}, Owners: true, AskedIn: side.ID})
	first := h.into(t, message.Message{Chat: "mira"}, "look", true)

	h.deliver(t)

	assert.Equal(t, []bool{true}, h.givenIDs(first), "the first chat waits on no other lane")
}

func TestDeliver_GivenWorkOfTheFirstLaneHoldsNoSideLane(t *testing.T) {
	h := twoLanes(t)
	side := h.sideLane(t, "beside")
	h.deliver(t)
	require.NoError(t, h.api.FinishMessage("mira-2", side.ID, v1alpha1.OutcomeDone, ""))
	h.deliver(t)
	h.send(t, "one")
	h.deliver(t) // the first lane works
	h.startGiven(t, "g1", aTask)
	beside := h.into(t, side, "by itself", true)

	h.deliver(t)

	assert.Equal(t, []bool{true}, h.givenIDs(beside))
}

// [safety] A task being given as the isolation switch begins is given
// before HoldTurns returns.
func TestHoldTurns_WaitsForATaskBeingGiven(t *testing.T) {
	h := twoLanes(t)
	m := h.send(t, "one")
	entered, leave := make(chan struct{}), make(chan struct{})
	h.giving = func() {
		close(entered)
		<-leave
	}
	delivered := make(chan error, 1)
	go func() {
		_, err := h.Deliver(context.Background())
		delivered <- err
	}()
	<-entered

	held := make(chan struct{})
	go func() {
		h.HoldTurns([]string{"mira"})
		close(held)
	}()

	select {
	case <-held:
		require.Fail(t, "held while a task was being given")
	case <-time.After(200 * time.Millisecond):
	}
	close(leave)
	require.NoError(t, <-delivered)
	<-held
	_, given := h.given(m.ID)
	assert.True(t, given)
}

func TestUnbegunGiven_AnswersThatOfEveryLane(t *testing.T) {
	h := twoLanes(t)
	side := h.sideLane(t, "beside")
	h.deliver(t)
	require.NoError(t, h.api.FinishMessage("mira-2", side.ID, v1alpha1.OutcomeDone, ""))
	h.deliver(t)
	h.startGiven(t, "answered", message.GivenWork{Calls: []string{"call-1"}, Owners: true, AskedIn: side.ID})
	h.deliver(t)

	unbegun, err := h.UnbegunGiven(t.Context(), "mira")

	require.NoError(t, err)
	require.Len(t, unbegun, 1)
	assert.Equal(t, "answered", unbegun[0].Turn)
}

// A bot whose chats do not run apart has them take turns in its lane.
func TestDeliver_ChatsThatDoNotRunApartTakeTurnsAsTheBot(t *testing.T) {
	h := twoLanes(t)
	h.apart = false
	first := h.send(t, "one")
	side := h.beginChat(t, "beside")

	h.deliver(t)
	h.deliver(t)

	assert.Equal(t, []bool{true, false}, h.givenIDs(first, side))

	require.NoError(t, h.api.FinishMessage("mira", first.ID, v1alpha1.OutcomeDone, ""))
	h.deliver(t)
	h.deliver(t)

	assert.Equal(t, []bool{true}, h.givenIDs(side))
	require.NoError(t, h.api.FinishMessage("mira", side.ID, v1alpha1.OutcomeDone, "done"))
	require.Len(t, h.deliver(t), 1)
}

// [safety] A turn's calls are of the Bot it was given to alone.
func TestCaller_IsTheBotOfTheTurnsOwnLane(t *testing.T) {
	h := twoLanes(t)
	first := h.send(t, "one")
	side := h.sideLane(t, "beside")
	h.deliver(t)
	other := h.beginChat(t, "third")
	h.deliver(t)
	sides, err := h.ChatSides(t.Context())
	require.NoError(t, err)
	require.Len(t, sides["mira"], 2)
	third := sides["mira"][0]
	if third == "mira-2" {
		third = sides["mira"][1]
	}

	bot, err := h.Caller(t.Context(), "mira-2", side.ID)
	require.NoError(t, err)
	assert.Equal(t, "mira", bot)
	bot, err = h.Caller(t.Context(), "mira", first.ID)
	require.NoError(t, err)
	assert.Equal(t, "mira", bot)

	for name, call := range map[string][2]string{
		"the first chat's turn": {"mira-2", first.ID},
		"another chat's turn":   {"mira-2", other.ID},
		"a chat's turn, as bot": {"mira", side.ID},
		"no turn, of a chat":    {"mira-2", ""},
		"an unknown turn":       {third, "none"},
	} {
		_, err := h.Caller(t.Context(), call[0], call[1])
		assert.ErrorIs(t, err, message.ErrNoTask, name)
	}
}

// [safety] A deleted chat takes its side Bot with it, and one whose side
// Bot was not made yet left nothing behind.
func TestDeleteChat_TakesTheChatsSideBot(t *testing.T) {
	h := twoLanes(t)
	side := h.sideLane(t, "beside")

	deleted, err := h.DeleteChat(t.Context(), side.Chat)

	require.NoError(t, err)
	assert.False(t, deleted.BotRemoved)
	assert.Equal(t, []string{"mira-2"}, h.gone)
}

// [safety] The owner is told an engine keeps records only of what stays: what
// a side Bot keeps goes with it, and stays where its removal fails.
func TestDeleteChat_SaysAnEngineKeepsWhatStaysOfTheChat(t *testing.T) {
	for name, tc := range map[string]struct {
		ungone error
		want   string
	}{
		"the side Bot went":   {nil, ""},
		"the side Bot stayed": {errors.New("unreachable"), "codex"},
	} {
		t.Run(name, func(t *testing.T) {
			h, side := restingChat(t)
			h.keptBy, h.ungone = "codex", tc.ungone

			deleted, err := h.DeleteChat(t.Context(), side.Chat)

			require.NoError(t, err)
			assert.Equal(t, tc.want, deleted.KeptBy)
		})
	}
}

// [safety] A chat's words wait for its turn that still runs as the bot.
func TestDeliver_AChatIsNotInTwoLanesAtOnce(t *testing.T) {
	h := twoLanes(t)
	h.apart = false
	side := h.beginChat(t, "beside")
	h.deliver(t)
	h.deliver(t)
	require.Equal(t, []bool{true}, h.givenIDs(side))

	h.apart = true
	more := h.into(t, side, "more", false)
	h.deliver(t)

	assert.Equal(t, []bool{false}, h.givenIDs(more))

	require.NoError(t, h.api.FinishMessage("mira", side.ID, v1alpha1.OutcomeDone, ""))
	h.deliver(t)
	h.deliver(t)

	assert.Equal(t, []bool{true}, h.givenIDs(more))
}

// [safety] A turn the side Bot holds, which a run that ended did not
// record, is not ended by writing that Bot anew.
func TestDeliver_KeepsATurnTheSideBotHoldsAlready(t *testing.T) {
	h := twoLanes(t)
	side := h.sideLane(t, "beside")
	h.deliver(t)
	db, err := store.Open(t.Context(), h.path)
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()
	_, err = db.ExecContext(t.Context(), "UPDATE tasks SET state = 'pending' WHERE message = ?", side.ID)
	require.NoError(t, err)
	require.NoError(t, place.New(nil).SetSoul(t.Context(), "mira", "another soul"))

	h.deliver(t)
	require.NoError(t, h.api.FinishMessage("mira-2", side.ID, v1alpha1.OutcomeDone, "done beside"))
	replies := h.deliver(t)

	require.Len(t, replies, 1)
	assert.Equal(t, "done beside", replies[0].Body)
}

// A chat whose secrets cannot be read now says why it waits.
func TestDeliver_AChatSaysItWaitsForTheKeys(t *testing.T) {
	h := twoLanes(t)
	h.locked = true
	side := h.sideLane(t, "beside")

	h.deliver(t)

	db, err := store.Open(t.Context(), h.path)
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()
	var reason string
	require.NoError(t, db.QueryRowContext(t.Context(), "SELECT reason FROM tasks WHERE message = ?", side.ID).Scan(&reason))
	assert.Equal(t, message.ReasonModelKeysUnlisted, reason)
	assert.Equal(t, []bool{false}, h.givenIDs(side))
}

// [safety] A chat written in while its deletion goes stays, and so does
// its side Bot.
func TestDeleteChat_KeepsTheSideBotOfAChatWrittenInSince(t *testing.T) {
	h := twoLanes(t)
	side := h.sideLane(t, "beside")
	h.deliver(t)
	require.NoError(t, h.api.FinishMessage("mira-2", side.ID, v1alpha1.OutcomeDone, ""))
	h.deliver(t)
	h.forgetting = func() {
		h.forgetting = nil
		h.into(t, side, "while it goes", false)
	}
	h.keptBy = "codex"

	deleted, err := h.DeleteChat(t.Context(), side.Chat)

	require.NoError(t, err)
	assert.Empty(t, h.gone)
	assert.Equal(t, "codex", deleted.KeptBy, "what stays with the side Bot")
}

// restingChat is a further chat with a side Bot whose one turn is over.
func restingChat(t *testing.T) (*hub, message.Message) {
	t.Helper()
	h := twoLanes(t)
	side := h.sideLane(t, "beside")
	h.deliver(t)
	require.NoError(t, h.api.FinishMessage("mira-2", side.ID, v1alpha1.OutcomeDone, ""))
	h.deliver(t)
	return h, side
}

func TestDeliver_StopsTheSideBotOfAChatThatHadNoTurnForTenMinutes(t *testing.T) {
	h, side := restingChat(t)

	h.later = 9 * time.Minute
	h.deliver(t)
	assert.Empty(t, h.rests)

	h.later = 11 * time.Minute
	h.deliver(t)
	h.deliver(t)
	assert.Equal(t, []string{"mira-2"}, h.rests, "once for one rest")

	next := h.into(t, side, "again", false)
	h.deliver(t)
	require.NoError(t, h.api.FinishMessage("mira-2", next.ID, v1alpha1.OutcomeDone, ""))
	h.deliver(t)
	h.later = 22 * time.Minute
	h.deliver(t)
	assert.Len(t, h.rests, 2, "and again once it rested after its next turn")
}

func TestDeliver_AsksAgainOfASideBotWhereSomethingStillRuns(t *testing.T) {
	h, _ := restingChat(t)
	h.later, h.atWork = 11*time.Minute, true

	h.deliver(t)
	h.deliver(t)

	assert.Len(t, h.rests, 2)
}

// [safety] A chat that something of its own waits on keeps its side Bot.
// [safety] A side Bot is stopped only where nothing else holds its lane.
func TestDeliver_StopsNoSideBotWhoseLaneIsHeld(t *testing.T) {
	h, side := restingChat(t)
	h.forgetting = func() {
		h.forgetting = nil
		h.later = 11 * time.Minute
		h.deliver(t)
	}

	_, err := h.DeleteChat(t.Context(), side.Chat)

	require.NoError(t, err)
	assert.Empty(t, h.rests)
}

func TestDeliver_KeepsTheSideBotOfAChatThatSomethingWaitsOn(t *testing.T) {
	for name, holds := range map[string]string{
		"a turn to come": "UPDATE tasks SET state = 'pending', reason = '' WHERE message = ?1",
		"an open card": "INSERT INTO cards (id, bot, task, kind, message, choices, facts, effect, revision, state, asked_at, chat) " +
			"SELECT 'c1', 'mira', ?1, 'ask', '', '[]', '[]', x'', '1', 'open', 0, chat FROM messages WHERE id = ?1",
		"a wait": "INSERT INTO wake_events (bot, sender, ref, due, chat) " +
			"SELECT 'mira', 'mira', 'w1', 4102444800000, chat FROM messages WHERE id = ?1",
	} {
		t.Run(name, func(t *testing.T) {
			h, side := restingChat(t)
			db, err := store.Open(t.Context(), h.path)
			require.NoError(t, err)
			defer func() { require.NoError(t, db.Close()) }()
			_, err = db.ExecContext(t.Context(), holds, side.ID)
			require.NoError(t, err)
			kept, err := sqlite.New(db).RestingChats(t.Context(), h.now().Add(time.Hour))

			require.NoError(t, err)
			assert.Empty(t, kept)
		})
	}
}
