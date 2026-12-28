package remote_test

import (
	"fmt"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/remote"
	"github.com/garamsh/garam/lib/errorx"
	format "github.com/garamsh/garam/lib/remote"
)

// holds has a word of v's wait at the PC, and answers its ID.
func (v *viewer) holds(bot, text string) format.RandomID {
	v.t.Helper()
	v.host.hub.set(func() { v.host.hub.refuseWrite = errorx.New(errorx.KindUnavailable, "away") })
	v.numbers[format.ClassKept]++
	word := v.word(format.SayChatWrite, write(bot, text))
	v.give(v.seal(format.ClassKept, v.numbers[format.ClassKept], word))
	require.Equal(v.t, format.OutcomeReceived, receiptOf(v.t, v.hears(), word.ID).Outcome)
	v.host.hub.set(func() { v.host.hub.refuseWrite = nil })
	require.Equal(v.t, 1, count(v.t, v.host, "SELECT count(*) FROM remote_said WHERE body = ?", text), "control")
	return word.ID
}

// What waits begins neither once this PC is another device or was turned
// off, nor is its text kept.
func TestWaiting_EndsWithTheDeviceAndWithRemoteUse(t *testing.T) {
	for name, end := range map[string]func(t *testing.T, a *pc, v *viewer){
		"forgotten":     func(t *testing.T, a *pc, _ *viewer) { require.NoError(t, a.Forget(t.Context())) },
		"turned off":    func(t *testing.T, a *pc, _ *viewer) { require.NoError(t, a.TurnOff(t.Context())) },
		"other removed": func(t *testing.T, a *pc, v *viewer) { require.NoError(t, a.Remove(t.Context(), v.ID())) },
		"list anew": func(t *testing.T, a *pc, _ *viewer) {
			require.NoError(t, a.TurnOn(t.Context(), remote.Begin{Name: a.name, Role: format.RoleBoth, Anew: true}))
		},
	} {
		t.Run(name, func(t *testing.T) {
			with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
				bot, _ := v.of("Mira")
				v.holds(bot, "WAITS")
				end(t, a, v)
				assert.Zero(t, count(t, a, "SELECT count(*) FROM remote_said WHERE body <> '' OR state = 'waiting'"))
				if name != "list anew" && name != "other removed" {
					require.NoError(t, a.TurnOn(t.Context(), remote.Begin{Name: a.name, Role: format.RoleBoth, Anew: name == "forgotten"}))
				}
				a.restart()
				assert.Empty(t, a.hub.wrote())
			})
		})
	}
}

func TestTurnOff_TellsWhatDidNotBegin(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		bot, _ := v.of("Mira")
		id := v.holds(bot, "WAITS")
		require.NoError(t, a.TurnOff(t.Context()))
		require.NoError(t, a.TurnOn(t.Context(), remote.Begin{Name: a.name, Role: format.RoleBoth}))
		synctest.Wait()
		heard := v.hears()
		at := slices.IndexFunc(heard, func(w format.Word) bool { return w.Name == format.SayErase })
		require.GreaterOrEqual(t, at, 0)
		assert.Equal(t, []format.RandomID{id}, read[format.EraseData](t, heard[at]).Undelivered)
	})
}

// Words that were told as received begin once they can, without another
// word or connection.
func TestWaiting_BeginsByItself(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		bot, _ := v.of("Mira")
		v.holds(bot, "WAITS")
		follows := g.counted("follow")
		later(time.Hour)
		require.Len(t, a.hub.wrote(), 1)
		assert.Equal(t, follows, g.counted("follow"), "on the same connection")
	})
}

// The owner says that words begin though one before them did not come.
func TestBeginWaiting_IsForThoseWordsAlone(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		bot, _ := v.of("Mira")
		for _, number := range []int64{2, 3} {
			v.give(v.seal(format.ClassKept, number, v.word(format.SayChatWrite, write(bot, fmt.Sprint("word ", number)))))
		}
		waiting, err := a.Waiting(t.Context())
		require.NoError(t, err)
		require.Len(t, waiting, 2)
		later(time.Hour)
		require.Empty(t, a.hub.wrote(), "control")
		require.NoError(t, a.BeginWaiting(t.Context(), waiting[1].Message))
		require.Len(t, a.hub.wrote(), 1)
		assert.Equal(t, "word 3", a.hub.wrote()[0].Text)

		a.hub.hide("mira", true)
		require.NoError(t, a.BeginWaiting(t.Context(), waiting[0].Message))
		assert.Len(t, a.hub.wrote(), 1, "not for a bot that is hidden")
	})
}

