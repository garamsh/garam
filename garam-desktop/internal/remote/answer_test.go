package remote_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/remote"
	"github.com/garamsh/garam/lib/errorx"
	format "github.com/garamsh/garam/lib/remote"
)

// asks has a bot ask with a choice in the owner's chat.
func (h *hub) asks(bot, key string) {
	h.say(bot, "turn of "+key, "do it", true)
	h.set(func() {
		h.cards = append(h.cards, remote.Waiting{
			Key: key, Kind: "choose", Bot: bot, InChat: true, Turn: "turn of " + key, Under: "turn of " + key, Text: "Which " + key + "?",
			Buttons: []format.Button{{Const: "0", Title: "Yes"}, {Const: "1", Title: "No"}},
			At:      time.Now(), Digest: "digest of " + key,
		})
	})
}

func (h *hub) presses() []remote.Press {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.pressed)
}

// waits is the entry of a card that the device was given.
func (v *viewer) waits(text string) format.WaitingEntry {
	v.t.Helper()
	entries := v.views().Entries
	at := slices.IndexFunc(entries, func(e format.WaitingEntry) bool { return e.Text == text })
	require.GreaterOrEqual(v.t, at, 0, "%s is among %v", text, entries)
	return entries[at]
}

func picks(e format.WaitingEntry, pick string) format.CardAnswerData {
	return format.CardAnswerData{Card: e.ID, Digest: e.Digest, Action: "accept", Pick: pick}
}

func TestAnswer_IsGivenOnceAndTellsHowTheCardStands(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		a.hub.asks("mira", "one")
		_, chat := v.of("Mira")
		card := v.waits("Which one?")
		require.True(t, card.Here)
		word := v.word(format.SayCardAnswer, picks(card, "1"))
		sealed := v.seal(format.ClassKept, 1, word)

		v.give(sealed)

		receipt := receiptOf(t, v.hears(), word.ID)
		assert.Equal(t, format.OutcomeReceived, receipt.Outcome)
		assert.Equal(t, chat, receipt.Chat)
		require.NotNil(t, receipt.Entry)
		assert.Equal(t, card.ID, receipt.Entry.ID)
		assert.Equal(t, remote.EntryAnswered, receipt.Entry.State)
		assert.False(t, receipt.Entry.Here)
		require.NotNil(t, receipt.Entry.Answer)
		assert.Equal(t, "1", receipt.Entry.Answer.Pick)
		assert.Equal(t, "My phone", receipt.Entry.Answer.Device)
		require.Len(t, a.hub.presses(), 1)
		assert.Equal(t, "one", a.hub.presses()[0].Card, "the hub's own name of it")
		assert.Empty(t, v.views().Entries, "it waits no more")

		v.give(sealed)
		v.numbers[format.ClassKept] = 1
		again := v.keeps(format.SayCardAnswer, picks(card, "0"))
		assert.Equal(t, format.ReasonChanged, again.Reason, "another press of the same card")
		assert.Equal(t, "1", again.Entry.Answer.Pick, "the first stands")
		assert.Len(t, a.hub.presses(), 1)
	})
}

// The app ended after the card was answered and before the receipt was
// stored: garam gives the answer again.
func TestAnswer_ThatWasGivenBeforeACrashIsReceived(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		a.hub.asks("mira", "one")
		card := v.waits("Which one?")
		word := v.word(format.SayCardAnswer, picks(card, "0"))
		a.hub.set(func() {
			a.hub.onAnswer = func(press remote.Press) error {
				a.hub.pressed = append(a.hub.pressed, press)
				a.hub.settle(0, press)
				return remote.ErrCardChanged
			}
		})

		v.give(v.seal(format.ClassKept, 1, word))
		first := receiptOf(t, v.hears(), word.ID)
		require.Equal(t, format.ReasonChanged, first.Reason, "control: the hub is asked once")
		_, err := a.db.Exec("DELETE FROM remote_used")
		require.NoError(t, err)
		_, err = a.db.Exec("UPDATE remote_peers SET through = 0, known = 0")
		require.NoError(t, err)
		v.give(v.seal(format.ClassKept, 1, word))

		assert.Equal(t, format.OutcomeReceived, receiptOf(t, v.hears(), word.ID).Outcome)
		assert.Len(t, a.hub.presses(), 1)
	})
}

