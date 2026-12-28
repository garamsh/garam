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

// approves signs an answer to a send as the device's own key does.
func (v *viewer) approves(of format.SendApproval) format.Approved {
	v.t.Helper()
	given, err := of.Sign(v.approval)
	require.NoError(v.t, err)
	return given
}

// holds has a bot's send wait for the owner.
func (h *hub) holds(bot, key string) {
	h.say(bot, "turn of "+key, "do it", true)
	h.set(func() {
		h.cards = append(h.cards, remote.Waiting{
			Key: key, Kind: "send", Bot: bot, InChat: true, Turn: "turn of " + key, Text: "Text of " + key,
			Facts: []format.Fact{{Name: "name", Value: "Noah"}, {Name: "scope", Value: "all of them"}, {Name: "subject", Value: "About " + key}},
			Also:  []string{"noah"},
			Buttons: []format.Button{
				{Const: "allow_once", Title: "Send"}, {Const: "allow_always", Title: "Always"}, {Const: "reject_once", Title: "No"},
			},
			At: time.Now(), Digest: "digest of " + key,
		})
	})
}

// opensSend asks for the value of a card.
func (v *viewer) opensSend(card format.WaitingEntry) format.SendValueData {
	v.t.Helper()
	answers := v.asks(format.SaySendOpen, format.SendOpenData{Card: card.ID})
	require.Len(v.t, answers, 1)
	require.Equal(v.t, format.SaySendValue, answers[0].Name, "%s", answers[0].Data)
	return read[format.SendValueData](v.t, answers[0])
}

// answerTo is what the person approves of what they were shown.
func (v *viewer) answerTo(given format.SendValueData, button string) format.SendAnswerData {
	v.t.Helper()
	return format.SendAnswerData{
		Card: given.Card, Digest: given.Digest, Button: button, Value: given.Value,
		Approval: v.approves(format.SendApproval{
			Account: account, Button: button, Card: given.Card, Device: v.ID(), Digest: given.Digest, Host: v.host.self(v.t), Value: given.Value,
		}),
	}
}

// sends answers and is told how the card then stands.
func (v *viewer) sends(data format.SendAnswerData) format.WaitingEntry {
	v.t.Helper()
	answers := v.asks(format.SaySendAnswer, data)
	require.Len(v.t, answers, 1)
	require.Equal(v.t, format.SaySendResult, answers[0].Name, "%s", answers[0].Data)
	return read[format.SendResultData](v.t, answers[0]).Entry
}

func TestSend_IsApprovedOnceForWhatWasShown(t *testing.T) {
	for _, button := range []string{format.ButtonAllowOnce, format.ButtonRejectOnce} {
		with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
			a.hub.holds("mira", "one")
			card := v.waits("Text of one")
			require.True(t, card.Here)

			given := v.opensSend(card)

			assert.Equal(t, format.SendValueData{
				Card: card.ID, Digest: card.Digest, Value: given.Value, Recipient: "Noah", Text: "Text of one",
				Facts: []format.Fact{{Name: "subject", Value: "About one"}}, Buttons: []string{"allow_once", "reject_once"},
			}, given)
			assert.NotZero(t, given.Value)
			answer := v.answerTo(given, button)
			stands := v.sends(answer)

			assert.Equal(t, card.ID, stands.ID)
			assert.Equal(t, remote.EntryAnswered, stands.State)
			assert.False(t, stands.Here)
			require.NotNil(t, stands.Answer)
			assert.Equal(t, button, stands.Answer.Pick)
			assert.Equal(t, "accept", stands.Answer.Action)
			assert.Equal(t, "My phone", stands.Answer.Device)
			presses := a.hub.presses()
			require.Len(t, presses, 1)
			assert.Equal(t, "one", presses[0].Card)
			assert.Equal(t, "digest of one", presses[0].Digest, "the hub's own")
			assert.Equal(t, button, presses[0].Pick)
			assert.NotEmpty(t, presses[0].ID)
			assert.Empty(t, v.views().Entries)

			assert.Equal(t, format.ReasonValue, v.refused(format.SaySendAnswer, answer), "the same once more")
			assert.Equal(t, format.ReasonUnknown, v.refused(format.SaySendOpen, format.SendOpenData{Card: "never"}))
			assert.Len(t, a.hub.presses(), 1)
		})
	}
}

