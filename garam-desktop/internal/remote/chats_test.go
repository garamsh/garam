package remote_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/remote"
	"github.com/garamsh/garam/lib/errorx"
	format "github.com/garamsh/garam/lib/remote"
)

// another gives Mira a second chat, with something said in each, and
// answers the IDs a device knows Mira, the first chat and the second
// by.
func another(t *testing.T, a *pc, v *viewer) (bot, first, second string) {
	t.Helper()
	a.hub.set(func() { a.hub.more = []remote.ChatRef{{ID: "aside", Bot: "mira"}} })
	a.hub.say("mira", "M0", "in the first", false)
	a.hub.say("aside", "A0", "in the second", false)
	all := v.views()
	bot, _ = v.of("Mira")
	require.Len(t, all.Chats, 2)
	for _, one := range all.Chats {
		assert.Equal(t, []string{bot}, one.Bots)
		switch texts(v.page(format.ChatGetData{Chat: one.ID}))[0] {
		case "in the first":
			first = one.ID
		case "in the second":
			second = one.ID
		}
	}
	require.NotEmpty(t, first)
	require.NotEmpty(t, second)
	for _, one := range all.Chats {
		assert.Equal(t, one.ID == second, one.Further, "what says which chat is the bot's first")
	}
	return bot, first, second
}

// [safety] What a device says to one chat goes into no other.
func TestChats_WordsGoIntoTheChatTheyNameAlone(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, _ *garam, a *pc, v *viewer) {
		bot, first, second := another(t, a, v)

		given := v.keeps(format.SayChatWrite, format.ChatWriteData{Chat: second, Text: "to the second", WrittenAt: 1})
		assert.Equal(t, second, given.Chat)
		assert.Equal(t, []string{"to the second", "in the second"}, texts(v.page(format.ChatGetData{Chat: second})))
		assert.Equal(t, []string{"in the first"}, texts(v.page(format.ChatGetData{Chat: first})))

		// The bot alone means its first chat.
		given = v.keeps(format.SayChatWrite, format.ChatWriteData{Bot: bot, Text: "to the bot", WrittenAt: 1})
		assert.Equal(t, first, given.Chat)

		wrote := a.hub.wrote()
		require.Len(t, wrote, 2)
		assert.Equal(t, []string{"aside", "mira"}, []string{wrote[0].Chat, wrote[0].Bot})
		assert.Equal(t, []string{"mira", "mira"}, []string{wrote[1].Chat, wrote[1].Bot})
	})
}

// [safety] A message of one chat is neither read nor answered through
// another.
func TestChats_TakeNothingOfAnother(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, _ *garam, a *pc, v *viewer) {
		_, first, second := another(t, a, v)

		// Control: both are taken through the message's own chat.
		v.page(format.ChatGetData{Chat: first})
		assert.Len(t, v.asks(format.SayMessageGet, format.MessageGetData{Chat: first, Message: "M0"}), 1)
		assert.Equal(t, format.ReasonUnknown, v.refused(format.SayMessageGet, format.MessageGetData{Chat: second, Message: "M0"}))
		reply := format.ChatWriteData{Chat: second, Text: "x", RepliesTo: "M0", WrittenAt: 1}
		assert.Equal(t, format.ReasonUnknown, v.keeps(format.SayChatWrite, reply).Reason)
		assert.Empty(t, a.hub.wrote())
		reply.Chat = first
		assert.Equal(t, format.OutcomeReceived, v.keeps(format.SayChatWrite, reply).Outcome)
	})
}

// A chat that is no more is erased from the devices, and its bot's
// other chats stay.
func TestChats_OneThatIsGoneIsErasedAlone(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		bot, first, second := another(t, a, v)

		a.hub.set(func() { a.hub.more = nil; delete(a.hub.said, "aside") })
		v.hears()
		seen := v.views()

		require.Len(t, seen.Chats, 1)
		assert.Equal(t, first, seen.Chats[0].ID)
		assert.Equal(t, format.ReasonUnknown, v.refused(format.SayChatGet, format.ChatGetData{Chat: second}))
		assert.Equal(t, []string{"in the first"}, texts(v.page(format.ChatGetData{Chat: first})))
		var erased []format.ItemRef
		for _, raw := range v.opened(0) {
			var word format.Word
			require.NoError(t, json.Unmarshal([]byte(raw), &word))
			if word.Name == format.SayErase {
				erased = append(erased, read[format.EraseData](t, word).Items...)
			}
		}
		assert.Contains(t, erased, format.ItemRef{Kind: "chat", ID: second})
		assert.False(t, slices.ContainsFunc(erased, func(one format.ItemRef) bool { return one.ID == first || one.ID == bot }))
	})
}

