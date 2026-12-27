package remote_test

import (
	"crypto/ecdh"
	"crypto/rand"
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/remote"
	"github.com/garamsh/garam/garam-desktop/internal/remote/sqlite"
	"github.com/garamsh/garam/lib/errorx"
	format "github.com/garamsh/garam/lib/remote"
)

const day = 24 * time.Hour

func count(t *testing.T, a *pc, query string, args ...any) int {
	t.Helper()
	var n int
	require.NoError(t, a.db.QueryRow(query, args...).Scan(&n))
	return n
}

// heads are those of what was sealed to it from an envelope on.
func (v *viewer) heads(from int) []format.Head {
	v.t.Helper()
	var all []format.Head
	for _, e := range v.g.sent[from:] {
		head, err := format.ReadHead(e)
		require.NoError(v.t, err)
		if head.To == v.ID() {
			all = append(all, head)
		}
	}
	return all
}

func write(bot, text string) format.ChatWriteData {
	return format.ChatWriteData{Bot: bot, Text: text, WrittenAt: 1}
}

// Whatever a caller read before, nothing is opened or sealed once remote
// use is off or stopped, or for a device that is not in use.
func TestSeal_LooksEachTimeWhetherItMay(t *testing.T) {
	with(t, format.KindBrowser, func(t *testing.T, g *garam, a *pc, v *viewer) {
		require.NoError(t, a.ServeWeb(t.Context(), true))
		v.views()
		word := v.word(format.SayAck, nil)
		e := v.seal(format.ClassLive, 50, v.word(format.SayViewGet, format.ViewGetData{}))
		from := len(g.sent)
		require.NoError(t, remote.SealTo(t.Context(), a.Service, v.ID(), word), "control")
		require.NoError(t, remote.OpenOf(t.Context(), a.Service, e), "control")
		require.Len(t, g.sent, from+1)

		require.NoError(t, a.TurnOff(t.Context()))
		assert.ErrorIs(t, remote.SealTo(t.Context(), a.Service, v.ID(), word), remote.ErrOff)
		assert.ErrorIs(t, remote.OpenOf(t.Context(), a.Service, e), remote.ErrOff)
		require.NoError(t, a.TurnOn(t.Context(), remote.Begin{Name: a.name, Role: format.RoleBoth}))
		_, err := a.db.Exec("UPDATE remote_use SET stopped = 'fork'")
		require.NoError(t, err)
		assert.ErrorIs(t, remote.SealTo(t.Context(), a.Service, v.ID(), word), remote.ErrStopped)
		assert.ErrorIs(t, remote.OpenOf(t.Context(), a.Service, e), remote.ErrStopped)
		_, err = a.db.Exec("UPDATE remote_use SET stopped = ''")
		require.NoError(t, err)
		a.restart()

		v.leave(t, g)
		synctest.Wait()
		assert.ErrorIs(t, remote.SealTo(t.Context(), a.Service, v.ID(), word), format.ErrDeviceUnknown)
		assert.Error(t, remote.OpenOf(t.Context(), a.Service, e))
	})
}

// Somebody else signed in, or nobody is, while the connection is open.
func TestAccountChanged_EndsTheConnection(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		a.turnOn(t)
		a.Wake()
		synctest.Wait()
		assert.Equal(t, 1, g.counted("follow"), "a wake ends nothing")
		a.AccountChanged()
		synctest.Wait()
		assert.Equal(t, 2, g.counted("follow"))
		g.set(func() {
			g.answer["standing"] = func() error { return errorx.New(errorx.KindUnauthenticated, "signed out") }
		})
		a.AccountChanged()
		synctest.Wait()
		assert.Zero(t, g.connected())
		assert.ErrorIs(t, a.status(t).Problem, remote.ErrSignedOut)
	})
}