// Whatever comes of an answer, its value is spent.
func TestSend_IsRefusedForAnythingButItsValue(t *testing.T) {
	for name, tc := range map[string]struct {
		change func(t *testing.T, a *pc, v *viewer, answer, two *format.SendAnswerData)
		want   format.Reason
	}{
		"value of another card": {func(_ *testing.T, _ *pc, _ *viewer, answer, two *format.SendAnswerData) { answer.Value = two.Value }, format.ReasonValue},
		"answer to another card": {func(_ *testing.T, _ *pc, _ *viewer, answer, two *format.SendAnswerData) {
			card := answer.Card
			*answer = *two
			answer.Card = card
		}, format.ReasonValue},
		"digest of another card": {func(_ *testing.T, _ *pc, _ *viewer, answer, two *format.SendAnswerData) { answer.Digest = two.Digest }, format.ReasonChanged},
		"approval of another card": {func(_ *testing.T, _ *pc, _ *viewer, answer, two *format.SendAnswerData) {
			answer.Approval = two.Approval
		}, format.ReasonApproval},
		"another button than was approved": {func(_ *testing.T, _ *pc, _ *viewer, answer, _ *format.SendAnswerData) {
			answer.Button = format.ButtonRejectOnce
		}, format.ReasonApproval},
		"for good": {func(_ *testing.T, _ *pc, v *viewer, answer, _ *format.SendAnswerData) {
			*answer = v.answerTo(format.SendValueData{Card: answer.Card, Digest: answer.Digest, Value: answer.Value}, "allow_always")
		}, format.ReasonApproval},
		"signed with the identity key": {func(t *testing.T, a *pc, v *viewer, answer, _ *format.SendAnswerData) {
			var err error
			answer.Approval, err = format.SendApproval{
				Account: account, Button: answer.Button, Card: answer.Card, Device: v.ID(), Digest: answer.Digest, Host: a.self(t), Value: answer.Value,
			}.Sign(v.identity)
			require.NoError(t, err)
		}, format.ReasonApproval},
		"late": {func(*testing.T, *pc, *viewer, *format.SendAnswerData, *format.SendAnswerData) {
			later(format.SendValueLasts)
		}, format.ReasonValue},
		"the clock went back": {func(_ *testing.T, a *pc, _ *viewer, _, _ *format.SendAnswerData) {
			a.ahead.Store(-int64(format.SendValueLasts))
		}, format.ReasonValue},
		"the app started again": {func(_ *testing.T, a *pc, _ *viewer, _, _ *format.SendAnswerData) { a.restart() }, format.ReasonValue},
		"opened again": {func(_ *testing.T, _ *pc, v *viewer, answer, _ *format.SendAnswerData) {
			v.asks(format.SaySendOpen, format.SendOpenData{Card: answer.Card})
		}, format.ReasonValue},
		"answered at the PC": {func(_ *testing.T, a *pc, _ *viewer, _, _ *format.SendAnswerData) {
			a.hub.set(func() { a.hub.settle(0, remote.Press{Action: "accept", Pick: "reject_once"}) })
		}, format.ReasonChanged},
		"withdrawn": {func(_ *testing.T, a *pc, _ *viewer, _, _ *format.SendAnswerData) {
			a.hub.set(func() { a.hub.cards[0].State = remote.EntryWithdrawn })
		}, format.ReasonChanged},
		"gone": {func(_ *testing.T, a *pc, _ *viewer, _, _ *format.SendAnswerData) {
			a.hub.set(func() { a.hub.cards = a.hub.cards[1:] })
		}, format.ReasonChanged},
		"another text": {func(_ *testing.T, a *pc, _ *viewer, _, _ *format.SendAnswerData) {
			a.hub.set(func() { a.hub.cards[0].Digest = "anew" })
		}, format.ReasonChanged},
		"another space": {func(_ *testing.T, a *pc, _ *viewer, _, _ *format.SendAnswerData) {
			a.hub.set(func() { a.hub.bots[1].Space = &format.Space{Kind: format.SpacePersonal} })
		}, format.ReasonChanged},
		"hidden bot":       {func(_ *testing.T, a *pc, _ *viewer, _, _ *format.SendAnswerData) { a.hub.hide("mira", true) }, format.ReasonUnknown},
		"hidden recipient": {func(_ *testing.T, a *pc, _ *viewer, _, _ *format.SendAnswerData) { a.hub.hide("noah", true) }, format.ReasonUnknown},
		"answered by the hub": {func(_ *testing.T, a *pc, _ *viewer, _, _ *format.SendAnswerData) {
			a.hub.set(func() { a.hub.onAnswer = func(remote.Press) error { return remote.ErrCardChanged } })
		}, format.ReasonChanged},
	} {
		t.Run(name, func(t *testing.T) {
			with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
				a.hub.holds("mira", "one")
				a.hub.holds("mira", "two")
				one, two := v.waits("Text of one"), v.waits("Text of two")
				answer, other := v.answerTo(v.opensSend(one), format.ButtonAllowOnce), v.answerTo(v.opensSend(two), format.ButtonAllowOnce)
				right := answer
				tc.change(t, a, v, &answer, &other)

				assert.Equal(t, tc.want, v.refused(format.SaySendAnswer, answer))

				assert.Empty(t, a.hub.presses())
				a.ahead.Store(0)
				a.hub.set(func() { a.hub.onAnswer = nil })
				assert.Equal(t, format.ReasonValue, v.refused(format.SaySendAnswer, right), "its value is spent")
				assert.Empty(t, a.hub.presses())
			})
		})
	}
}