// [safety] A chat's name says what was said in it, so a device is told it
// where its bot was shown as it was given and it names no hidden bot.
func TestChats_ANameIsToldAsWhatWasSaidIs(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, _ *garam, a *pc, v *viewer) {
		another(t, a, v)
		// The first chat has no name, so it is titled by its bot.
		titles := func() []string {
			var all []string
			for _, one := range v.views().Chats {
				all = append(all, one.Title)
			}
			return all
		}
		names := func(second string) []string { return []string{"Mira", second} }
		a.hub.name("aside", "lunch")
		require.ElementsMatch(t, names("lunch"), titles(), "control")

		a.hub.name("aside", "ask Noah")
		require.ElementsMatch(t, names("ask Noah"), titles(), "control")
		a.hub.hide("noah", true)
		assert.ElementsMatch(t, names("Mira"), titles(), "it names a bot no device may know of")
		a.hub.hide("noah", false)

		a.hub.hide("mira", true)
		v.views()
		time.Sleep(time.Minute)
		a.hub.name("aside", "my secret plan")
		time.Sleep(time.Minute)
		a.hub.hide("mira", false)
		assert.ElementsMatch(t, names("Mira"), titles(), "it was given while the bot was not shown")

		time.Sleep(time.Minute)
		a.hub.name("aside", "supper")
		assert.ElementsMatch(t, names("supper"), titles())
	})
}

// asksIn is a bot asking a card in a turn of one of its chats.
func (h *hub) asksIn(bot, chat, key string) {
	h.say(chat, "turn of "+key, "do it", true)
	h.set(func() {
		h.cards = append(h.cards, remote.Waiting{
			Key: key, Kind: "choose", Bot: bot, Chat: chat, Turn: "turn of " + key, Under: "turn of " + key, Text: "Which " + key + "?",
			Buttons: []format.Button{{Const: "0", Title: "Yes"}, {Const: "1", Title: "No"}},
			At:      time.Now(), Digest: "digest of " + key,
		})
	})
}

// A work of one chat is on that chat and none of its bot's others, and is
// stopped as one of it.
func TestChats_WorksAreEachChatsOwn(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, _ *garam, a *pc, v *viewer) {
		_, first, second := another(t, a, v)
		a.hub.say("aside", "ask", "build it", true)
		a.hub.work(remote.Work{Message: "ask", Bot: "mira", Chat: "aside", Name: "Build", State: remote.WorkRunning, StartedAt: time.Now()})

		// The device is told of the message, and then of its work.
		page := v.page(format.ChatGetData{Chat: second})
		require.Len(t, page.Works, 1)
		assert.Equal(t, second, page.Works[0].Chat)
		require.NotNil(t, page.Items[0].Work)
		assert.Empty(t, v.page(format.ChatGetData{Chat: first}).Works)
		works := v.views().Works
		require.Len(t, works, 1)
		assert.Equal(t, second, works[0].Chat)
		assert.Equal(t, format.SayWorkStopped, v.asks(format.SayWorkStop, format.WorkStopData{Work: "ask"})[0].Name)

		a.hub.work(remote.Work{Message: "ask", Bot: "mira", Chat: "aside", State: "done", EndedAt: time.Now()})
		after := v.page(format.ChatGetData{Chat: second, After: &page.Change})
		require.NotEmpty(t, after.Items)
		assert.Equal(t, "done", after.Items[len(after.Items)-1].Work.State)
	})
}

// Each chat has its own unread, and a device that read one has not read
// another.
func TestChats_AreReadEachAlone(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, _ *garam, a *pc, v *viewer) {
		_, first, second := another(t, a, v)
		unread := func() map[string]int64 {
			by := map[string]int64{}
			for _, one := range v.views().Chats {
				by[one.ID] = one.Unread
			}
			return by
		}
		a.hub.say("aside", "A1", "more", false)
		page := v.page(format.ChatGetData{Chat: second})
		v.page(format.ChatGetData{Chat: first})
		require.Equal(t, map[string]int64{first: 1, second: 2}, unread())

		assert.Empty(t, v.asks(format.SayChatRead, format.ChatReadData{Chat: second, Place: page.Items[0].Place}))

		assert.Equal(t, map[string]int64{first: 1, second: 0}, unread())
	})
}

