package remote_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/remote"
	format "github.com/garamsh/garam/lib/remote"
)

func waits(key, bot, text string, also ...string) remote.Waiting {
	return remote.Waiting{Key: key, Kind: "held", Bot: bot, Text: text, Also: also, At: time.Now()}
}

func TestView_GivesWhatWaits(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		a.hub.bots[0].Space = &format.Space{Kind: format.SpacePersonal}
		// Long enough that no random ID holds it by chance.
		const message = "message-that-no-entry-is-named-by"
		one := waits("message:"+message, "mira", "the report")
		one.Chat = one.Bot
		one.Buttons = []format.Button{{Const: "0", Title: "Yes"}}
		a.hub.waiting = []remote.Waiting{one}
		a.hub.say("mira", "M0", "hello", true)

		seen := v.views()
		bot, chat := v.of("Mira")
		require.Len(t, seen.Entries, 1)
		given := seen.Entries[0]
		assert.Equal(t, format.WaitingEntry{
			ID: given.ID, Kind: "held", Bot: bot, Chat: chat, Space: &format.Space{Kind: format.SpacePersonal},
			Text: "the report", Buttons: []format.Button{{Const: "0", Title: "Yes"}}, At: given.At, State: "open",
		}, given, "no sender, and no device answers it")
		assert.Equal(t, &format.Space{Kind: format.SpacePersonal}, seen.Bots[0].Space)
		assert.Nil(t, seen.Bots[1].Space, "one that is not known is not guessed")
		require.NotNil(t, seen.EntriesTotal)
		assert.EqualValues(t, 1, *seen.EntriesTotal)
		assert.Contains(t, seen.Have, format.ItemRef{Kind: "card", ID: given.ID})
		assert.NotContains(t, given.ID, message)
		assert.Equal(t, given.ID, v.views().Entries[0].ID, "it is the same at each view")
	})
}

// An entry names no chat that the device was not given.
func TestView_NamesNoChatThatIsNotListed(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, _ *garam, a *pc, v *viewer) {
		one := waits("message:M1", "mira", "the report")
		one.Chat = one.Bot
		a.hub.waiting = []remote.Waiting{one}

		seen := v.views()

		require.Len(t, seen.Entries, 1)
		assert.Empty(t, seen.Chats)
		assert.Empty(t, seen.Entries[0].Chat)
	})
}

func TestView_TellsNothingOfABotThatIsNotShown(t *testing.T) {
	const mark = "HIDDENMARK"
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		a.hub.waiting = []remote.Waiting{
			waits("of", "noah", mark+" of it"),
			waits("to", "mira", mark+" to it", "noah"),
			waits("free", "mira", "free", "someone"),
		}
		require.Len(t, v.views().Entries, 3, "control")
		a.hub.hide("noah", true)
		from := len(g.sent)

		seen := v.views()

		require.Len(t, seen.Entries, 1)
		assert.Equal(t, "free", seen.Entries[0].Text)
		assert.EqualValues(t, 1, *seen.EntriesTotal)
		for _, raw := range v.opened(from) {
			assert.NotContains(t, raw, mark)
		}
	})
}

func TestView_BoundsWhatWaits(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		long := strings.Repeat("a", 5000)
		for i := range 60 {
			a.hub.waiting = append(a.hub.waiting, waits(fmt.Sprint(i), "mira", long))
		}
		a.hub.waiting[59] = waits("key", "mira", "the key is sk-ant-api03-"+strings.Repeat("A1b2", 24))
		a.hub.waiting[59].At = time.Now().Add(time.Hour)

		seen := v.views()

		require.Len(t, seen.Entries, 50)
		assert.EqualValues(t, 60, *seen.EntriesTotal)
		entries := 0
		for _, one := range seen.Have {
			if one.Kind == "card" {
				entries++
			}
		}
		assert.Equal(t, 60, entries, "what is not given now is not deleted")
		assert.NotContains(t, seen.Entries[0].Text, "sk-ant", "the latest first, and no secret")
		assert.Len(t, seen.Entries[1].Text, 4096)
		assert.EqualValues(t, 5000, seen.Entries[1].TextBytes)
		assert.False(t, seen.Entries[1].Here)
	})
}

// What waits and is no card is of the time in which it was made too: what
// a bot made before remote use, or without isolation, stays here.
func TestView_TellsNothingThatWasMadeWithoutIsolation(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		made := func(what string) {
			a.hub.set(func() { a.hub.waiting = append(a.hub.waiting, waits(what, "mira", what)) })
		}
		made("before remote use")
		later(time.Minute)
		a.turnOn(t)
		v := view(t, g, a, format.KindPhone)
		v.views()
		made("isolated")
		later(time.Minute)
		v.views()
		later(time.Minute)
		made("HIDDENMARK")
		later(time.Minute)
		a.hub.rerun("second", time.Now())
		made("isolated again")
		// Its words are of two bots, and of times of their own.
		var at []time.Time
		for _, one := range a.hub.waiting {
			at = append(at, one.At)
		}
		a.hub.set(func() {
			for name, title := range map[string]time.Time{"task of both": at[1], "task asked for in between": at[2]} {
				task := waits(name, "mira", name)
				task.Made = []remote.Made{{Bot: "noah", At: title}, {Bot: "mira", At: at[3]}}
				a.hub.waiting = append(a.hub.waiting, task)
			}
			last := waits("task of nobody here", "mira", "task of nobody here")
			last.Made = []remote.Made{{Bot: "gone", At: at[3]}}
			a.hub.waiting = append(a.hub.waiting, last)
		})
		later(time.Minute)
		from := len(g.sent)

		var told []string
		for _, one := range v.views().Entries {
			told = append(told, one.Text)
		}

		assert.ElementsMatch(t, []string{"isolated", "isolated again", "task of both"}, told)
		assert.NotContains(t, strings.Join(v.opened(from), "\n"), "HIDDENMARK")
	})
}
