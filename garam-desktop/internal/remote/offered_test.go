package remote_test

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/remote"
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
