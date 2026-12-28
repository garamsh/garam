package remote_test

import (
	"crypto/x509"
	"testing"
	"testing/synctest"
	"time"

	"github.com/garamsh/garam/lib/errorx"
	format "github.com/garamsh/garam/lib/remote"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// This PC begins no approval of a browser, so garam is told of none.
func TestBrowser_IsApprovedByNoPC(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		a.turnOn(t)
		for _, way := range []format.Way{format.WayNumbers, format.WayQR} {
			_, err := a.Approve(t.Context(), format.KindBrowser, way)
			assert.Equal(t, errorx.KindInvalidArgument, errorx.KindOf(err), "%v", err)
		}
		assert.Nil(t, a.Approval())
		g.set(func() { assert.Empty(t, g.adds) })
	})
}

// A browser that another device put into the list is in no device list
// here, is sent nothing, and nothing it sends is done.
func TestBrowser_ThatAnotherDeviceListedIsNotSpokenWith(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, phone *viewer) {
		browser := &viewer{other: listedBrowser(t, g, a, phone.other), t: t, g: g, host: a, numbers: map[format.Class]int64{}, marks: &format.Numbers{}}
		require.Contains(t, g.list.Devices(), browser.ID(), "control: the list has it")
		assert.Equal(t, []string{"Studio", "My phone"}, a.names(t))

		phone.views()
		bot, _ := phone.of("Mira")
		from := len(g.sent)
		phone.give(phone.seal(format.ClassKept, 1, phone.word(format.SayChatWrite, write(bot, "from the phone"))))
		require.Len(t, a.hub.wrote(), 1, "control")
		browser.give(browser.seal(format.ClassKept, 1, browser.word(format.SayChatWrite, write(bot, "from the browser"))))
		browser.give(browser.seal(format.ClassLive, 1, browser.word(format.SayViewGet, format.ViewGetData{})))
		a.hub.holds("mira", "one")
		later(time.Minute)

		assert.Len(t, a.hub.wrote(), 1)
		stored := func(of *viewer) int {
			id := of.ID()
			return count(t, a, "SELECT count(*) FROM remote_said WHERE device = ?", id[:])
		}
		assert.Positive(t, stored(phone), "control")
		assert.Zero(t, stored(browser), "what it wrote is not kept either")
		assert.NotEmpty(t, phone.heads(from), "control")
		assert.Empty(t, browser.heads(0))
	})
}

// listedBrowser has a phone that the test plays add a browser whose
// approval key is a passkey, as a build that served browsers did.
func listedBrowser(t *testing.T, g *garam, a *pc, phone other) other {
	t.Helper()
	browser := newOther(t, format.KindBrowser, "My browser")
	key, err := x509.MarshalPKIXPublicKey(&browser.approval.PublicKey)
	require.NoError(t, err)
	browser.ApprovalKey = &format.ApprovalKey{
		Alg: format.AlgorithmWebAuthnES256, Key: key, Credential: []byte("one"),
		Origin: "https://app.example.org", RPID: "app.example.org",
	}

	listed, err := format.AsListed{List: g.list, Device: phone.Device, Identity: phone.identity, Adds: format.KindBrowser}.BeginNumbers(time.Now(), &format.Tries{})
	require.NoError(t, err)
	commitment, added, err := format.AsNew{Account: account, Device: browser.Device, Identity: browser.identity}.BeginNumbers(listed.ApprovalID(), time.Now(), &format.Tries{})
	require.NoError(t, err)
	offer, committed, err := listed.Commitment(commitment, time.Now())
	require.NoError(t, err)
	own, first, _, err := added.Offer(offer, time.Now())
	require.NoError(t, err)
	typing, err := committed.Offer(own, time.Now())
	require.NoError(t, err)
	_, newcomer, err := typing.Typed(first, time.Now(), &format.Tries{})
	require.NoError(t, err)
	entry, err := g.list.SignAdd(newcomer, time.Now(), phone.approval)
	require.NoError(t, err)
	require.NoError(t, a.relay.Append(t.Context(), g.list.ID(), entry))
	later(2 * time.Second)
	synctest.Wait()
	return browser
}
