package remote_test

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/remote"
	"github.com/garamsh/garam/garam-desktop/internal/remote/sqlite"
	"github.com/garamsh/garam/lib/errorx"
	format "github.com/garamsh/garam/lib/remote"
)

// farPC is the one other PC that b asks, once it said its lists.
func farPC(t *testing.T, b *pc) remote.Far {
	t.Helper()
	require.NoError(t, b.ShowFars(t.Context()))
	later(3 * time.Second)
	all, err := b.Fars(t.Context())
	require.NoError(t, err)
	require.Len(t, all, 1)
	return all[0]
}

func farBot(t *testing.T, of remote.Far, name string) (bot, chat string) {
	t.Helper()
	for _, one := range of.Bots {
		if one.Name == name {
			bot = one.ID
		}
	}
	require.NotEmpty(t, bot, "no bot %s", name)
	for _, one := range of.Chats {
		if len(one.Bots) == 1 && one.Bots[0] == bot {
			chat = one.ID
		}
	}
	return bot, chat
}

func opened(t *testing.T, b *pc, host format.Hash, chat string) remote.FarChat {
	t.Helper()
	_, err := b.OpenFar(t.Context(), host, chat, "")
	require.NoError(t, err)
	later(2 * time.Second)
	held, err := b.Held(t.Context(), host, chat, "")
	require.NoError(t, err)
	return held
}

func farTexts(items []format.Item) []string {
	var all []string
	for _, one := range items {
		if one.Text != nil {
			all = append(all, *one.Text)
		}
	}
	return all
}

func TestFar_AnotherPCsBotsAndChatsAreSeenAndWrittenTo(t *testing.T) {
	around2(t, func(t *testing.T, g *garam, a, b *pc) {
		a.hub.say("mira", "ask", "hello from the studio", true)
		host := farPC(t, b)
		assert.Equal(t, "Studio", host.Name)
		assert.True(t, host.On)
		assert.False(t, host.At.IsZero())
		_, chat := farBot(t, host, "Mira")
		held := opened(t, b, host.ID, chat)
		assert.Equal(t, []string{"hello from the studio"}, farTexts(held.Items))

		// What changes there comes while the chat is shown.
		a.hub.say("mira", "answer", "done", false)
		later(2 * time.Second)
		held, err := b.Held(t.Context(), host.ID, chat, "")
		require.NoError(t, err)
		assert.Equal(t, []string{"hello from the studio", "done"}, farTexts(held.Items))

		id, err := b.WriteFar(t.Context(), host.ID, chat, "", "from the laptop")
		require.NoError(t, err)
		later(3 * time.Second)
		require.Len(t, a.hub.wrote(), 1)
		assert.Equal(t, "from the laptop", a.hub.wrote()[0].Text)
		held = opened(t, b, host.ID, chat)
		assert.Contains(t, farTexts(held.Items), "from the laptop")
		require.NotNil(t, held.Items[len(held.Items)-1].SentID)
		assert.Equal(t, id, *held.Items[len(held.Items)-1].SentID)
		assert.Empty(t, held.Wrote)
	})
}

func TestFar_WhatIsSaidToAPCThatIsOffWaitsAndCanBeTakenBack(t *testing.T) {
	around2(t, func(t *testing.T, g *garam, a, b *pc) {
		a.hub.say("mira", "ask", "hello", true)
		host := farPC(t, b)
		_, chat := farBot(t, host, "Mira")
		opened(t, b, host.ID, chat)

		a.stop()
		later(time.Second)
		all, err := b.Fars(t.Context())
		require.NoError(t, err)
		assert.False(t, all[0].On)

		kept, err := b.WriteFar(t.Context(), host.ID, chat, "", "kept")
		require.NoError(t, err)
		taken, err := b.WriteFar(t.Context(), host.ID, chat, "", "not after all")
		require.NoError(t, err)
		require.NoError(t, b.TakeBackFar(t.Context(), host.ID, taken))
		held, err := b.Held(t.Context(), host.ID, chat, "")
		require.NoError(t, err)
		require.Len(t, held.Wrote, 2)
		assert.Equal(t, remote.WroteWaiting, held.Wrote[0].State)

		// They are kept across a run of this PC.
		b.restart()
		held, err = b.Held(t.Context(), host.ID, chat, "")
		require.NoError(t, err)
		require.Len(t, held.Wrote, 2)

		a.start()
		later(10 * time.Second)
		require.Len(t, a.hub.wrote(), 1)
		assert.Equal(t, "kept", a.hub.wrote()[0].Text)
		held = opened(t, b, host.ID, chat)
		require.Len(t, held.Wrote, 1)
		assert.Equal(t, taken, held.Wrote[0].ID)
		assert.Equal(t, remote.WroteTakenBack, held.Wrote[0].State)
		assert.NotEqual(t, kept, held.Wrote[0].ID)
	})
}