// A card that no device approves gives no value.
func TestSend_IsOpenedOnlyWhereItIsShownWhole(t *testing.T) {
	key := "AKIA" + strings.Repeat("Q", 16)
	for name, tc := range map[string]struct {
		change func(*remote.Waiting)
		want   format.Reason
	}{
		"as it is":    {func(*remote.Waiting) {}, ""},
		"long text":   {func(w *remote.Waiting) { w.Text = strings.Repeat("a", 20_000) }, ""},
		"too long":    {func(w *remote.Waiting) { w.Text = strings.Repeat("a", 70_000) }, format.ReasonAnswerOnHost},
		"text hidden": {func(w *remote.Waiting) { w.Text += " " + key }, format.ReasonAnswerOnHost},
		"fact hidden": {func(w *remote.Waiting) { w.Facts[2].Value = key }, format.ReasonAnswerOnHost},
		"name hidden": {func(w *remote.Waiting) { w.Facts[0].Value = key }, format.ReasonAnswerOnHost},
		"another":     {func(w *remote.Waiting) { w.Kind = "skill" }, format.ReasonAnswerOnHost},
		"a question":  {func(w *remote.Waiting) { w.Kind = "choose" }, format.ReasonAnswerOnHost},
		"answered":    {func(w *remote.Waiting) { w.State = remote.EntryAnswered }, format.ReasonChanged},
	} {
		t.Run(name, func(t *testing.T) {
			with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
				a.hub.holds("mira", "one")
				card := v.views().Entries[0]
				a.hub.set(func() { tc.change(&a.hub.cards[0]) })
				if tc.want != "" {
					assert.Equal(t, tc.want, v.refused(format.SaySendOpen, format.SendOpenData{Card: card.ID}))
					if left := v.views().Entries; len(left) > 0 && left[0].Kind == "send" {
						assert.False(t, left[0].Here)
					}
					return
				}
				listed := v.views().Entries[0]
				assert.True(t, listed.Here)
				given := v.opensSend(listed)
				assert.Equal(t, a.hub.cards[0].Text, given.Text)
				assert.Equal(t, listed.Text, given.Text, "the card shows the whole already")
				assert.Equal(t, listed.Digest, given.Digest)
				v.sends(v.answerTo(given, format.ButtonAllowOnce))
			})
		})
	}
}

// A button that the send does not have is not approved either.
func TestSend_HasTheButtonsItHas(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		a.hub.holds("mira", "one")
		a.hub.set(func() { a.hub.cards[0].Buttons = a.hub.cards[0].Buttons[2:] })
		card := v.waits("Text of one")
		given := v.opensSend(card)
		assert.Equal(t, format.Array[string]{format.ButtonRejectOnce}, given.Buttons)
		assert.Equal(t, format.ReasonApproval, v.refused(format.SaySendAnswer, v.answerTo(given, format.ButtonAllowOnce)))
		v.sends(v.answerTo(v.opensSend(card), format.ButtonRejectOnce))
	})
}

