package remote_test

import (
	"testing"
	"testing/synctest"
	"time"

	format "github.com/garamsh/garam/lib/remote"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/remote"
)

const second = "grn:acc-2"

// signedInAs has b signed in in the place of who was, as after garam ended
// a session: the app is not told. b has no list of devices yet unless
// hasList.
func (p *pc) signedInAs(g *garam, who string, hasList bool) {
	p.who.Store(&who)
	g.set(func() {
		g.other = who
		if !hasList {
			g.list = nil
		}
	})
}

func TestAnotherAccount_ChangesAndSeesNothingOfWhoWasBefore(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		a.turnOn(t)
		was := a.status(t)
		require.NotEmpty(t, was.Devices)
		a.signedInAs(g, second, true)

		sent := len(g.sent)
		later(2 * time.Hour)
		assert.Len(t, g.sent, sent, "nothing is sent with the session of another")
		assert.Empty(t, a.status(t).Devices)
		assert.ErrorIs(t, a.ServeWeb(t.Context(), true), remote.ErrOtherAccount)
		assert.ErrorIs(t, a.ServeWeb(t.Context(), false), remote.ErrOtherAccount)
		assert.ErrorIs(t, a.Told(t.Context(), format.Hash{}), remote.ErrOtherAccount)
		assert.ErrorIs(t, a.GoOn(t.Context()), remote.ErrOtherAccount)
		said, err := a.Waiting(t.Context())
		require.NoError(t, err)
		assert.Empty(t, said)

		begin := remote.Begin{Name: "Studio", Role: format.RoleHost}
		assert.ErrorIs(t, a.TurnOn(t.Context(), begin), remote.ErrHasList, "not turned back on as the list of who was before")
		a.stop()
		a.relay.account = second
		a.start()
		synctest.Wait()
		begin.Anew = true
		require.NoError(t, a.TurnOn(t.Context(), begin))
		assert.Empty(t, a.person.last().Leaves, "nobody is told the devices of another")
	})
}

func TestAnotherAccount_BeginsTheirOwnListInThePlaceOfTheDeviceKept(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		a.turnOn(t)
		was := a.self(t)
		a.stop()
		a.relay.account = second
		a.signedInAs(g, second, false)
		a.start()
		later(time.Minute)
		assert.Empty(t, a.status(t).Devices)
		assert.ErrorIs(t, a.status(t).Problem, remote.ErrOtherAccount)

		require.NoError(t, a.TurnOn(t.Context(), remote.Begin{Name: "Studio", Role: format.RoleHost}))
		synctest.Wait()

		assert.NotEqual(t, was, a.self(t))
		assert.ElementsMatch(t, refsOf(1), a.ring.refs(), "the keys of the device before are deleted")
	})
}

func TestAnotherAccount_IsNotShownAnApprovalOfWhoWasBefore(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		a.turnOn(t)
		_, err := a.Approve(t.Context(), format.KindPhone, format.WayQR)
		require.NoError(t, err)
		require.NoError(t, a.CancelApproval(t.Context()))
		require.NotNil(t, a.Approval(), "how it ended is told to who began it")

		a.signedInAs(g, second, true)

		assert.Nil(t, a.Approval())
		_, err = a.ConfirmApproval(t.Context(), approvalID(a))
		assert.ErrorIs(t, err, remote.ErrNoApproval)
		_, err = a.TypeNumber(t.Context(), approvalID(a), "000000")
		assert.ErrorIs(t, err, remote.ErrNoApproval)

		// Told of the change, it is forgotten for whoever comes next.
		a.AccountChanged()
		a.signedInAs(g, account, true)
		assert.Nil(t, a.Approval())
	})
}

func TestOldSession_HasGaramAskedWhoIsSignedInOnlyWhileRemoteUseIsOn(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		a.turnOn(t)
		a.stop()
		nobody, who := "", account
		a.who.Store(&nobody)
		g.set(func() { g.answer["standing"] = func() error { a.who.Store(&who); return nil } })

		a.start()
		synctest.Wait()

		assert.True(t, a.status(t).Connected)
		assert.NotEmpty(t, a.status(t).Devices)

		require.NoError(t, a.TurnOff(t.Context()))
		a.stop()
		a.who.Store(&nobody)
		asked := g.count()
		a.start()
		later(time.Hour)
		assert.Equal(t, asked, g.count())

		require.NoError(t, a.TurnOn(t.Context(), remote.Begin{Name: "Studio", Role: format.RoleHost}))
		synctest.Wait()
		assert.NotEmpty(t, a.status(t).Devices, "turned back on as who garam names")
	})
}
