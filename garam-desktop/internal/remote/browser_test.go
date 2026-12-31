package remote_test

import (
	"testing"

	"github.com/garamsh/garam/lib/errorx"
	format "github.com/garamsh/garam/lib/remote"
	"github.com/stretchr/testify/assert"
)

// This PC begins no approval of a browser, so garam is told of none.
func TestBrowser_IsApprovedByNoPC(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		a.turnOn(t)
		for _, way := range []format.Way{format.WayNumbers, format.WayQR} {
			_, err := a.Approve(t.Context(), "browser", way)
			assert.Equal(t, errorx.KindInvalidArgument, errorx.KindOf(err), "%v", err)
		}
		assert.Nil(t, a.Approval())
		g.set(func() { assert.Empty(t, g.adds) })
	})
}
