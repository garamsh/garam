package remote_test

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/remote"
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
