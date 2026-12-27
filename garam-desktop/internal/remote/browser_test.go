package remote_test

import (
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/remote"
	format "github.com/garamsh/garam/lib/remote"
)

func (v *viewer) opens() {
	v.t.Helper()
	v.numbers[format.ClassLatest]++
	v.give(v.seal(format.ClassLatest, v.numbers[format.ClassLatest], v.word(format.SayOpened, nil)))
}

// A PC that was off for longer reads the opened that waited before it
// judges, also where another word of the browser came before it.
func TestBrowser_IsJudgedOnceAllThatWaitedCame(t *testing.T) {
	for _, opened := range []bool{true, false} {
		with(t, format.KindBrowser, func(t *testing.T, g *garam, a *pc, v *viewer) {
			require.NoError(t, a.ServeWeb(t.Context(), true))
			bot, _ := v.of("Mira")
			a.stop()
			later(28 * day)
			// The PC's key is as old and is taken all the same.
			_, err := a.db.Exec("UPDATE remote_receiving_keys SET made_at = made_at + ?", (28 * day).Milliseconds())
			require.NoError(t, err)
			word := v.word(format.SayChatWrite, write(bot, "hello"))
			v.give(v.seal(format.ClassKept, 1, word))
			if opened {
				v.opens()
			}
			later(3 * day)
			a.start()
			synctest.Wait()
			assert.Equal(t, opened, len(a.hub.wrote()) == 1)
			assert.Equal(t, !opened, count(t, a, "SELECT void FROM remote_peers") == 1)
			receipt := receiptOf(t, v.hears(), word.ID)
			if opened {
				assert.Equal(t, format.OutcomeReceived, receipt.Outcome)
			} else {
				assert.Equal(t, format.ReasonReleased, receipt.Reason)
			}
		})
	}
}

// Once the web is off, or the browser's time over, what waited of it does
// not begin and it is told nothing but that.
func TestBrowser_ThatIsServedNoMoreIsToldNothingElse(t *testing.T) {
	for name, end := range map[string]func(t *testing.T, a *pc){
		"web off": func(t *testing.T, a *pc) { require.NoError(t, a.ServeWeb(t.Context(), false)) },
		"void": func(t *testing.T, a *pc) {
			_, err := a.db.Exec("UPDATE remote_peers SET void = 1")
			require.NoError(t, err)
		},
	} {
		t.Run(name, func(t *testing.T) {
			with(t, format.KindBrowser, func(t *testing.T, g *garam, a *pc, v *viewer) {
				phone := view(t, g, a, format.KindPhone)
				require.NoError(t, a.ServeWeb(t.Context(), true))
				bot, _ := v.of("Mira")
				g.set(func() { g.answer["send"] = func() error { return remote.ErrBoxFull } })
				v.give(v.seal(format.ClassKept, 2, v.word(format.SayChatWrite, write(bot, "waits"))))
				g.set(func() { delete(g.answer, "send") })
				v.hears()
				waiting, err := a.Waiting(t.Context())
				require.NoError(t, err)
				require.Len(t, waiting, 1)
				end(t, a)
				require.NoError(t, a.BeginWaiting(t.Context(), waiting[0].Message))
				from := len(g.sent)
				require.NoError(t, a.Remove(t.Context(), phone.ID()))
				later(time.Hour)
				a.restart()
				assert.Empty(t, a.hub.wrote())
				reason := map[string]format.Reason{"web off": format.ReasonWebOff, "void": format.ReasonReleased}[name]
				assert.Equal(t, reason, v.refused(format.SayViewGet, format.ViewGetData{}))
				v.numbers[format.ClassKept] = 2
				assert.Equal(t, reason, v.keeps(format.SayChatWrite, write(bot, "more")).Reason)
				all := strings.Join(v.opened(from), "\n")
				assert.NotContains(t, all, format.SayListConfirmed)
				assert.NotContains(t, all, `"received","`)
				assert.NotContains(t, all, `"outcome":"received"`)
				assert.Equal(t, name == "web off", strings.Contains(all, `"`+format.SayErase+`"`), "what waited will not be done")
			})
		})
	}
}

// The word that takes back goes out though a receipt before it does not.
func TestFlush_GoesOnPastWhatABrowserIsNotSent(t *testing.T) {
	with(t, format.KindBrowser, func(t *testing.T, g *garam, a *pc, v *viewer) {
		require.NoError(t, a.ServeWeb(t.Context(), true))
		mira, _ := v.of("Mira")
		noah, _ := v.of("Noah")
		g.set(func() { g.answer["send"] = func() error { return remote.ErrBoxFull } })
		for i, bot := range []string{mira, noah} {
			v.give(v.seal(format.ClassKept, int64(i+1), v.word(format.SayChatWrite, write(bot, "x"))))
		}
		g.set(func() { delete(g.answer, "send") })
		later(6 * time.Minute)
		from := len(g.sent)
		a.hub.hide("noah", true)
		later(time.Hour)
		var numbers []int64
		for _, head := range v.heads(from) {
			if head.Class == format.ClassKept {
				numbers = append(numbers, head.Number)
			}
		}
		assert.Equal(t, []int64{2}, numbers)
	})
}

// The last message of a chat in the list counts as given, once.
func TestBrowser_TheLastMessageCountsToo(t *testing.T) {
	with(t, format.KindBrowser, func(t *testing.T, g *garam, a *pc, v *viewer) {
		require.NoError(t, a.ServeWeb(t.Context(), true))
		a.hub.say("mira", "M0", "one", false)
		v.views()
		v.views()
		assert.Equal(t, 1, count(t, a, "SELECT sum(messages) FROM remote_given"))
		_, err := a.db.Exec("UPDATE remote_given SET messages = 500")
		require.NoError(t, err)
		assert.Equal(t, "one", v.views().Chats[0].Last.Text, "it has that one")
		a.hub.say("mira", "M1", "two", false)
		listed := v.views().Chats[0]
		assert.Nil(t, listed.Last)
		assert.EqualValues(t, 2, listed.Unread)
	})
}

// Each list the PC is in serves browsers only once the person says so.
func TestServeWeb_IsOfOneDevice(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		assert.ErrorIs(t, a.ServeWeb(t.Context(), true), remote.ErrOff, "it is not left out in silence")
		require.NoError(t, a.ServeWeb(t.Context(), false))
		a.turnOn(t)
		require.NoError(t, a.ServeWeb(t.Context(), true))
		require.True(t, a.status(t).Web)
		require.NoError(t, a.TurnOn(t.Context(), remote.Begin{Name: a.name, Role: format.RoleBoth, Anew: true}))
		assert.False(t, a.status(t).Web, "a new list")
		require.NoError(t, a.ServeWeb(t.Context(), true))
		require.NoError(t, a.Forget(t.Context()))
		assert.False(t, a.status(t).Web)
	})
}