func TestAnswer_IsRefusedWhereTheCardIsNotAsShown(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		a.hub.asks("mira", "one")
		a.hub.asks("mira", "two")
		one, two := v.waits("Which one?"), v.waits("Which two?")

		other := picks(one, "0")
		other.Digest = two.Digest
		assert.Equal(t, format.ReasonChanged, v.keeps(format.SayCardAnswer, other).Reason, "the digest of another card")

		a.hub.set(func() { a.hub.cards[0].Digest, a.hub.cards[0].Text = "anew", "Which now?" })
		changed := v.keeps(format.SayCardAnswer, picks(one, "0"))
		assert.Equal(t, format.ReasonChanged, changed.Reason)
		assert.Equal(t, "Which now?", changed.Entry.Text, "the new card")
		assert.True(t, changed.Entry.Here)

		a.hub.set(func() { a.hub.settle(1, remote.Press{Action: "accept", Pick: "1"}) })
		done := v.keeps(format.SayCardAnswer, picks(two, "0"))
		assert.Equal(t, format.ReasonChanged, done.Reason)
		assert.Equal(t, "1", done.Entry.Answer.Pick, "what was answered on the PC")
		assert.Empty(t, done.Entry.Answer.Device)

		a.hub.set(func() { a.hub.cards[1].State = remote.EntryWithdrawn })
		assert.Equal(t, remote.EntryWithdrawn, v.keeps(format.SayCardAnswer, picks(two, "0")).Entry.State)
		assert.Empty(t, a.hub.presses())
		assert.Equal(t, format.OutcomeReceived, v.keeps(format.SayCardAnswer, picks(v.waits("Which now?"), "0")).Outcome, "control")
	})
}

// Only a choice that the device was given whole is answered there.
func TestAnswer_IsOfAChoiceThatWasShownWhole(t *testing.T) {
	for name, change := range map[string]func(*remote.Waiting){
		"choose":       func(*remote.Waiting) {},
		"contact":      func(w *remote.Waiting) { w.Kind = "contact" },
		"send":         func(w *remote.Waiting) { w.Kind = "send" },
		"skill":        func(w *remote.Waiting) { w.Kind = "skill" },
		"connector":    func(w *remote.Waiting) { w.Kind = "connector" },
		"long text":    func(w *remote.Waiting) { w.Text = strings.Repeat("a", 5000) },
		"long label":   func(w *remote.Waiting) { w.Buttons[0].Title = strings.Repeat("a", 5000) },
		"secret text":  func(w *remote.Waiting) { w.Text += " AKIA" + strings.Repeat("Q", 16) },
		"secret label": func(w *remote.Waiting) { w.Buttons[0].Title = "AKIA" + strings.Repeat("Q", 16) },
		"many buttons": func(w *remote.Waiting) { w.Buttons = make([]format.Button, 17) },
	} {
		t.Run(name, func(t *testing.T) {
			with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
				a.hub.asks("mira", "one")
				a.hub.set(func() { change(&a.hub.cards[0]) })
				card := v.views().Entries[0]
				receipt := v.keeps(format.SayCardAnswer, format.CardAnswerData{
					Card: card.ID, Digest: "digest of one", Action: "accept", Words: "both",
				})
				if name == "choose" || name == "contact" {
					assert.True(t, card.Here)
					assert.Equal(t, format.OutcomeReceived, receipt.Outcome)
					assert.Equal(t, "both", a.hub.presses()[0].Words)
					return
				}
				assert.Equal(t, name == "send", card.Here, "a send is approved instead")
				assert.Equal(t, format.ReasonAnswerOnHost, receipt.Reason)
				assert.Empty(t, a.hub.presses())
			})
		})
	}
}