// A card asked in one chat is on its message there, closes there as it
// is answered, and is found again by a device that answers it late.
func TestChats_CardsAreEachChatsOwn(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, _ *garam, a *pc, v *viewer) {
		_, first, second := another(t, a, v)
		a.hub.asksIn("mira", "aside", "one")
		card := v.waits("Which one?")
		assert.Equal(t, second, card.Chat)
		opened := v.asks(format.SayChatOpen, format.ChatGetData{Chat: second})
		require.Len(t, opened, 1)
		assert.Equal(t, card, under(read[format.ChatPageData](t, opened[0]))["do it"])
		assert.Empty(t, under(v.page(format.ChatGetData{Chat: first})))

		receipt := v.keeps(format.SayCardAnswer, picks(card, "1"))
		assert.Equal(t, second, receipt.Chat)
		require.NotNil(t, receipt.Entry)
		assert.Equal(t, remote.EntryAnswered, receipt.Entry.State)
		var sent format.WaitingEntry
		for _, w := range v.later() {
			if w.Name == format.SayChatPage {
				sent = under(read[format.ChatPageData](t, w))["do it"]
			}
		}
		assert.Equal(t, remote.EntryAnswered, sent.State, "in the chat that is open")

		late := v.keeps(format.SayCardAnswer, picks(card, "0"))
		assert.Equal(t, format.ReasonChanged, late.Reason, "the card is found though it waits no more")
		assert.Len(t, a.hub.presses(), 1)
	})
}

// [safety] What waits for a chat that is deleted goes into none: its
// words are not delivered, and what is still to be said of it is not.
func TestChats_OneThatIsGoneTakesWhatWaitedForIt(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		_, _, second := another(t, a, v)
		a.hub.set(func() { a.hub.refuseWrite = errorx.New(errorx.KindUnavailable, "away") })
		v.give(v.seal(format.ClassKept, 1, v.word(format.SayChatWrite, format.ChatWriteData{Chat: second, Text: "to the second", WrittenAt: 1})))
		const names = "SELECT (SELECT count(*) FROM remote_outbox WHERE data LIKE '%' || ?1 || '%' AND name = 'receipt') + " +
			"(SELECT count(*) FROM remote_used WHERE receipt LIKE '%' || ?1 || '%')"
		require.Equal(t, 2, count(t, a, names, second), "control")
		require.Equal(t, 1, count(t, a, "SELECT count(*) FROM remote_said WHERE state = 'waiting'"), "control")

		a.hub.set(func() { a.hub.more = nil; delete(a.hub.said, "aside") })
		view(t, g, a, format.KindPhone).views()

		assert.Zero(t, count(t, a, names, second))
		assert.Equal(t, 1, count(t, a, "SELECT count(*) FROM remote_said WHERE state = 'undelivered' AND body = ''"))
		a.hub.set(func() { a.hub.refuseWrite = nil })
		later(time.Hour)
		assert.Empty(t, a.hub.wrote())
	})
}

// A chat that something was said in since the bots were looked at is
// told of at the next look.
func TestChats_OneNotYetNamedIsNotListed(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, _ *garam, a *pc, v *viewer) {
		another(t, a, v)
		a.hub.set(func() { a.hub.unshown = []remote.ChatRef{{ID: "just made", Bot: "mira"}} })
		a.hub.say("just made", "J0", "hello", false)

		chats := v.views().Chats

		assert.Len(t, chats, 2)
		for _, one := range chats {
			assert.NotEmpty(t, one.ID)
		}
	})
}

// [safety] A press that a card of any chat took is not taken back, also
// where this PC stopped before it kept that it was used.
func TestChats_APressOfAFurtherChatIsTooLateToTakeBack(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, _ *garam, a *pc, v *viewer) {
		another(t, a, v)
		a.hub.asksIn("mira", "aside", "one")
		took, free := v.word(format.SayCardAnswer, picks(v.waits("Which one?"), "0")), v.word(format.SayChatWrite, format.ChatWriteData{})
		a.hub.set(func() {
			a.hub.cards[0].State, a.hub.cards[0].Press = remote.EntryAnswered, fmt.Sprintf("%s %x", v.ID(), took.ID[:])
		})

		receipt := v.keeps(format.SayChatTakeBack, format.ChatTakeBackData{Sent: took.ID})

		assert.Equal(t, format.ReasonTooLate, receipt.Reason)
		assert.Equal(t, format.OutcomeTakenBack, v.keeps(format.SayChatTakeBack, format.ChatTakeBackData{Sent: free.ID}).Outcome, "control")
	})
}

// What waits for one chat holds nothing of its bot's others.
func TestChats_WordsThatWaitForOneHoldNoOtherChat(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, _ *garam, a *pc, v *viewer) {
		_, first, second := another(t, a, v)
		a.hub.set(func() {
			a.hub.onWrite = func(words remote.Words) error {
				if words.Chat == "aside" {
					return errorx.New(errorx.KindUnavailable, "away")
				}
				return nil
			}
		})

		for i, chat := range []string{second, first} {
			v.give(v.seal(format.ClassKept, int64(i+1), v.word(format.SayChatWrite, format.ChatWriteData{Chat: chat, Text: "hello", WrittenAt: 1})))
		}

		wrote := a.hub.wrote()
		require.Len(t, wrote, 1)
		assert.Equal(t, "mira", wrote[0].Chat)
	})
}