// A stop for an entry covers no fork and lifts none, whichever comes
// first.
func TestStops_AreKeptApart(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		repository := sqlite.New(a.db)
		require.NoError(t, repository.StopBy(t.Context(), v.ID()))
		entry := a.status(t).Use
		assert.Equal(t, v.ID(), entry.By)
		second := newOther(t, format.KindPhone, "Second")
		require.NoError(t, repository.StopBy(t.Context(), second.ID()))
		assert.Equal(t, v.ID(), a.status(t).By, "the first to tell")

		require.NoError(t, repository.Go(t.Context(), remote.Use{Stopped: remote.StoppedEntry, By: second.ID()}))
		assert.Equal(t, entry, a.status(t).Use, "the stop that another brought about")

		require.NoError(t, repository.Stop(t.Context(), remote.StoppedFork))
		fork := a.status(t).Use
		assert.Equal(t, remote.StoppedFork, fork.Stopped)
		assert.Zero(t, fork.By)
		require.NoError(t, repository.StopBy(t.Context(), v.ID()))
		assert.Equal(t, fork, a.status(t).Use)
		require.NoError(t, repository.Go(t.Context(), entry))
		assert.Equal(t, fork, a.status(t).Use, "the person was not told of it")
		assert.ErrorIs(t, a.Remove(t.Context(), v.ID()), remote.ErrStopped)

		// It comes while the person is asked about another.
		require.NoError(t, repository.Go(t.Context(), fork))
		require.NoError(t, repository.StopBy(t.Context(), v.ID()))
		a.person.during = func() { assert.NoError(t, repository.Stop(t.Context(), remote.StoppedFork)) }
		require.NoError(t, a.GoOn(t.Context()))
		a.person.during = nil
		assert.Equal(t, remote.StoppedFork, a.status(t).Stopped)
		require.NoError(t, a.GoOn(t.Context()))
		assert.Empty(t, a.status(t).Stopped)
	})
}

// A list that parted is found as the person removes the device whose
// word stopped remote use.
func TestStops_AForkIsFoundWhileADeviceIsRemoved(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		entries := g.list.Entries()
		view(t, g, a, format.KindPhone)
		v.list = &format.Hash{1}
		v.give(v.seal(format.ClassLive, 1, v.word(format.SayViewGet, format.ViewGetData{})))
		require.Equal(t, remote.StoppedEntry, a.status(t).Stopped)
		first, err := format.ReadList(account, entries, nil)
		require.NoError(t, err)
		fork, err := first.SignRemove(v.ID(), time.Now().UnixMilli(), a.self(t), keyOf(t, a, "approval"))
		require.NoError(t, err)
		forked := append(slices.Clone(entries), fork)
		g.set(func() {
			g.place = &remote.Place{ID: g.list.ID(), Hash: format.PurposeListEntry.Hash(fork.Document), Sequence: int64(len(forked))}
			g.served = func(after int64) []format.Signed { return forked[after:] }
		})
		assert.ErrorIs(t, a.Remove(t.Context(), v.ID()), remote.ErrStopped)
		assert.Equal(t, remote.StoppedFork, a.status(t).Stopped)
	})
}

// A device knows of an entry before this PC was told of it.
func TestReceive_AnEntryThatIsNewIsFetched(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		second := view(t, g, a, format.KindPhone)
		removal, err := g.list.SignRemove(second.ID(), time.Now().UnixMilli(), v.ID(), v.approval)
		require.NoError(t, err)
		g.set(func() { require.NoError(t, g.list.Append(removal)) })
		assert.NotEmpty(t, v.asks(format.SayViewGet, format.ViewGetData{}))
		assert.Empty(t, a.status(t).Stopped)
		assert.Len(t, a.status(t).Devices, 2)
	})
}

// The PC first takes all that waited, then acts, then changes its key.
func TestConnect_ActsOnceAllThatWaitedIsKept(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		bot, _ := v.of("Mira")
		a.stop()
		later(6 * day)
		first := v.seal(format.ClassKept, 1, v.word(format.SayChatWrite, write(bot, "first")))
		v.give(first)
		v.give(v.seal(format.ClassKept, 2, v.word(format.SayChatWrite, write(bot, "second"))))
		later(2 * day)
		published := g.counted("publish")
		kept := g.counted("taken")
		var atWrite, atPublish []int
		a.hub.onWrite = func(remote.Words) error { atWrite = append(atWrite, g.counted("taken")-kept); return nil }
		g.set(func() {
			g.answer["publish"] = func() error { atPublish = append(atPublish, g.calls["taken"]-kept); return nil }
		})
		a.start()
		synctest.Wait()
		assert.Equal(t, []int{2, 2}, atWrite)
		require.Greater(t, g.counted("publish"), published)
		assert.Equal(t, 2, atPublish[0])
	})
}