// What was read of another PC is memory of a sign-in, and goes with it.
func TestFar_WhatWasReadGoesWhenGaramEndsTheSignIn(t *testing.T) {
	around2(t, func(t *testing.T, g *garam, a, b *pc) {
		a.hub.say("mira", "ask", "secret of mira", true)
		host := farPC(t, b)
		_, chat := farBot(t, host, "Mira")
		require.NotEmpty(t, opened(t, b, host.ID, chat).Items)

		require.NoError(t, a.Remove(t.Context(), b.self(t)))
		later(time.Minute)

		require.ErrorIs(t, b.status(t).Problem, remote.ErrSignedOut)
		held, err := b.Held(t.Context(), host.ID, chat, "")
		require.NoError(t, err)
		assert.Empty(t, held.Items)
	})
}

func TestFar_WhatThatPCServesNoMoreIsDeletedHere(t *testing.T) {
	around2(t, func(t *testing.T, g *garam, a, b *pc) {
		a.hub.say("mira", "ask", "secret of mira", true)
		host := farPC(t, b)
		_, chat := farBot(t, host, "Mira")
		require.NotEmpty(t, opened(t, b, host.ID, chat).Items)

		a.hub.hide("mira", true)
		a.restart()
		later(10 * time.Second)

		all, err := b.Fars(t.Context())
		require.NoError(t, err)
		for _, one := range all[0].Bots {
			assert.NotEqual(t, "Mira", one.Name)
		}
		held, err := b.Held(t.Context(), host.ID, chat, "")
		require.NoError(t, err)
		assert.Empty(t, held.Items)
	})
}

func TestFar_AChatIsReadBackToItsStart(t *testing.T) {
	around2(t, func(t *testing.T, g *garam, a, b *pc) {
		for i := range 70 {
			a.hub.say("mira", fmt.Sprintf("M%d", i), fmt.Sprintf("mira %d", i), false)
		}
		long := strings.Repeat("x", 100000)
		a.hub.say("mira", "long", long, false)
		host := farPC(t, b)
		_, chat := farBot(t, host, "Mira")
		held := opened(t, b, host.ID, chat)
		require.True(t, held.Older)
		first := len(held.Items)

		require.NoError(t, b.OlderFar(t.Context(), host.ID, chat))
		later(2 * time.Second)
		held, err := b.Held(t.Context(), host.ID, chat, "")
		require.NoError(t, err)
		assert.False(t, held.Older)
		assert.Greater(t, len(held.Items), first)
		assert.Len(t, held.Items, 71)

		last := held.Items[len(held.Items)-1]
		require.Less(t, len(*last.Text), len(long))
		require.NoError(t, b.RestFar(t.Context(), host.ID, chat, last.ID))
		later(10 * time.Second)
		held, err = b.Held(t.Context(), host.ID, chat, "")
		require.NoError(t, err)
		assert.Equal(t, long, *held.Items[len(held.Items)-1].Text)
	})
}

func TestFar_NothingIsAskedWhileRemoteUseIsOff(t *testing.T) {
	around2(t, func(t *testing.T, g *garam, a, b *pc) {
		a.hub.say("mira", "ask", "hello", true)
		host := farPC(t, b)
		require.NotEmpty(t, host.Bots)
		require.NoError(t, b.TurnOff(t.Context()))
		_, err := b.Fars(t.Context())
		assert.ErrorIs(t, err, remote.ErrOff)
		_, err = b.WriteFar(t.Context(), host.ID, "", host.Bots[0].ID, "no")
		assert.ErrorIs(t, err, remote.ErrOff)
	})
}