// A send is no question: card.answer, which carries no approval, never
// answers one.
func TestSend_IsNotAnsweredWithoutAnApproval(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		a.hub.holds("mira", "one")
		assert.Equal(t, format.ReasonAnswerOnHost, v.keeps(format.SayCardAnswer, picks(v.waits("Text of one"), format.ButtonAllowOnce)).Reason)
		assert.Empty(t, a.hub.presses())
	})
}

// A value is one device's, and so is what it approves.
func TestSend_IsApprovedByTheDeviceThatOpenedIt(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		second := view(t, g, a, format.KindPhone)
		a.hub.holds("mira", "one")
		given := v.opensSend(v.waits("Text of one"))
		answer := v.answerTo(given, format.ButtonAllowOnce)
		assert.Equal(t, format.ReasonValue, second.refused(format.SaySendAnswer, answer))
		assert.Equal(t, format.ReasonValue, second.refused(format.SaySendAnswer, second.answerTo(given, format.ButtonAllowOnce)))
		own := second.opensSend(second.waits("Text of one"))
		assert.NotEqual(t, given.Value, own.Value)
		second.sends(second.answerTo(own, format.ButtonAllowOnce))
		assert.Equal(t, format.ReasonChanged, v.refused(format.SaySendAnswer, answer), "the other had it go")
		assert.Len(t, a.hub.presses(), 1)
	})
}

// A PC that is away takes no approval later: garam keeps none, and one
// that it gives all the same is late.
func TestSend_IsNotApprovedWhileThePCIsAway(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		a.hub.holds("mira", "one")
		answer := v.answerTo(v.opensSend(v.waits("Text of one")), format.ButtonAllowOnce)
		v.numbers[format.ClassLive]++
		sealed := v.seal(format.ClassLive, v.numbers[format.ClassLive], v.word(format.SaySendAnswer, answer))
		a.stop()
		v.give(sealed)
		later(10 * time.Second)
		a.start()
		synctest.Wait()
		assert.Empty(t, a.hub.presses())
		v.give(sealed)
		assert.Empty(t, a.hub.presses(), "and the value ended with the app")
		assert.Equal(t, format.OutcomeRefused, v.keeps(format.SaySendAnswer, answer).Outcome, "as a word that garam keeps")
		assert.Empty(t, a.hub.presses())
	})
}

func TestSend_OfARemovedDeviceIsNotApproved(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		a.hub.holds("mira", "one")
		answer := v.answerTo(v.opensSend(v.waits("Text of one")), format.ButtonAllowOnce)
		sealed := v.seal(format.ClassLive, 9, v.word(format.SaySendAnswer, answer))
		require.NoError(t, a.Remove(t.Context(), v.ID()))
		g.set(func() {
			head, err := format.ReadHead(sealed)
			require.NoError(t, err)
			g.carry(head, sealed)
		})
		synctest.Wait()
		assert.Empty(t, a.hub.presses())
	})
}

func TestSend_NamesTheSpaceOnlyWhereItIsKnown(t *testing.T) {
	own, org := &format.Space{Kind: format.SpacePersonal}, &format.Space{Kind: format.SpaceOrganization, Name: "Acme"}
	for name, tc := range map[string]struct {
		noah, mira *format.Space
		also       []string
		want       *format.Space
	}{
		"known":       {org, own, []string{"noah"}, org},
		"unknown":     {nil, own, []string{"noah"}, nil},
		"no bot":      {org, own, nil, nil},
		"the same":    {org, org, []string{"noah", "mira"}, org},
		"two spaces":  {org, own, []string{"noah", "mira"}, nil},
		"one unknown": {org, nil, []string{"noah", "mira"}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
				a.hub.holds("mira", "one")
				a.hub.set(func() { a.hub.bots[0].Space, a.hub.bots[1].Space, a.hub.cards[0].Also = tc.mira, tc.noah, tc.also })
				assert.Equal(t, tc.want, v.opensSend(v.waits("Text of one")).RecipientSpace)
			})
		})
	}
}

// news are those among words.
func news(t *testing.T, words []format.Word) (all []format.NewsData) {
	t.Helper()
	for _, w := range words {
		if w.Name == format.SayNews {
			all = append(all, read[format.NewsData](t, w))
		}
	}
	return all
}