// What a bot that is not shown asked is a card that never was, also where
// the device had its ID, and so is what was asked while it was not shown.
func TestAnswer_OfABotThatIsNotShownIsUnknown(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		a.hub.asks("noah", "one")
		card := v.waits("Which one?")
		never := v.keeps(format.SayCardAnswer, format.CardAnswerData{Card: "never", Digest: "x", Action: "decline"})

		a.hub.hide("noah", true)
		assert.Equal(t, never, v.keeps(format.SayCardAnswer, picks(card, "0")))
		assert.Empty(t, v.views().Entries)

		a.hub.asks("noah", "two")
		a.hub.hide("noah", false)
		require.Empty(t, v.views().Entries, "what was asked meanwhile stays here")
		a.hub.asks("noah", "three")
		entries := v.views().Entries
		require.Len(t, entries, 1)
		assert.Equal(t, "Which three?", entries[0].Text)
		assert.Empty(t, a.hub.presses())
	})
}

// A turn that began isolated may go on without isolation where the daemon
// starts again between two looks: a card it makes then stays here.
func TestAnswer_OfACardMadeWithoutIsolationIsUnknown(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		a.hub.asks("mira", "one")
		require.True(t, v.waits("Which one?").Here, "control")
		later(time.Minute)
		a.hub.set(func() { a.hub.cards[0].At = time.Now() })
		later(time.Minute)
		a.hub.rerun("second", time.Now())
		later(time.Minute)
		assert.Empty(t, v.views().Entries)
		a.hub.set(func() { a.hub.cards[0].At = time.Now() })
		later(time.Minute)
		assert.Len(t, v.views().Entries, 1, "made isolated again")
	})
}

func TestAnswer_OfferingABotThatIsNotShownIsUnknown(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		a.hub.asks("mira", "one")
		a.hub.set(func() { a.hub.cards[0].Kind, a.hub.cards[0].Also = "contact", []string{"noah"} })
		card := v.waits("Which one?")
		a.hub.hide("noah", true)
		assert.Equal(t, format.ReasonUnknown, v.keeps(format.SayCardAnswer, picks(card, "0")).Reason)
		assert.Empty(t, a.hub.presses())
	})
}

// A receipt that waits says nothing of a bot that is shown no more.
func TestAnswer_ItsReceiptIsTakenBackWithTheBot(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		a.hub.asks("noah", "one")
		card := v.waits("Which one?")
		word := v.word(format.SayCardAnswer, picks(card, "0"))
		v.give(v.seal(format.ClassKept, 1, word))
		require.Equal(t, 2, count(t, a, "SELECT (SELECT count(*) FROM remote_outbox WHERE data LIKE '%Which one?%') + "+
			"(SELECT count(*) FROM remote_used WHERE receipt LIKE '%Which one?%')"), "control")
		a.hub.hide("noah", true)
		view(t, g, a, format.KindPhone).views()
		assert.Zero(t, count(t, a, "SELECT (SELECT count(*) FROM remote_outbox WHERE data LIKE '%Which one?%') + "+
			"(SELECT count(*) FROM remote_used WHERE receipt LIKE '%Which one?%')"))
	})
}

// The same holds for whom a card offers.
func TestAnswer_ItsReceiptIsTakenBackWithWhomItOffers(t *testing.T) {
	const kept = "SELECT (SELECT count(*) FROM remote_outbox WHERE data LIKE '%Which one?%') + " +
		"(SELECT count(*) FROM remote_used WHERE receipt LIKE '%Which one?%')"
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		a.hub.asks("mira", "one")
		a.hub.set(func() { a.hub.cards[0].Kind, a.hub.cards[0].Also = "contact", []string{"noah"} })
		v.give(v.seal(format.ClassKept, 1, v.word(format.SayCardAnswer, picks(v.waits("Which one?"), "0"))))
		require.Equal(t, 2, count(t, a, kept), "control")
		a.hub.set(func() { a.hub.bots = append(a.hub.bots, remote.Bot{ID: "zoe", Name: "Zoe"}) })
		other := view(t, g, a, format.KindPhone)
		other.views()
		a.hub.hide("zoe", true)
		other.views()
		require.Equal(t, 2, count(t, a, kept), "one that it does not name")
		a.hub.hide("noah", true)
		other.views()
		assert.Zero(t, count(t, a, kept))
	})
}

