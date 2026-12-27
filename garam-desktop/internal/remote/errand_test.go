package remote_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/remote"
	format "github.com/garamsh/garam/lib/remote"
)

// cancels has the person take the step back while they are asked for it.
func (p *pc) cancels(t *testing.T) {
	p.person.during = func() { assert.NoError(t, p.CancelApproval(t.Context())) }
}

func TestCancel_WhileARemovalIsAskedRemovesNothing(t *testing.T) {
	around2(t, func(t *testing.T, g *garam, a, b *pc) {
		sent := g.counted("append")
		a.cancels(t)

		assert.ErrorIs(t, a.Remove(t.Context(), b.self(t)), context.Canceled)

		assert.Equal(t, sent, g.counted("append"))
		assert.Len(t, a.names(t), 2)
	})
}

func TestCancel_WhileANewListIsAskedBeginsNone(t *testing.T) {
	around2(t, func(t *testing.T, g *garam, a, _ *pc) {
		begun := g.counted("begin")
		a.cancels(t)

		err := a.TurnOn(t.Context(), remote.Begin{Name: a.name, Role: format.RoleBoth, Anew: true})

		assert.ErrorIs(t, err, context.Canceled)
		assert.Equal(t, begun, g.counted("begin"))
		assert.Len(t, a.names(t), 2)
	})
}

func TestCancel_OnceItIsBeingSignedSaysSo(t *testing.T) {
	around2(t, func(t *testing.T, g *garam, a, b *pc) {
		var late error
		g.after["append"] = func() error {
			late = a.CancelApproval(t.Context())
			return nil
		}

		require.NoError(t, a.Remove(t.Context(), b.self(t)))

		assert.ErrorIs(t, late, remote.ErrSigning)
		assert.Len(t, a.names(t), 1)
		assert.NoError(t, a.CancelApproval(t.Context()), "once it is done there is nothing to take back")
	})
}

func TestConfirm_AnotherApprovalsAnswerIsRefused(t *testing.T) {
	around(t, func(t *testing.T, _ *garam, a *pc) {
		a.turnOn(t)
		old, err := a.Approve(t.Context(), format.KindPC, format.WayNumbers)
		require.NoError(t, err)
		_, err = a.Approve(t.Context(), format.KindPC, format.WayNumbers)
		require.NoError(t, err)

		_, err = a.TypeNumber(t.Context(), old.ID, "000000")
		assert.ErrorIs(t, err, remote.ErrNoApproval)
		_, err = a.ConfirmApproval(t.Context(), old.ID)
		assert.ErrorIs(t, err, remote.ErrNoApproval)
		assert.NotEqual(t, old.ID, a.Approval().ID)
	})
}
