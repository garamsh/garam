package remote_test

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/remote"
	"github.com/garamsh/garam/garam-desktop/internal/remote/sqlite"
	"github.com/garamsh/garam/lib/errorx"
)

func TestOffered_IsGaramsYesAlone(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		assert.True(t, a.Offered(t.Context()))

		for _, no := range []error{
			remote.ErrUnserved,
			errorx.New(errorx.KindUnauthenticated, "sign in"),
			errorx.New(errorx.KindUnavailable, "no answer"),
		} {
			g.answer["standing"] = func() error { return no }
			assert.False(t, a.Offered(t.Context()), "%v", no)
		}
	})
}

// A PC that has remote use on shows it to the account it has it on for,
// which can then turn it off, whatever garam answers.
func TestOffered_WhereThisPCHasItOn(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		a.turnOn(t)
		g.set(func() { g.answer["standing"] = func() error { return remote.ErrUnserved } })

		assert.True(t, a.Offered(t.Context()))

		another := "grn:user/eve"
		a.who.Store(&another)
		assert.False(t, a.Offered(t.Context()), "it is not another's to see")

		a.who.Store(nil)
		require.NoError(t, a.TurnOff(t.Context()))
		assert.False(t, a.Offered(t.Context()))
	})
}

// silent is a garam that does not answer where the account stands.
type silent struct{ remote.Relay }

func (silent) Standing(ctx context.Context) (remote.Standing, error) {
	<-ctx.Done()
	return remote.Standing{}, ctx.Err()
}

func TestOffered_WaitsTenSecondsForGaram(t *testing.T) {
	around(t, func(t *testing.T, _ *garam, a *pc) {
		service := remote.NewService(remote.Config{Repository: sqlite.New(a.db), Relay: silent{a.relay}})
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		from := time.Now()

		assert.False(t, service.Offered(ctx))

		assert.Equal(t, 10*time.Second, time.Since(from))
	})
}

// A PC that has remote use on, under an account that garam no longer
// offers it to, asks that one question and nothing else: no connection is
// opened, on which it would listen.
func TestRun_WhereNotOfferedAsksOnlyWhetherItIs(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		a.turnOn(t)
		require.Equal(t, 1, g.connected(), "control")

		g.mu.Lock()
		g.answer["standing"] = func() error { return remote.ErrUnserved }
		g.mu.Unlock()
		a.restart()
		synctest.Wait()
		others, asked := g.count()-g.counted("standing"), g.counted("standing")
		later(48 * time.Hour)

		assert.Zero(t, g.connected())
		assert.Equal(t, others, g.count()-g.counted("standing"))
		assert.Greater(t, g.counted("standing"), asked, "it goes on asking")
	})
}