// A PC that was off takes all that waited before it answers a card, and
// then in the order in which the person did it.
func TestAnswer_WaitsForThePC(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		a.hub.asks("mira", "one")
		bot, _ := v.of("Mira")
		card := v.waits("Which one?")
		a.stop()
		var order []string
		a.hub.onWrite = func(w remote.Words) error { order = append(order, w.Text); return nil }
		a.hub.onAnswer = func(remote.Press) error { order = append(order, "answer"); return nil }
		v.give(v.seal(format.ClassKept, 1, v.word(format.SayChatWrite, write(bot, "before"))))
		word := v.word(format.SayCardAnswer, picks(card, "0"))
		v.give(v.seal(format.ClassKept, 2, word))
		v.give(v.seal(format.ClassKept, 3, v.word(format.SayChatWrite, write(bot, "after"))))
		later(6 * day)
		assert.Empty(t, a.hub.presses())

		a.start()
		synctest.Wait()

		assert.Equal(t, format.OutcomeReceived, receiptOf(t, v.hears(), word.ID).Outcome)
		assert.Equal(t, []string{"before", "answer", "after"}, order)
	})
}

// An answer after a number that is missing is not given before that one
// came, and is not asked for again.
func TestAnswer_WaitsForWhatCameBeforeIt(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		a.hub.asks("mira", "one")
		bot, _ := v.of("Mira")
		word := v.word(format.SayCardAnswer, picks(v.waits("Which one?"), "0"))
		v.give(v.seal(format.ClassKept, 2, word))
		assert.Empty(t, a.hub.presses())
		heard := v.hears()
		at := slices.IndexFunc(heard, func(w format.Word) bool { return w.Name == format.SayResend })
		require.GreaterOrEqual(t, at, 0)
		assert.Equal(t, []int64{1}, read[format.ResendData](t, heard[at]).Numbers)

		v.give(v.seal(format.ClassKept, 3, v.word(format.SayChatWrite, write(bot, "third"))))
		heard = v.hears()
		at = slices.IndexFunc(heard, func(w format.Word) bool { return w.Name == format.SayResend })
		require.GreaterOrEqual(t, at, 0)
		assert.Equal(t, []int64{1}, read[format.ResendData](t, heard[at]).Numbers, "the answer is here")

		v.give(v.seal(format.ClassKept, 1, v.word(format.SayChatWrite, write(bot, "first"))))

		assert.Equal(t, format.OutcomeReceived, receiptOf(t, v.hears(), word.ID).Outcome)
		assert.Len(t, a.hub.presses(), 1)
	})
}

func TestAnswer_OfARemovedDeviceIsNotGiven(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		a.hub.asks("mira", "one")
		card := v.waits("Which one?")
		waits := v.seal(format.ClassKept, 2, v.word(format.SayCardAnswer, picks(card, "0")))
		late := v.seal(format.ClassKept, 1, v.word(format.SayCardAnswer, picks(card, "0")))
		v.give(waits)
		require.NoError(t, a.Remove(t.Context(), v.ID()))
		g.set(func() {
			head, err := format.ReadHead(late)
			require.NoError(t, err)
			g.carry(head, late)
		})
		synctest.Wait()
		a.restart()
		assert.Empty(t, a.hub.presses())
		assert.Len(t, a.hub.cards, 1)
		assert.Empty(t, a.hub.cards[0].State)
	})
}

// A browser is judged before its answer is given.
func TestAnswer_OfABrowser(t *testing.T) {
	with(t, format.KindBrowser, func(t *testing.T, g *garam, a *pc, v *viewer) {
		require.NoError(t, a.ServeWeb(t.Context(), true))
		a.hub.asks("mira", "one")
		card := v.waits("Which one?")
		require.NoError(t, a.ServeWeb(t.Context(), false))
		assert.Equal(t, format.ReasonWebOff, v.keeps(format.SayCardAnswer, picks(card, "0")).Reason)
		assert.Empty(t, a.hub.presses())
		require.NoError(t, a.ServeWeb(t.Context(), true))
		a.stop()
		v.numbers[format.ClassKept]++
		word := v.word(format.SayCardAnswer, picks(card, "0"))
		v.give(v.seal(format.ClassKept, v.numbers[format.ClassKept], word))
		a.start()
		synctest.Wait()
		assert.Equal(t, format.OutcomeReceived, receiptOf(t, v.hears(), word.ID).Outcome)
		assert.Len(t, a.hub.presses(), 1)
	})
}