// garam names the last number it has of each device, so that one that it
// never gave out is asked for.
func TestConnect_AsksForWhatGaramDidNotGive(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		bot, _ := v.of("Mira")
		dropped := v.seal(format.ClassKept, 1, v.word(format.SayChatWrite, write(bot, "x")))
		a.restart()
		assert.NotContains(t, v.names(), format.SayResend)
		g.set(func() { g.sent = append(g.sent, dropped) })
		a.restart()
		heard := v.hears()
		at := slices.IndexFunc(heard, func(w format.Word) bool { return w.Name == format.SayResend })
		require.GreaterOrEqual(t, at, 0)
		assert.Equal(t, []int64{1}, read[format.ResendData](t, heard[at]).Numbers)
	})
}

// Where the first of two could not be written, the second waits too. One
// that never can be is named as undelivered.
func TestWrite_KeepsItsOrderAndTellsWhatIsNotDone(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		bot, _ := v.of("Mira")
		a.hub.refuseWrite = errorx.New(errorx.KindUnavailable, "away")
		v.keeps(format.SayChatWrite, write(bot, "first"))
		v.keeps(format.SayChatWrite, write(bot, "second"))
		a.hub.refuseWrite = nil
		tries := 0
		a.hub.onWrite = func(remote.Words) error {
			if tries++; tries == 1 {
				return errorx.New(errorx.KindUnavailable, "away once more")
			}
			return nil
		}
		a.restart()
		assert.Empty(t, a.hub.wrote())
		a.restart()
		require.Len(t, a.hub.wrote(), 2)
		assert.Equal(t, "first", a.hub.wrote()[0].Text)

		a.hub.onWrite = func(remote.Words) error { return errorx.New(errorx.KindInvalidArgument, "never") }
		v.numbers[format.ClassKept]++
		word := v.word(format.SayChatWrite, write(bot, "third"))
		v.give(v.seal(format.ClassKept, v.numbers[format.ClassKept], word))
		heard := v.hears()
		at := slices.IndexFunc(heard, func(w format.Word) bool { return w.Name == format.SayErase })
		require.GreaterOrEqual(t, at, 0)
		assert.Equal(t, []format.RandomID{word.ID}, read[format.EraseData](t, heard[at]).Undelivered)
	})
}

// A key opens nothing once its 8 days are over, also where it is not
// deleted yet.
func TestReceive_AKeyIsOverBeforeItIsDeleted(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		bot, _ := v.of("Mira")
		later(7*day + time.Hour)
		turned := count(t, a, "SELECT max(replaced_at) FROM remote_receiving_keys")
		later(30 * time.Minute)
		a.restart()
		later(time.Until(time.UnixMilli(int64(turned))) + 8*day + 5*time.Minute)
		require.Equal(t, 1, count(t, a, "SELECT count(*) FROM remote_receiving_keys WHERE number = 1"), "it is still here")
		v.hears()
		v.give(v.sealTo(2, 1, v.word(format.SayChatWrite, write(bot, "late"))))
		assert.Contains(t, v.names(), format.SayResend)
		assert.Empty(t, a.hub.wrote())
	})
}

// What came too early stays at garam, and what is refused for good does
// not.
func TestReceive_GaramKeepsOnlyWhatMayStillBeTaken(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		bot, _ := v.of("Mira")
		self := a.self(t)
		v.at = time.Now().Add(20 * time.Minute).UnixMilli()
		v.give(v.seal(format.ClassKept, 1, v.word(format.SayChatWrite, write(bot, "early"))))
		v.at = 0
		assert.Len(t, g.waiting[self], 1)
		later(20 * time.Minute)
		a.restart()
		assert.Len(t, a.hub.wrote(), 1)
		assert.Empty(t, g.waiting[self])

		again := v.seal(format.ClassLatest, 1, v.word(format.SayOpened, nil))
		v.give(again)
		assert.Empty(t, g.waiting[self])
		v.give(again)
		assert.Empty(t, g.waiting[self], "its number was used")
	})
}

