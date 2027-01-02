package remote_test

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	format "github.com/garamsh/garam/lib/remote"

	"github.com/garamsh/garam/garam-desktop/internal/remote"
)

func asking(id string) remote.Asked {
	return remote.Asked{ID: id, Session: "session of a phone", Name: "phone"}
}

func session(p *pc) string { return "session of " + p.name }

// called are the calls garam got since before.
func called(g *garam, before map[string]int) []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	var out []string
	for name, n := range g.calls {
		if n > before[name] {
			out = append(out, name)
		}
	}
	return out
}

// Until the phone asks, a PC with remote use off holds the stream for
// requests and asks garam nothing else.
func TestAsked_APCThatIsOffHoldsTheStreamAlone(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		later(48 * time.Hour)

		assert.Equal(t, []string{"follow asks"}, called(g, nil))
		assert.Empty(t, a.ring.refs())
	})
}

func TestAsked_ByAPCThatNeverHadRemoteUseOn(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		later(time.Second)
		require.Equal(t, remote.AnswerOpened, g.ask(session(a), asking("one")))

		// Before the person allows it, garam was only asked where the
		// list stands, followed and answered.
		assert.ElementsMatch(t, []string{"follow asks", "standing", "answer"}, called(g, nil))
		assert.Equal(t, &remote.Request{ID: "one", Name: "phone"}, a.Request())
		assert.False(t, a.status(t).On)

		shown, err := a.AcceptRequest(t.Context(), "one", remote.Begin{Name: a.name, Role: format.RoleBoth})
		require.NoError(t, err)
		later(2 * time.Second)

		assert.True(t, a.status(t).On)
		assert.NotEmpty(t, shown.Code)
		assert.Equal(t, format.WayQR, shown.Way)
		assert.Equal(t, "session of a phone", g.asker)
		assert.Equal(t, &remote.Request{ID: "one", Name: "phone", On: true}, a.Request())
	})
}

func TestAsked_ByAPCWithRemoteUseOn(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		a.turnOn(t)
		require.Equal(t, remote.AnswerOpened, g.ask(session(a), asking("one")))
		assert.True(t, a.Request().On)

		_, err := a.AcceptRequest(t.Context(), "one", remote.Begin{Name: a.name, Role: format.RoleBoth})
		require.NoError(t, err)

		assert.Equal(t, "session of a phone", g.asker)
		// One window at a time.
		assert.Equal(t, remote.AnswerRefused, g.ask(session(a), asking("two")))
		assert.Equal(t, "one", a.Request().ID)
	})
}

func TestAsked_WhileTheScreenIsLockedOpensNothing(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		later(time.Second)
		a.screenLocked.Store(true)

		assert.Equal(t, remote.AnswerLocked, g.ask(session(a), asking("one")))
		assert.Nil(t, a.Request())
	})
}

func TestAsked_FiveTimesAnHour(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		later(time.Second)
		for _, id := range []string{"1", "2", "3", "4", "5"} {
			require.Equal(t, remote.AnswerOpened, g.ask(session(a), asking(id)), id)
			require.NoError(t, a.CloseRequest(t.Context(), id, false))
		}

		assert.Equal(t, remote.AnswerRefused, g.ask(session(a), asking("6")))
		assert.Nil(t, a.Request())

		later(time.Hour)
		assert.Equal(t, remote.AnswerOpened, g.ask(session(a), asking("7")))
	})
}

func TestAsked_ByAPCOutsideTheAccountsListShowsNothing(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		a.turnOn(t)
		b := newPC(t, g, "b")
		defer b.close()
		later(time.Second)

		assert.Equal(t, remote.AnswerRefused, g.ask(session(b), asking("one")))
		assert.Nil(t, b.Request())
	})
}