// Where the bots' daemon does not answer yet, a word waits for it and
// those after it wait for that one.
func TestAnswer_WaitsForTheDaemon(t *testing.T) {
	away := errorx.New(errorx.KindUnavailable, "away")
	for name, set := range map[string]func(h *hub, err error){
		"for the bots": func(h *hub, err error) { h.refuse = err },
		"for the card": func(h *hub, err error) { h.onAnswer = func(remote.Press) error { return err } },
	} {
		t.Run(name, func(t *testing.T) {
			with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
				a.hub.asks("mira", "one")
				bot, _ := v.of("Mira")
				answer := v.word(format.SayCardAnswer, picks(v.waits("Which one?"), "0"))
				before, after := v.word(format.SayChatWrite, write(bot, "before")), v.word(format.SayChatWrite, write(bot, "after"))
				a.stop()
				for i, word := range []format.Word{before, answer, after} {
					v.give(v.seal(format.ClassKept, int64(i+1), word))
				}
				a.hub.set(func() { set(a.hub, away) })
				a.start()
				synctest.Wait()
				assert.Empty(t, a.hub.presses())
				a.restart()
				assert.Empty(t, a.hub.presses(), "garam gives it again")
				a.hub.set(func() { set(a.hub, nil) })

				later(time.Hour)

				assert.Len(t, a.hub.presses(), 1)
				var said []string
				for _, one := range a.hub.wrote() {
					said = append(said, one.Text)
				}
				assert.Equal(t, []string{"before", "after"}, said)
				heard := v.hears()
				for _, word := range []format.Word{before, answer, after} {
					assert.Equal(t, format.OutcomeReceived, receiptOf(t, heard, word.ID).Outcome)
				}
			})
		})
	}
}

// So many answers of a device are held, and one more stays at garam and
// is asked for once they were given.
func TestAnswer_HoldsSoManyOfADevice(t *testing.T) {
	const most = 64
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		for i := range most + 3 {
			a.hub.asks("mira", fmt.Sprint(i))
		}
		bot, _ := v.of("Mira")
		other := view(t, g, a, format.KindPhone)
		cards := map[string]format.WaitingEntry{}
		answers := make([]format.Envelope, 0, most+2)
		for i := range most + 2 {
			if i%40 == 0 {
				// A view has fifty of them.
				a.hub.set(func() {
					for j := range a.hub.cards {
						a.hub.cards[j].At = time.Now()
						if j >= i && j < i+40 {
							a.hub.cards[j].At = time.Now().Add(time.Millisecond)
						}
					}
				})
				later(time.Second)
				for _, e := range v.views().Entries {
					cards[e.Text] = e
				}
			}
			answers = append(answers, v.seal(format.ClassKept, int64(i+2), v.word(format.SayCardAnswer, picks(cards[fmt.Sprintf("Which %d?", i)], "0"))))
		}
		taken := g.counted("taken")
		for _, e := range answers {
			v.give(e)
		}
		assert.Equal(t, taken, g.counted("taken"), "garam keeps them all")
		theirs := other.word(format.SayCardAnswer, picks(other.waits(fmt.Sprintf("Which %d?", most+2)), "0"))
		other.give(other.seal(format.ClassKept, 2, theirs))
		theirBot, _ := other.of("Mira")
		other.give(other.seal(format.ClassKept, 1, other.word(format.SayChatWrite, write(theirBot, "theirs"))))
		assert.Equal(t, format.OutcomeReceived, receiptOf(t, other.hears(), theirs.ID).Outcome, "another device has its own")
		v.hears()

		v.give(v.seal(format.ClassKept, 1, v.word(format.SayChatWrite, write(bot, "first"))))

		assert.Len(t, a.hub.presses(), most+1)
		var asked []int64
		for _, w := range v.hears() {
			if w.Name == format.SayResend {
				asked = read[format.ResendData](t, w).Numbers
			}
		}
		assert.Equal(t, []int64{most + 2, most + 3}, asked)
		a.restart()
		assert.Len(t, a.hub.presses(), most+3, "and garam gives them again")
	})
}