// A clock that was set back gives a browser no more time than garam's
// clock agreed with.
func TestBrowser_IsVoidByTheLatestTimeThatWasAgreed(t *testing.T) {
	with(t, format.KindBrowser, func(t *testing.T, g *garam, a *pc, v *viewer) {
		require.NoError(t, a.ServeWeb(t.Context(), true))
		later(31 * day)
		a.restart()
		a.ahead.Store(int64(-3 * day))
		v.at = time.Now().Add(-3 * day).UnixMilli()
		v.give(v.seal(format.ClassLive, 1, v.word(format.SayViewGet, format.ViewGetData{})))
		assert.Equal(t, 1, count(t, a, "SELECT void FROM remote_peers"))
	})
}

func TestBrowser_StaysVoidOnceItWas(t *testing.T) {
	with(t, format.KindBrowser, func(t *testing.T, g *garam, a *pc, v *viewer) {
		require.NoError(t, a.ServeWeb(t.Context(), true))
		a.ahead.Store(int64(31 * day))
		v.at = time.Now().Add(31 * day).UnixMilli()
		v.give(v.seal(format.ClassLive, 1, v.word(format.SayViewGet, format.ViewGetData{})))
		require.Equal(t, 1, count(t, a, "SELECT void FROM remote_peers"))
		a.ahead.Store(0)
		assert.True(t, a.status(t).Devices[1].Released, "released, whatever the agreed time says")
		_, err := a.db.Exec("UPDATE remote_peers SET sent_at = 0")
		require.NoError(t, err)
		v.at, v.read, v.numbers[format.ClassLive] = 0, len(g.sent), 1
		assert.Equal(t, format.ReasonReleased, v.refused(format.SayViewGet, format.ViewGetData{}))
	})
}

// An opened that garam held back counts from when it was said.
func TestBrowser_OpenedCountsFromItsOwnTime(t *testing.T) {
	with(t, format.KindBrowser, func(t *testing.T, g *garam, a *pc, v *viewer) {
		require.NoError(t, a.ServeWeb(t.Context(), true))
		opened := v.seal(format.ClassLatest, 1, v.word(format.SayOpened, nil))
		// The PC's key is as old, so that it still opens it.
		later(6 * day)
		v.give(opened)
		later(25 * day)
		assert.Equal(t, format.ReasonReleased, v.refused(format.SayViewGet, format.ViewGetData{}))
	})
}

// What garam does not take now waits here with its number and its end,
// and is sent at the next connection until it ended.
func TestFlush_KeepsWhatGaramRefused(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		bot, _ := v.of("Mira")
		v.hears()
		full := func() error { return remote.ErrBoxFull }
		g.set(func() { g.answer["send"] = full })
		word := v.word(format.SayChatWrite, write(bot, "x"))
		v.give(v.seal(format.ClassKept, 1, word))
		assert.Empty(t, v.hears())
		began := time.Now()
		g.set(func() { delete(g.answer, "send") })
		later(day)
		from := len(g.sent)
		a.restart()
		assert.Equal(t, format.OutcomeReceived, receiptOf(t, v.hears(), word.ID).Outcome)
		later(day)
		a.restart()
		ends := func(from int) (all []int64) {
			for _, head := range v.heads(from) {
				if head.Class == format.ClassKept {
					assert.EqualValues(t, 1, head.Number)
					all = append(all, head.Until)
				}
			}
			return all
		}
		sent := ends(from)
		require.Len(t, sent, 2)
		assert.Equal(t, sent[0], sent[1])
		assert.WithinDuration(t, began.Add(7*day), time.UnixMilli(sent[0]), time.Minute)

		later(time.Until(time.UnixMilli(sent[0])) + 2*time.Minute)
		from = len(g.sent)
		a.restart()
		assert.Empty(t, ends(from), "it ended")
		assert.Equal(t, 1, count(t, a, "SELECT count(*) FROM remote_outbox"))
		later(4 * time.Minute)
		a.restart()
		assert.Zero(t, count(t, a, "SELECT count(*) FROM remote_outbox"))
	})
}