// The screen reads what is held as it changes. Reading must ask for
// nothing: each view.open is answered by a view, which is a change.
func TestFar_AListThatShowsIsNotAskedForByItsOwnAnswers(t *testing.T) {
	around2(t, func(t *testing.T, g *garam, a, b *pc) {
		a.hub.say("mira", "ask", "hello", true)
		var screen *app.RemoteScreenService
		var reading sync.WaitGroup
		var changes atomic.Int64
		b.stop()
		b.changed = func() {
			changes.Add(1)
			if of := screen; of != nil {
				reading.Go(func() { _, _ = of.Fars(context.Background()) })
			}
		}
		b.start()
		screen = app.NewRemoteScreenService(b.Service)
		later(5 * time.Second)

		require.NoError(t, screen.ShowFars(t.Context()))
		later(5 * time.Second)
		require.Positive(t, changes.Load())
		sent, seen := g.counted("send"), changes.Load()
		later(30 * time.Second)
		assert.Equal(t, sent, g.counted("send"))
		assert.Equal(t, seen, changes.Load())
		reading.Wait()
	})
}

func TestFar_APCThatWasOnAlreadyIsSeenOn(t *testing.T) {
	around2(t, func(t *testing.T, g *garam, a, b *pc) {
		b.restart()
		later(5 * time.Second)
		assert.True(t, farPC(t, b).On)

		b.stop()
		a.stop()
		b.start()
		later(5 * time.Second)
		assert.False(t, farPC(t, b).On)
	})
}

func TestFar_ATextThatFitsNoWordIsRefusedAndHoldsUpNone(t *testing.T) {
	around2(t, func(t *testing.T, g *garam, a, b *pc) {
		a.hub.say("mira", "ask", "hello", true)
		host := farPC(t, b)
		_, chat := farBot(t, host, "Mira")

		_, err := b.WriteFar(t.Context(), host.ID, chat, "", strings.Repeat("a", format.MaxWord))
		require.ErrorIs(t, err, remote.ErrTooLong)
		held, err := b.Held(t.Context(), host.ID, chat, "")
		require.NoError(t, err)
		assert.Empty(t, held.Wrote)

		// One that was kept all the same is dropped, not waited for.
		repository := sqlite.New(b.db)
		devices, err := repository.Devices(t.Context(), remote.StateListed)
		require.NoError(t, err)
		require.NoError(t, repository.Queue(t.Context(), devices[0].Folder, host.ID, remote.Queued{
			ID: format.NewRandomID(), Name: format.SayChatWrite,
			Data: []byte(`{"chat":"c","text":"` + strings.Repeat("a", format.MaxWord) + `","writtenAt":1}`),
		}))
		_, err = b.WriteFar(t.Context(), host.ID, chat, "", "after it")
		require.NoError(t, err)
		later(3 * time.Second)
		require.Len(t, a.hub.wrote(), 1)
		assert.Equal(t, "after it", a.hub.wrote()[0].Text)
	})
}

func TestFar_WhatWillNotBeDoneAndHasNoChatIsKeptApartUntilForgotten(t *testing.T) {
	around2(t, func(t *testing.T, g *garam, a, b *pc) {
		a.hub.say("mira", "ask", "hello", true)
		host := farPC(t, b)
		_, chat := farBot(t, host, "Mira")
		opened(t, b, host.ID, chat)
		a.stop()
		later(time.Second)
		_, err := b.WriteFar(t.Context(), host.ID, chat, "", "for a bot that goes")
		require.NoError(t, err)

		a.hub.hide("mira", true)
		a.start()
		later(10 * time.Second)
		require.NoError(t, b.ShowFars(t.Context()))
		later(10 * time.Second)
		assert.Empty(t, a.hub.wrote())
		lost, err := b.Lost(t.Context())
		require.NoError(t, err)
		require.Len(t, lost, 1)
		assert.Equal(t, "for a bot that goes", lost[0].Text)
		assert.Equal(t, "Studio", lost[0].PC)

		require.NoError(t, b.ForgetLost(t.Context(), lost[0].ID))
		lost, err = b.Lost(t.Context())
		require.NoError(t, err)
		assert.Empty(t, lost)
	})
}