// A list that was started anew opens nothing on a PC that follows the one
// before (ADR-0447 §1 decision 13).
func TestAsked_AfterAListWasStartedAnewShowsNothing(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		a.turnOn(t)
		require.NoError(t, a.TurnOff(t.Context()))
		later(time.Second)
		g.mu.Lock()
		g.place = &remote.Place{ID: format.Hash{9}, Hash: format.Hash{9}, Sequence: 1}
		g.mu.Unlock()

		assert.Equal(t, remote.AnswerRefused, g.ask(session(a), asking("one")))
		assert.Nil(t, a.Request())
	})
}

func TestAsked_TheSwitchClosesTheStreamAndRefuses(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		later(time.Second)
		require.Equal(t, remote.AnswerOpened, g.ask(session(a), asking("one")))

		require.NoError(t, a.CloseRequest(t.Context(), "one", true))
		later(time.Second)

		takes, err := a.TakesRequests(t.Context())
		require.NoError(t, err)
		assert.False(t, takes)
		assert.Empty(t, g.ask(session(a), asking("two")), "no stream is held")
		a.turnOn(t)
		assert.Equal(t, remote.AnswerRefused, g.ask(session(a), asking("three")))

		require.NoError(t, a.TakeRequests(t.Context(), true))
		later(time.Second)
		assert.Equal(t, remote.AnswerOpened, g.ask(session(a), asking("four")))
	})
}

func TestAsked_ARequestsWindowEndsWithItsTimeAndItsName(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		later(time.Second)
		name := " a\nphone\u202e" + strings.Repeat("x", 200)
		require.Equal(t, remote.AnswerOpened, g.ask(session(a), remote.Asked{ID: "one", Session: "s", Name: name}))

		assert.Equal(t, "aphone"+strings.Repeat("x", 93), a.Request().Name)

		later(format.ApprovalLasts)
		assert.Nil(t, a.Request())
		_, err := a.AcceptRequest(t.Context(), "one", remote.Begin{Name: a.name, Role: format.RoleBoth})
		assert.ErrorIs(t, err, remote.ErrNoRequest)
		assert.False(t, a.status(t).On)
	})
}

// A sign-out ends the stream for requests at once, and closes the window
// and its code (ADR-0514 decision 10).
func TestAsked_ASignOutEndsTheStreamTheWindowAndTheCode(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		a.turnOn(t)
		later(time.Second)
		require.Equal(t, remote.AnswerOpened, g.ask(session(a), asking("one")))
		_, err := a.AcceptRequest(t.Context(), "one", remote.Begin{Name: a.name, Role: format.RoleBoth})
		require.NoError(t, err)

		g.set(func() { g.revoked[session(a)] = true })
		a.AccountChanged()
		later(time.Second)

		assert.Nil(t, a.Request())
		assert.Nil(t, a.Approval())
		g.set(func() { assert.Empty(t, g.asks, "no stream is held") })
	})
}

func TestAsked_ASignOutEndsTheStreamOfAPCThatIsOff(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		later(time.Second)
		require.Equal(t, remote.AnswerOpened, g.ask(session(a), asking("one")))

		g.set(func() { g.revoked[session(a)] = true })
		a.AccountChanged()
		later(time.Second)

		assert.Nil(t, a.Request())
		g.set(func() { assert.Empty(t, g.asks, "no stream is held") })
	})
}

func TestAsked_AWindowClosedWhileItsCodeOpensLeavesNoApproval(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		a.turnOn(t)
		later(time.Second)
		require.Equal(t, remote.AnswerOpened, g.ask(session(a), asking("one")))
		g.set(func() {
			g.answer["begin approval"] = func() error {
				return a.CloseRequest(t.Context(), "one", false)
			}
		})

		_, err := a.AcceptRequest(t.Context(), "one", remote.Begin{Name: a.name, Role: format.RoleBoth})

		assert.ErrorIs(t, err, remote.ErrNoRequest)
		assert.Equal(t, remote.StepEnded, a.Approval().Step)
		g.set(func() { delete(g.answer, "begin approval") })
		assert.Equal(t, remote.AnswerOpened, g.ask(session(a), asking("two")))
	})
}