// Each side says how far the other's words came and which of its own it
// still keeps, and keeps nothing that is settled.
func TestSettled_NumbersAreToldAndForgotten(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		bot, _ := v.of("Mira")
		v.keeps(format.SayChatWrite, write(bot, "x"))
		assert.Equal(t, 1, count(t, a, "SELECT count(*) FROM remote_outbox"))
		from := len(g.sent)
		v.views()
		assert.Zero(t, count(t, a, "SELECT count(*) FROM remote_outbox"))
		last := v.opened(from)
		assert.Contains(t, last[len(last)-1], `"received":1`)
		assert.Contains(t, last[len(last)-1], `"oldest":2`)
		assert.Equal(t, 1, count(t, a, "SELECT count(*) FROM remote_used"))
		later(7*day + 10*time.Minute)
		v.views()
		assert.Zero(t, count(t, a, "SELECT count(*) FROM remote_used"))
	})
}

// The head of a word that ended is no request of the device's.
func TestEnded_IsNoRequest(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		bot, _ := v.of("Mira")
		asked := count(t, a, "SELECT asked_at FROM remote_peers")
		require.NotZero(t, asked)
		lost := v.seal(format.ClassKept, 1, v.word(format.SayChatWrite, write(bot, "lost")))
		lost.Ciphertext = nil
		later(8 * day)
		g.set(func() { g.ended[a.self(t)] = []format.Envelope{lost} })
		a.restart()
		assert.Equal(t, 1, count(t, a, "SELECT through FROM remote_peers"))
		assert.Equal(t, asked, count(t, a, "SELECT asked_at FROM remote_peers"))
	})
}

// The clock was wrong as the last word to delete was sealed.
func TestSend_AnEraseOfAWrongClockIsSaidAgain(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		v.of("Noah")
		a.hub.hide("noah", true)
		a.restart()
		require.Contains(t, v.names(), format.SayErase)
		latest := func() (numbers []int64) {
			for _, head := range v.heads(0) {
				if head.Class == format.ClassLatest {
					numbers = append(numbers, head.Number)
				}
			}
			return numbers
		}
		before := latest()
		_, err := a.db.Exec("UPDATE remote_peers SET sent_at = sent_at + ?", (365 * day).Milliseconds())
		require.NoError(t, err)
		v.asks(format.SayViewGet, format.ViewGetData{})
		after := latest()
		require.Len(t, after, len(before)+1)
		assert.Greater(t, after[len(before)], slices.Max(before))
	})
}

// More than one word holds is told as all, and of the undelivered the
// newest 1,000.
func TestErase_ThatIsTooLongIsAll(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		v.views()
		id := v.ID()
		_, err := a.db.Exec("WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 2000) " +
			"INSERT INTO remote_erases (folder, device, kind, id) SELECT folder, device, 'chat', printf('AAAAAAAAAAAAAAAAAAAAAA%04d', i) FROM remote_peers, n")
		require.NoError(t, err)
		_, err = a.db.Exec("WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 1001) "+
			"INSERT INTO remote_said (message, device, name, number, word, bot, body, replies_to, state) SELECT 'm' || i, ?, '', i, randomblob(16), 'x', '', '', 'undelivered' FROM n", id[:])
		require.NoError(t, err)
		v.hears()
		a.restart()
		heard := v.hears()
		require.Len(t, heard, 1)
		data := read[format.EraseData](t, heard[0])
		assert.True(t, data.All)
		assert.Empty(t, data.Items)
		assert.Len(t, data.Undelivered, 1000)
	})
}

// Only a removal is confirmed to the others, and by a host alone.
func TestConfirmed_IsARemovalByAHost(t *testing.T) {
	for _, role := range []format.Role{format.RoleBoth, format.RoleViewer} {
		around(t, func(t *testing.T, g *garam, a *pc) {
			require.NoError(t, a.TurnOn(t.Context(), remote.Begin{Name: a.name, Role: role}))
			synctest.Wait()
			v := view(t, g, a, format.KindPhone)
			second := view(t, g, a, format.KindPhone)
			assert.NotContains(t, v.names(), format.SayListConfirmed)
			require.NoError(t, a.Remove(t.Context(), second.ID()))
			synctest.Wait()
			assert.Equal(t, role.Hosts(), slices.Contains(v.names(), format.SayListConfirmed))
			assert.Equal(t, role.Hosts(), len(v.asks(format.SayViewGet, format.ViewGetData{})) > 0, "a PC that is no host answers nothing")
		})
	}
}

