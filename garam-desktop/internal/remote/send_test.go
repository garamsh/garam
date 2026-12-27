package remote_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/remote"
	format "github.com/garamsh/garam/lib/remote"
)

// notes are what the person was told at the PC.
type notes struct {
	mu   sync.Mutex
	told []remote.SendApproved
	err  error
}

func (n *notes) SendApproved(_ context.Context, a remote.SendApproved) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.told = append(n.told, a)
	return n.err
}

func (n *notes) failWith(err error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.err = err
}

func (n *notes) count() int {
	n.mu.Lock()
	defer n.mu.Unlock()
	return len(n.told)
}

const site = "app.example.org"

// browserWithKey is a browser whose approval key is a passkey.
func browserWithKey(t *testing.T) other {
	t.Helper()
	o := newOther(t, format.KindBrowser, "My browser")
	key, err := x509.MarshalPKIXPublicKey(&o.approval.PublicKey)
	require.NoError(t, err)
	o.ApprovalKey = &format.ApprovalKey{
		Alg: format.AlgorithmWebAuthnES256, Key: key, Credential: []byte("one"), Origin: "https://" + site, RPID: site,
	}
	return o
}

// approves signs an answer to a send as the device's own key does.
func (v *viewer) approves(of format.SendApproval) format.Approved {
	v.t.Helper()
	if v.Kind != format.KindBrowser {
		given, err := of.Sign(v.approval)
		require.NoError(v.t, err)
		return given
	}
	challenge, err := of.Challenge()
	require.NoError(v.t, err)
	client := []byte(`{"type":"webauthn.get","challenge":"` + challenge.String() + `","origin":"https://` + site + `"}`)
	of32, clientHash := sha256.Sum256([]byte(site)), sha256.Sum256(client)
	data := append(of32[:], 5, 0, 0, 0, 1)
	digest := sha256.Sum256(slices.Concat(data, clientHash[:]))
	signature, err := ecdsa.SignASN1(rand.Reader, v.approval, digest[:])
	require.NoError(v.t, err)
	return format.Approved{AuthenticatorData: data, ClientDataJSON: client, Signature: signature}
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
			assert.Empty(t, a.notes.told, "a phone is no browser")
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

// withBrowser is with a PC that serves a browser with a passkey.
func withBrowser(t *testing.T, test func(t *testing.T, g *garam, a *pc, v *viewer)) {
	t.Helper()
	around(t, func(t *testing.T, g *garam, a *pc) {
		a.turnOn(t)
		v := viewOf(t, g, a, browserWithKey(t))
		require.NoError(t, a.ServeWeb(t.Context(), true))
		test(t, g, a, v)
	})
}

// A browser approves twenty in any day, whatever ends meanwhile, and
// each is told of.
func TestSend_OfABrowserIsLimitedByTheDay(t *testing.T) {
	withBrowser(t, func(t *testing.T, g *garam, a *pc, v *viewer) {
		one := func(i int, button string) {
			a.hub.holds("mira", string(rune('A'+i)))
			v.sends(v.answerTo(v.opensSend(v.waits("Text of "+string(rune('A'+i)))), button))
		}
		one(0, format.ButtonRejectOnce)
		later(time.Hour)
		for i := 1; i < format.BrowserSends-1; i++ {
			one(i, format.ButtonAllowOnce)
		}
		a.hub.holds("mira", "Y")
		a.hub.holds("mira", "Z")
		y, z := v.waits("Text of Y"), v.waits("Text of Z")
		last, over := v.answerTo(v.opensSend(y), format.ButtonAllowOnce), v.answerTo(v.opensSend(z), format.ButtonAllowOnce)
		v.sends(last)
		assert.Equal(t, format.ReasonLimit, v.refused(format.SaySendAnswer, over), "the 21st")
		assert.Equal(t, format.ReasonLimit, v.refused(format.SaySendOpen, format.SendOpenData{Card: z.ID}))
		a.restart()
		assert.Equal(t, format.ReasonLimit, v.refused(format.SaySendOpen, format.SendOpenData{Card: z.ID}))
		assert.Len(t, a.hub.presses(), format.BrowserSends)
		assert.Len(t, a.notes.told, format.BrowserSends-1, "one for each that went")
		assert.Equal(t, remote.SendApproved{Browser: "My browser", Device: v.ID(), Bot: "Mira", Recipient: "Noah", At: a.notes.told[0].At}, a.notes.told[0])

		phone := view(t, g, a, format.KindPhone)
		phone.sends(phone.answerTo(phone.opensSend(phone.waits("Text of Z")), format.ButtonRejectOnce))

		later(23 * time.Hour)
		a.hub.holds("mira", "after")
		assert.Equal(t, 1, count(t, a, "SELECT count(*) FROM remote_sends WHERE at = (SELECT min(at) FROM remote_sends)"))
		v.sends(v.answerTo(v.opensSend(v.waits("Text of after")), format.ButtonAllowOnce))
		a.hub.holds("mira", "again")
		assert.Equal(t, format.ReasonLimit, v.refused(format.SaySendOpen, format.SendOpenData{Card: v.waits("Text of again").ID}), "the others were an hour later")
	})
}

// An approval that was not good counts for nothing, and one that was
// counts also where the send came to nothing.
func TestSend_CountsWhatWasApproved(t *testing.T) {
	withBrowser(t, func(t *testing.T, g *garam, a *pc, v *viewer) {
		a.hub.holds("mira", "one")
		card := v.waits("Text of one")
		bad := v.answerTo(v.opensSend(card), format.ButtonAllowOnce)
		bad.Approval.Signature[8] ^= 1
		assert.Equal(t, format.ReasonApproval, v.refused(format.SaySendAnswer, bad))
		assert.Zero(t, count(t, a, "SELECT count(*) FROM remote_sends"))
		a.hub.set(func() { a.hub.onAnswer = func(remote.Press) error { return errors.New("no") } })
		v.asks(format.SaySendAnswer, v.answerTo(v.opensSend(card), format.ButtonAllowOnce))
		assert.Equal(t, 1, count(t, a, "SELECT count(*) FROM remote_sends"))
		assert.Empty(t, a.notes.told)
	})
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

// What a browser had go is told of also where garam ends the connection
// as it goes.
func TestSend_OfABrowserIsToldOfThoughTheConnectionEnds(t *testing.T) {
	withBrowser(t, func(t *testing.T, g *garam, a *pc, v *viewer) {
		phone := view(t, g, a, format.KindPhone)
		a.hub.holds("mira", "one")
		answer := v.answerTo(v.opensSend(v.waits("Text of one")), format.ButtonAllowOnce)
		phone.hears()
		a.hub.set(func() { a.hub.onAnswer = func(remote.Press) error { a.AccountChanged(); return nil } })

		v.asks(format.SaySendAnswer, answer)
		synctest.Wait()

		assert.Len(t, a.hub.presses(), 1)
		assert.Len(t, a.notes.told, 1)
		assert.Len(t, news(t, phone.hears()), 1)
		assert.Zero(t, count(t, a, "SELECT count(*) FROM remote_untold"))
	})
}

// A send that was answered on the PC first did not go by the browser.
func TestSend_OfABrowserThatCameLateIsNotToldOf(t *testing.T) {
	withBrowser(t, func(t *testing.T, g *garam, a *pc, v *viewer) {
		a.hub.holds("mira", "one")
		answer := v.answerTo(v.opensSend(v.waits("Text of one")), format.ButtonAllowOnce)
		a.hub.set(func() {
			a.hub.onAnswer = func(remote.Press) error {
				a.hub.settle(0, remote.Press{Action: "accept", Pick: format.ButtonRejectOnce})
				return remote.ErrCardChanged
			}
		})
		assert.Equal(t, format.ReasonChanged, v.refused(format.SaySendAnswer, answer))
		a.restart()
		assert.Empty(t, a.notes.told)
		assert.Zero(t, count(t, a, "SELECT count(*) FROM remote_untold"))
	})
}

// A send of which the app did not live to tell is told of once it runs
// again: at the PC always, and on phones where they may know of it.
func TestSend_OfABrowserIsToldOfLater(t *testing.T) {
	for name, tc := range map[string]struct {
		before    func(t *testing.T, a *pc, v *viewer)
		went      bool
		told, new int
	}{
		"it went":                {nil, true, 1, 1},
		"it did not":             {nil, false, 0, 0},
		"the bot is hidden":      {func(_ *testing.T, a *pc, _ *viewer) { a.hub.hide("mira", true) }, true, 1, 0},
		"whom it is to is":       {func(_ *testing.T, a *pc, _ *viewer) { a.hub.hide("noah", true) }, true, 1, 0},
		"the browser is no more": {func(t *testing.T, a *pc, v *viewer) { require.NoError(t, a.Remove(t.Context(), v.ID())) }, true, 1, 1},
	} {
		for _, again := range []string{"the app starts", "it looks"} {
			t.Run(name+", "+again, func(t *testing.T) {
				withBrowser(t, func(t *testing.T, g *garam, a *pc, v *viewer) {
					phone := view(t, g, a, format.KindPhone)
					a.hub.holds("mira", "one")
					answer := v.answerTo(v.opensSend(v.waits("Text of one")), format.ButtonAllowOnce)
					phone.hears()
					a.hub.set(func() {
						a.hub.onAnswer = func(press remote.Press) error {
							a.hub.refuseWaiting = errors.New("cut short")
							if tc.went {
								a.hub.settle(0, press)
							}
							return errors.New("cut short")
						}
					})
					assert.Equal(t, format.ReasonUnavailable, v.refused(format.SaySendAnswer, answer))
					require.Empty(t, a.notes.told)
					require.Empty(t, news(t, phone.hears()))
					if tc.before != nil {
						tc.before(t, a, v)
					}
					a.hub.set(func() { a.hub.onAnswer, a.hub.refuseWaiting = nil, nil })

					if again == "it looks" {
						later(2 * time.Hour)
					} else {
						a.restart()
					}

					if assert.Len(t, a.notes.told, tc.told) && tc.told > 0 {
						assert.Equal(t, "My browser", a.notes.told[0].Browser)
						assert.Equal(t, v.ID(), a.notes.told[0].Device)
						assert.Equal(t, "Mira", a.notes.told[0].Bot)
						assert.Equal(t, "Noah", a.notes.told[0].Recipient)
					}
					assert.Len(t, news(t, phone.hears()), tc.new)
					assert.Zero(t, count(t, a, "SELECT count(*) FROM remote_untold"))
					a.restart()
					assert.Len(t, a.notes.told, tc.told, "once")
				})
			})
		}
	}
}

// News that could not be kept for the phones is told later.
func TestSend_OfABrowserIsToldOfOnPhonesOnceItCanBe(t *testing.T) {
	withBrowser(t, func(t *testing.T, g *garam, a *pc, v *viewer) {
		phone := view(t, g, a, format.KindPhone)
		a.hub.holds("mira", "one")
		answer := v.answerTo(v.opensSend(v.waits("Text of one")), format.ButtonAllowOnce)
		_, err := a.db.ExecContext(t.Context(), "CREATE TRIGGER full BEFORE INSERT ON remote_outbox BEGIN SELECT RAISE(ABORT, 'no room'); END")
		require.NoError(t, err)
		phone.hears()
		v.sends(answer)
		assert.Empty(t, news(t, phone.hears()))
		_, err = a.db.ExecContext(t.Context(), "DROP TRIGGER full")
		require.NoError(t, err)

		a.restart()

		assert.Len(t, news(t, phone.hears()), 1)
		assert.Zero(t, count(t, a, "SELECT count(*) FROM remote_untold"))
	})
}

// Each browser has twenty of its own in a day, and a clock that moves
// gives none of them more.
func TestSend_OfEachBrowserIsLimitedWhateverTheClockSays(t *testing.T) {
	withBrowser(t, func(t *testing.T, g *garam, a *pc, v *viewer) {
		second := viewOf(t, g, a, browserWithKey(t))
		// Within what the two clocks may differ by.
		const apart = int64(format.ClockTolerance) - int64(time.Minute)
		send := func(v *viewer, key string) {
			a.hub.holds("mira", key)
			v.sends(v.answerTo(v.opensSend(v.waits("Text of "+key)), format.ButtonAllowOnce))
		}
		a.ahead.Store(apart)
		for i := range format.BrowserSends {
			send(v, string(rune('A'+i)))
		}
		a.hub.holds("mira", "more")
		more := format.SendOpenData{Card: v.waits("Text of more").ID}
		assert.Equal(t, format.ReasonLimit, v.refused(format.SaySendOpen, more))
		a.ahead.Store(-apart)
		assert.Equal(t, format.ReasonLimit, v.refused(format.SaySendOpen, more), "the clock went back")

		send(second, "of the second")

		assert.Equal(t, format.ReasonLimit, v.refused(format.SaySendOpen, more), "the first stands as it was")
		assert.Equal(t, format.BrowserSends+1, count(t, a, "SELECT count(*) FROM remote_sends"))
		later(24*time.Hour - 3*time.Minute)
		assert.Equal(t, format.ReasonLimit, v.refused(format.SaySendOpen, more), "a day by the clock that counted them")
		later(24 * time.Hour)
		assert.NotEmpty(t, v.opensSend(v.waits("Text of more")).Value)
	})
}

func TestSend_OfABrowserIsToldOfOnPhonesToo(t *testing.T) {
	for _, hidden := range []string{"mira", "noah"} {
		withBrowser(t, func(t *testing.T, g *garam, a *pc, v *viewer) {
			phone, second := view(t, g, a, format.KindPhone), view(t, g, a, format.KindPhone)
			a.hub.holds("mira", "one")
			a.hub.set(func() { a.hub.cards[0].Text = "Text of one" + strings.Repeat(" more", 200) })
			a.notes.err = errors.New("no screen")
			phone.hears()
			second.hears()
			card := v.views().Entries[0]
			answer := v.answerTo(v.opensSend(card), format.ButtonAllowOnce)
			v.numbers[format.ClassLive]++
			v.give(v.seal(format.ClassLive, v.numbers[format.ClassLive], v.word(format.SaySendAnswer, answer)))

			told := news(t, phone.hears())
			require.Len(t, told, 1)
			assert.Equal(t, "browser", told[0].About)
			assert.Equal(t, v.ID(), *told[0].Device)
			assert.Equal(t, "Mira", told[0].Name)
			assert.Equal(t, card.ID, told[0].Entry.ID)
			assert.Equal(t, remote.EntryAnswered, told[0].Entry.State)
			assert.LessOrEqual(t, len(told[0].Entry.Text), 300)
			assert.NotZero(t, told[0].Entry.TextBytes)
			assert.Contains(t, g.woke(), phone.ID())
			assert.Len(t, news(t, second.hears()), 1)
			assert.Empty(t, news(t, v.hears()), "the browser did it")
			assert.Len(t, a.hub.presses(), 1, "it went, though the PC has no screen")

			a.hub.hide(hidden, true)
			v.views()
			assert.Zero(t, count(t, a, "SELECT count(*) FROM remote_outbox WHERE data LIKE '%Text of one%'"), "the news goes with each bot it names")
		})
	}
}

// A send that a browser approved is one the person must hear of: where
// this PC could not raise it, it is raised again, and the phones are not
// told a second time.
func TestSend_OfABrowserIsToldAgainAtThePCUntilItCouldBeRaised(t *testing.T) {
	withBrowser(t, func(t *testing.T, g *garam, a *pc, v *viewer) {
		phone := view(t, g, a, format.KindPhone)
		a.hub.holds("mira", "one")
		a.notes.failWith(errors.New("no screen"))
		phone.hears()
		v.sends(v.answerTo(v.opensSend(v.waits("Text of one")), format.ButtonAllowOnce))
		require.Len(t, news(t, phone.hears()), 1)

		later(time.Hour + time.Minute)
		assert.GreaterOrEqual(t, a.notes.count(), 2, "raised again")
		assert.Empty(t, news(t, phone.hears()))

		a.notes.failWith(nil)
		later(time.Hour)
		raised := a.notes.count()
		later(3 * time.Hour)
		assert.Equal(t, raised, a.notes.count(), "no more once it was raised")
		assert.Zero(t, count(t, a, "SELECT count(*) FROM remote_untold"))
	})
}

// A browser without a passkey sees the card and approves nothing, and one
// that is served no more opens nothing.
func TestSend_OfABrowserThatMayNot(t *testing.T) {
	with(t, format.KindBrowser, func(t *testing.T, g *garam, a *pc, v *viewer) {
		require.NoError(t, a.ServeWeb(t.Context(), true))
		a.hub.holds("mira", "one")
		card := v.waits("Text of one")
		assert.False(t, card.Here)
		assert.Equal(t, format.ReasonAnswerOnHost, v.refused(format.SaySendOpen, format.SendOpenData{Card: card.ID}))
	})
	withBrowser(t, func(t *testing.T, g *garam, a *pc, v *viewer) {
		a.hub.holds("mira", "one")
		answer := v.answerTo(v.opensSend(v.waits("Text of one")), format.ButtonAllowOnce)
		require.NoError(t, a.ServeWeb(t.Context(), false))
		assert.Equal(t, format.ReasonWebOff, v.refused(format.SaySendAnswer, answer))
		assert.Empty(t, a.hub.presses())
	})
}