// A device that only hosts answers nothing.
func TestAnswer_OfADeviceThatViewsNothingIsNotGiven(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		a.turnOn(t)
		v, host := view(t, g, a, format.KindPhone), viewAs(t, g, a, format.KindPC, format.RoleHost)
		a.hub.asks("mira", "one")
		card := v.waits("Which one?")
		host.give(host.seal(format.ClassKept, 1, host.word(format.SayCardAnswer, picks(card, "0"))))
		assert.Empty(t, a.hub.presses())
		assert.Equal(t, format.OutcomeReceived, v.keeps(format.SayCardAnswer, picks(card, "0")).Outcome, "control")
	})
}

func TestAnswer_OfABrowserThatIsNotServed(t *testing.T) {
	for reason, end := range map[format.Reason]func(g *garam, a *pc){
		format.ReasonReleased: func(*garam, *pc) { later(31 * day) },
		format.ReasonClock:    func(g *garam, a *pc) { g.set(func() { g.skew = -day }); a.restart() },
	} {
		with(t, format.KindBrowser, func(t *testing.T, g *garam, a *pc, v *viewer) {
			require.NoError(t, a.ServeWeb(t.Context(), true))
			a.hub.asks("mira", "one")
			card := v.waits("Which one?")
			end(g, a)
			assert.Equal(t, reason, v.keeps(format.SayCardAnswer, picks(card, "0")).Reason)
			assert.Empty(t, a.hub.presses())
		})
	}
}

// under is the card of each message of a page that carries one.
func under(page format.ChatPageData) map[string]format.WaitingEntry {
	cards := map[string]format.WaitingEntry{}
	for _, one := range page.Items {
		if one.Card != nil && one.Text != nil {
			cards[*one.Text] = *one.Card
		}
	}
	return cards
}

func TestCard_OfAChatIsOnItsMessageAndClosesWhereverItIsAnswered(t *testing.T) {
	for where, answer := range map[string]func(*pc, *viewer, format.WaitingEntry){
		"from a device": func(_ *pc, v *viewer, card format.WaitingEntry) {
			v.keeps(format.SayCardAnswer, picks(card, "1"))
		},
		"on the PC": func(a *pc, _ *viewer, _ format.WaitingEntry) {
			a.hub.set(func() { a.hub.settle(0, remote.Press{Action: "accept", Pick: "1"}) })
		},
	} {
		t.Run(where, func(t *testing.T) {
			with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
				a.hub.asks("mira", "one")
				_, chat := v.of("Mira")
				waiting := v.waits("Which one?")
				opened := v.asks(format.SayChatOpen, format.ChatGetData{Chat: chat})
				require.Len(t, opened, 1)
				card := under(read[format.ChatPageData](t, opened[0]))["do it"]
				assert.Equal(t, waiting, card, "as it is listed among what waits")

				answer(a, v, waiting)

				var sent format.WaitingEntry
				for _, w := range v.later() {
					if w.Name == format.SayChatPage {
						sent = under(read[format.ChatPageData](t, w))["do it"]
					}
				}
				assert.Equal(t, remote.EntryAnswered, sent.State, "in the chat that is open")
				assert.Equal(t, "1", sent.Answer.Pick)
				assert.False(t, sent.Here)
				assert.Empty(t, v.views().Entries, "and it waits no more")
			})
		})
	}
}

func TestCard_ThatWaitsStandsBeforeAnAnsweredOneOnOneMessage(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		a.hub.asks("mira", "two")
		time.Sleep(time.Second)
		a.hub.asks("mira", "one")
		a.hub.set(func() {
			a.hub.cards[1].Under, a.hub.cards[1].Turn = a.hub.cards[0].Under, a.hub.cards[0].Turn
			a.hub.settle(1, remote.Press{Action: "accept", Pick: "1"})
		})
		_, chat := v.of("Mira")

		cards := under(v.page(format.ChatGetData{Chat: chat}))

		assert.Equal(t, "Which two?", cards["do it"].Text, "of the message they are both under")
	})
}

func TestCard_ThatIsShownNowhereInTheChatIsOnNoMessage(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		a.hub.asks("mira", "one")
		a.hub.set(func() { a.hub.cards[0].Under = "" })
		_, chat := v.of("Mira")

		assert.Empty(t, under(v.page(format.ChatGetData{Chat: chat})))
		assert.Len(t, v.views().Entries, 1, "it waits still")
	})
}