// renew has the viewer take a new receiving key.
func (v *viewer) renew(sequence int64) format.Signed {
	v.t.Helper()
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	require.NoError(v.t, err)
	signed, err := format.KeyDocument{
		Account: account, At: time.Now().UnixMilli(), Device: v.ID(), Sequence: sequence,
		Keys: []format.ReceivingKey{{Key: key.PublicKey().Bytes(), Number: sequence, Suites: []int64{format.SuiteAES}}},
	}.Sign(v.identity)
	require.NoError(v.t, err)
	v.receiving, v.first = key, nil
	return signed
}

// A device that no longer has the key says so. What it missed is sealed
// anew, the last word to delete among it.
func TestResend_ToANewKey(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		bot, _ := v.of("Mira")
		a.hub.hide("noah", true)
		a.restart()
		word := v.word(format.SayChatWrite, write(bot, "x"))
		v.give(v.seal(format.ClassKept, 1, word))
		before := v.heads(0)
		resend := func(data format.ResendData) []format.Head {
			from := len(g.sent)
			v.numbers[format.ClassLive]++
			v.give(v.seal(format.ClassLive, v.numbers[format.ClassLive], v.word(format.SayResend, data)))
			return v.heads(from)
		}
		stranger := newOther(t, format.KindPhone, "Stranger")
		assert.Empty(t, resend(format.ResendData{OldKey: 1, KeyDocument: new(stranger.document(t, 2))}), "another's key")
		assert.Empty(t, resend(format.ResendData{OldKey: 1, KeyDocument: &v.KeyDocument}), "it would be asked for again and again")

		v.read = len(g.sent)
		document := v.renew(2)
		sent := resend(format.ResendData{OldKey: 1, KeyDocument: &document})
		require.Len(t, sent, 2)
		for _, head := range sent {
			assert.EqualValues(t, 2, head.Key)
		}
		var last int64
		for _, head := range before {
			if head.Class == format.ClassLatest {
				last = head.Number
			}
		}
		heard := v.hears()
		assert.Equal(t, format.OutcomeReceived, receiptOf(t, heard, word.ID).Outcome)
		assert.Equal(t, format.ClassLatest, sent[0].Class)
		assert.Greater(t, sent[0].Number, last)
		assert.Equal(t, format.SayErase, heard[0].Name)

		v.numbers[format.ClassKept] = 1
		v.keepsNothing(format.SayErased, format.ErasedData{Number: sent[0].Number})
		again := v.renew(3)
		for _, head := range resend(format.ResendData{OldKey: 2, KeyDocument: &again}) {
			assert.NotEqual(t, format.ClassLatest, head.Class, "it was carried out")
		}

		// A second new key within the minute has it sent all the same.
		v.give(v.seal(format.ClassKept, 3, v.word(format.SayChatWrite, write(bot, "y"))))
		later(time.Second)
		from := len(g.sent)
		newest := v.renew(4)
		ask := v.word(format.SayResend, format.ResendData{OldKey: 3, KeyDocument: &newest})
		ask.Received = 0
		v.numbers[format.ClassLive]++
		v.give(v.seal(format.ClassLive, v.numbers[format.ClassLive], ask))
		assert.True(t, slices.ContainsFunc(v.heads(from), func(h format.Head) bool { return h.Class == format.ClassKept && h.Key == 4 }))
	})
}

func TestResend_OfNumbers(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		bot, _ := v.of("Mira")
		word := v.word(format.SayChatWrite, write(bot, "x"))
		v.give(v.seal(format.ClassKept, 1, word))
		from := len(g.sent)
		v.numbers[format.ClassLive]++
		v.give(v.seal(format.ClassLive, v.numbers[format.ClassLive], v.word(format.SayResend, format.ResendData{Numbers: []int64{1}})))
		all := v.opened(from)
		require.Len(t, all, 1)
		raw, err := word.ID.MarshalText()
		require.NoError(t, err)
		assert.Contains(t, all[0], string(raw))
	})
}