// A row stays only for what may still ask for it.
func TestSaid_IsForgottenOnceNothingComesOfIt(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		bot, chat := v.of("Mira")
		first := v.keeps(format.SayChatWrite, write(bot, "goes")).Message
		second := v.keeps(format.SayChatWrite, write(bot, "stays")).Message
		held := v.page(format.ChatGetData{Chat: v.chatOf("Mira").ID}).Change
		_ = chat
		a.hub.remove("mira", first)
		later(25 * time.Hour)
		assert.Zero(t, count(t, a, "SELECT count(*) FROM remote_said WHERE message = '"+first+"'"))
		assert.Equal(t, 1, count(t, a, "SELECT count(*) FROM remote_said WHERE message = '"+second+"'"))

		// A message that is gone is kept until the device was told of it.
		id := v.chatOf("Mira").ID
		page := v.page(format.ChatGetData{Chat: id, After: &held})
		assert.Equal(t, []string{first}, page.Gone)
		assert.Equal(t, 1, count(t, a, "SELECT count(*) FROM remote_items WHERE gone = 1"))
		assert.Empty(t, v.page(format.ChatGetData{Chat: id, After: &page.Change}).Gone)
		assert.Zero(t, count(t, a, "SELECT count(*) FROM remote_items WHERE gone = 1"))
		a.hub.say("mira", "M9", "next", false)
		assert.EqualValues(t, page.Change+1, v.chatOf("Mira").Change, "no number comes again")

		// What the device was told will not be done.
		v.holds(bot, "WAITS")
		require.NoError(t, a.TurnOff(t.Context()))
		require.NoError(t, a.TurnOn(t.Context(), remote.Begin{Name: a.name, Role: format.RoleBoth}))
		synctest.Wait()
		v.hears()
		require.Equal(t, 1, count(t, a, "SELECT count(*) FROM remote_said WHERE state = 'undelivered'"))
		v.keepsNothing(format.SayErased, format.ErasedData{Number: v.marks.Latest})
		assert.Zero(t, count(t, a, "SELECT count(*) FROM remote_said WHERE state = 'undelivered'"))
		v.holds(bot, "WAITS")
		require.NoError(t, a.Remove(t.Context(), v.ID()))
		later(25 * time.Hour)
		assert.Equal(t, 1, count(t, a, "SELECT count(*) FROM remote_said"), "the one that began")
	})
}

// The last row goes too: keeping none is forgetting all.
func TestSaid_TheLastIsForgottenToo(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, _ *garam, a *pc, v *viewer) {
		bot, _ := v.of("Mira")
		only := v.keeps(format.SayChatWrite, write(bot, "goes")).Message
		require.Equal(t, 1, count(t, a, "SELECT count(*) FROM remote_said"))
		a.hub.remove("mira", only)
		later(25 * time.Hour)
		assert.Zero(t, count(t, a, "SELECT count(*) FROM remote_said"))
	})
}

// What garam took is not given again with each new word, and once more
// where the device asks, though not as often as it likes.
func TestFlush_SendsWhatIsNew(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		bot, _ := v.of("Mira")
		kept := func(do func()) (numbers []int64) {
			from := len(g.sent)
			do()
			for _, head := range v.heads(from) {
				if head.Class == format.ClassKept {
					numbers = append(numbers, head.Number)
				}
			}
			return numbers
		}
		say := func(number int64) func() {
			word := v.word(format.SayChatWrite, write(bot, "x"))
			word.Received = 0
			return func() { v.give(v.seal(format.ClassKept, number, word)) }
		}
		assert.Equal(t, []int64{1}, kept(say(1)))
		assert.Equal(t, []int64{2}, kept(say(2)))
		resend := func(numbers ...int64) func() {
			v.numbers[format.ClassLive]++
			word := v.word(format.SayResend, format.ResendData{Numbers: numbers})
			word.Received = 0
			return func() { v.give(v.seal(format.ClassLive, v.numbers[format.ClassLive], word)) }
		}
		assert.Equal(t, []int64{2}, kept(resend(2)), "that one alone")
		assert.Empty(t, kept(resend(1)), "at once again")
		later(time.Minute)
		assert.Equal(t, []int64{1}, kept(resend(1)))
		assert.Equal(t, []int64{1, 2}, kept(a.restart), "each connection")
	})
}

// A device that lost its keys signs in anew before it is another one,
// since garam knows a sign-in as one device.
func TestClaim_ASignInIsOneDevice(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		a.turnOn(t)
		require.NoError(t, a.Forget(t.Context()))
		begin := remote.Begin{Name: a.name, Role: format.RoleBoth}
		assert.ErrorIs(t, a.TurnOn(t.Context(), begin), remote.ErrHasList)
		assert.Zero(t, g.counted("sign in"), "for nothing")

		// garam knows the sign-in as another device, and the PC does not.
		begin.Anew = true
		require.NoError(t, a.TurnOn(t.Context(), begin))
		synctest.Wait()
		require.True(t, a.status(t).Connected, "control")
		g.set(func() { g.claimed[a.relay.session] = format.Hash{1} })
		a.restart()
		assert.ErrorIs(t, a.status(t).Problem, remote.ErrClaimed)
		follows := g.counted("standing")
		later(time.Hour)
		assert.Equal(t, follows, g.counted("standing"), "only the person changes it")
	})
	around2(t, func(t *testing.T, g *garam, a, b *pc) {
		require.Zero(t, g.counted("sign in"), "control")
		require.NoError(t, b.Forget(t.Context()))
		approve(t, a, b)
		assert.Equal(t, 1, g.counted("sign in"))
		assert.True(t, b.status(t).Connected)
	})
}

// While garam has not said what else waited, nothing begins: a word that
// takes it back may be there.
func TestWaiting_WaitsForWhatElseCame(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		bot, _ := v.of("Mira")
		v.holds(bot, "WAITS")
		g.set(func() { g.answer["standing"] = func() error { return errorx.New(errorx.KindUnavailable, "away") } })
		a.hub.set(func() { a.hub.refuseWrite = errorx.New(errorx.KindUnavailable, "away") })
		a.restart()
		a.hub.set(func() { a.hub.refuseWrite = nil })
		later(3 * time.Hour)
		assert.Empty(t, a.hub.wrote())
		g.set(func() { delete(g.answer, "standing") })
		later(3 * time.Hour)
		assert.Len(t, a.hub.wrote(), 1)
	})
}