func TestFar_WhatWasSaidToABotNotBegunShowsAtThatBotAlone(t *testing.T) {
	around2(t, func(t *testing.T, g *garam, a, b *pc) {
		host := farPC(t, b)
		mira, _ := farBot(t, host, "Mira")
		noah, _ := farBot(t, host, "Noah")
		a.stop()
		later(time.Second)
		_, err := b.WriteFar(t.Context(), host.ID, "", mira, "first words")
		require.NoError(t, err)

		held, err := b.Held(t.Context(), host.ID, "", noah)
		require.NoError(t, err)
		assert.Empty(t, held.Wrote)
		held, err = b.Held(t.Context(), host.ID, "", mira)
		require.NoError(t, err)
		assert.Len(t, held.Wrote, 1)
	})
}

func TestFar_AWordEndsSevenDaysAfterItWasWritten(t *testing.T) {
	around2(t, func(t *testing.T, g *garam, a, b *pc) {
		a.hub.say("mira", "ask", "hello", true)
		host := farPC(t, b)
		_, chat := farBot(t, host, "Mira")
		// The second is not tried while the first does not go.
		g.set(func() {
			g.answer["send"] = func() error { return errorx.New(errorx.KindUnavailable, "no") }
		})
		for _, text := range []string{"one", "two"} {
			_, err := b.WriteFar(t.Context(), host.ID, chat, "", text)
			require.NoError(t, err)
		}
		a.stop()
		later(8 * 24 * time.Hour)
		g.set(func() { delete(g.answer, "send") })
		a.start()
		later(10 * time.Minute)
		assert.Empty(t, a.hub.wrote())

		kept := func() (n int) {
			require.NoError(t, b.db.QueryRow("SELECT count(*) FROM remote_wrote WHERE state = 'undelivered'").Scan(&n))
			return n
		}
		assert.Equal(t, 2, kept())
		later(9 * 24 * time.Hour)
		assert.Zero(t, kept(), "the text is deleted though nothing new is written")
	})
}

func TestFar_WhatWaitsForAPCThatLeftTheListIsKeptApart(t *testing.T) {
	around2(t, func(t *testing.T, g *garam, a, b *pc) {
		host := farPC(t, b)
		a.stop()
		later(time.Second)
		_, err := b.WriteFar(t.Context(), host.ID, "", "mira", "to a PC that goes")
		require.NoError(t, err)

		require.NoError(t, b.Remove(t.Context(), host.ID))
		later(10 * time.Second)
		lost, err := b.Lost(t.Context())
		require.NoError(t, err)
		require.Len(t, lost, 1)
		assert.Equal(t, "to a PC that goes", lost[0].Text)
		assert.Equal(t, "Studio", lost[0].PC)

		require.NoError(t, b.Forget(t.Context()))
		var n int
		require.NoError(t, b.db.QueryRow("SELECT count(*) FROM remote_wrote").Scan(&n))
		assert.Zero(t, n)
	})
}

func TestFar_ACardAnsweredInTheChatClosesAmongWhatWaitsToo(t *testing.T) {
	around2(t, func(t *testing.T, g *garam, a, b *pc) {
		a.hub.asks("mira", "one")
		host := farPC(t, b)
		_, chat := farBot(t, host, "Mira")
		require.Len(t, host.Entries, 1)
		card := opened(t, b, host.ID, chat).Items[0].Card
		require.NotNil(t, card)
		assert.Equal(t, host.Entries[0].ID, card.ID)

		require.NoError(t, b.AnswerFar(t.Context(), host.ID, card.ID, card.Digest, "1"))
		later(3 * time.Second)

		require.Len(t, a.hub.presses(), 1)
		held, err := b.Held(t.Context(), host.ID, chat, "")
		require.NoError(t, err)
		assert.Equal(t, remote.EntryAnswered, held.Items[0].Card.State)
		assert.Empty(t, farPC(t, b).Entries)
	})
}