func TestChats_FitTheWordsTheyAreSentIn(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		for i := range 700 {
			a.hub.bots = append(a.hub.bots, remote.Bot{ID: fmt.Sprint("bot", i), Name: strings.Repeat("n", 100)})
		}
		assert.Len(t, v.views().Bots, 702)
		assert.Greater(t, len(v.heads(0)), 1)

		for i := range 9 {
			a.hub.say("mira", fmt.Sprint("M", i), strings.Repeat(fmt.Sprint(i), 16000), false)
		}
		for i := range 60 {
			a.hub.say("noah", fmt.Sprint("N", i), "x", false)
		}
		_, chat := v.of("Mira")
		all, after := []string{}, int64(0)
		for more := true; more; {
			page := v.page(format.ChatGetData{Chat: chat, After: &after})
			require.NotEmpty(t, page.Items)
			all, after, more = append(all, texts(page)...), page.Change, page.More
		}
		require.Len(t, all, 9)
		for i, text := range all {
			assert.Equal(t, strings.Repeat(fmt.Sprint(i), 16000), text)
		}
		_, chat = v.of("Noah")
		assert.Len(t, v.page(format.ChatGetData{Chat: chat, Limit: 1000}).Items, 50)
		assert.Equal(t, format.ReasonWord, v.refused(format.SayChatGet, format.ChatGetData{Chat: chat, After: &after, Before: &after}))
	})
}

func TestRequests_ThatNameNoPlaceOrBotAreRefused(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		a.hub.say("mira", "M", "hello", false)
		_, chat := v.of("Mira")
		v.page(format.ChatGetData{Chat: chat})
		for _, from := range []int64{-1, 6, 1 << 40} {
			assert.Equal(t, format.ReasonWord, v.refused(format.SayMessageGet, format.MessageGetData{Chat: chat, Message: "M", From: from}))
		}
		bot, _ := v.of("Mira")
		assert.Equal(t, format.ReasonWord, v.keeps(format.SayChatWrite, write(bot, " \n")).Reason, "nothing is said")
		a.hub.say("mira", "M1", "not told yet", false)
		assert.Equal(t, format.ReasonUnknown, v.refused(format.SayMessageGet, format.MessageGetData{Chat: chat, Message: "M1"}))
		assert.Equal(t, format.ReasonUnknown, v.keeps(format.SayChatWrite, format.ChatWriteData{Bot: bot, Text: "x", RepliesTo: "M1", WrittenAt: 1}).Reason)
		assert.Equal(t, format.ReasonUnknown, v.keeps(format.SayChatWrite, write("mira", "x")).Reason, "by the PC's own name for it")
		assert.Equal(t, format.ReasonUnknown, v.refused(format.SayChatGet, format.ChatGetData{Chat: "mira"}))
		assert.Empty(t, a.hub.wrote())
	})
}

// A message that came and went before the device heard of it leaves no
// trace, and nothing is kept of how far it was told of a hidden bot.
func TestChats_TellNothingOfWhatIsNotTold(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		a.hub.say("noah", "N0", "x", false)
		_, chat := v.of("Noah")
		change := v.page(format.ChatGetData{Chat: chat}).Change
		a.hub.say("noah", "N1", "x", false)
		a.hub.remove("noah", "N1")
		page := v.page(format.ChatGetData{Chat: chat, After: &change})
		assert.Empty(t, page.Gone)
		assert.Equal(t, change, page.Change)
		a.hub.hide("noah", true)
		v.views()
		assert.Zero(t, count(t, a, "SELECT count(*) FROM remote_chats WHERE bot = 'noah'"))
		assert.Zero(t, count(t, a, "SELECT count(*) FROM remote_items WHERE bot = 'noah'"))
	})
}

// A part of a message counts as a message.
func TestBrowser_PartsCountToo(t *testing.T) {
	with(t, format.KindBrowser, func(t *testing.T, g *garam, a *pc, v *viewer) {
		require.NoError(t, a.ServeWeb(t.Context(), true))
		a.hub.say("mira", "M", "hello", false)
		_, chat := v.of("Mira")
		v.page(format.ChatGetData{Chat: chat})
		_, err := a.db.Exec("UPDATE remote_given SET messages = iif(rowid = 1, 499, 0)")
		require.NoError(t, err)
		ask := func() string {
			answers := v.asks(format.SayMessageGet, format.MessageGetData{Chat: chat, Message: "M"})
			require.Len(t, answers, 1)
			return answers[0].Name
		}
		assert.Equal(t, format.SayMessagePart, ask())
		assert.Equal(t, format.SayRefused, ask())
	})
}

// The clock was wrong as a word was sealed, which is noticed as what waits is sent at the next connection.
func TestFlush_AWordOfAWrongClockEndsByTheRightOne(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		bot, _ := v.of("Mira")
		v.keeps(format.SayChatWrite, write(bot, "x"))
		ahead := (365 * day).Milliseconds()
		_, err := a.db.Exec("UPDATE remote_peers SET sent_at = sent_at + ?", ahead)
		require.NoError(t, err)
		_, err = a.db.Exec("UPDATE remote_outbox SET until = until + ?", ahead)
		require.NoError(t, err)
		from := len(g.sent)
		a.restart()
		sent := v.heads(from)
		require.Len(t, sent, 1)
		assert.LessOrEqual(t, sent[0].Until, time.Now().Add(7*day+time.Second).UnixMilli())
	})
}

// Only a host says that it does not serve a request, and to a viewer.
func TestRefused_IsSaidByAHostToAViewerAlone(t *testing.T) {
	for _, one := range []struct {
		pc, other format.Role
		said      bool
	}{{format.RoleBoth, format.RoleBoth, true}, {format.RoleBoth, format.RoleHost, false}, {format.RoleViewer, format.RoleBoth, false}} {
		around(t, func(t *testing.T, g *garam, a *pc) {
			require.NoError(t, a.TurnOn(t.Context(), remote.Begin{Name: a.name, Role: one.pc}))
			synctest.Wait()
			v := viewAs(t, g, a, format.KindPC, one.other)
			taken, from := g.counted("taken"), len(g.sent)
			v.asks("files.get", nil)
			assert.Equal(t, one.said, len(v.heads(from)) > 0, "%v", one)
			assert.Greater(t, g.counted("taken"), taken)
		})
	}
}

// Another device's word stops remote use while one is removed.
func TestStops_StayAsAnotherDeviceIsRemoved(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		second := view(t, g, a, format.KindPhone)
		g.set(func() {
			g.after["append"] = func() error { return sqlite.New(a.db).StopBy(t.Context(), v.ID()) }
		})
		require.NoError(t, a.Remove(t.Context(), second.ID()))
		assert.Equal(t, remote.StoppedEntry, a.status(t).Stopped)
		assert.Equal(t, v.ID(), a.status(t).By)
	})
}

// A list that takes the place of another asks for a sign-in of now, by
// the person who confirmed it. Without one nothing changed.
func TestTurnOn_ANewListAsksForASignIn(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		a.turnOn(t)
		assert.Zero(t, g.counted("sign in"), "the first list asks for none")
		was, keys := a.self(t), a.ring.refs()
		begin := remote.Begin{Name: a.name, Role: format.RoleBoth, Anew: true}

		cancelled := errorx.New(errorx.KindCanceled, "the browser was closed")
		g.set(func() { g.answer["sign in"] = func() error { return cancelled } })
		assert.ErrorIs(t, a.TurnOn(t.Context(), begin), cancelled)
		assert.Zero(t, g.counted("begin")-1)

		g.set(func() {
			g.answer["sign in"] = nil
			g.answer["begin"] = func() error { return remote.ErrSignInAgain }
		})
		assert.ErrorIs(t, a.TurnOn(t.Context(), begin), remote.ErrSignInAgain)
		g.set(func() { delete(g.answer, "begin") })
		synctest.Wait()
		assert.Equal(t, was, a.self(t))
		assert.ElementsMatch(t, keys, a.ring.refs())
		assert.True(t, a.status(t).Connected)

		g.set(func() {
			g.answer["sign in"] = func() error { g.other = "grn:acc-2"; return nil }
		})
		assert.ErrorIs(t, a.TurnOn(t.Context(), begin), remote.ErrOtherAccount, "another person signed in")
		g.set(func() {
			g.other = ""
			g.answer["sign in"] = func() error {
				g.answer["standing"] = func() error { g.other = "grn:acc-2"; return nil }
				return nil
			}
		})
		assert.ErrorIs(t, a.TurnOn(t.Context(), begin), remote.ErrOtherAccount, "another person did after that")
		assert.Equal(t, 2, g.counted("begin"), "the first, and the one that was refused")
		g.set(func() { delete(g.answer, "sign in"); delete(g.answer, "standing"); g.other = "" })
		assert.Equal(t, was, a.self(t))

		require.NoError(t, a.TurnOn(t.Context(), begin))
		synctest.Wait()
		assert.NotEqual(t, was, a.self(t))
	})
}
