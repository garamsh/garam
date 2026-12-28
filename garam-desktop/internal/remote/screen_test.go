package remote_test

import (
	"testing"

	format "github.com/garamsh/garam/lib/remote"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A new PC learns that the account has a list, and that a device of it
// began an approval, before it asks its person for anything.
func TestElsewhere_SaysAListThisPCIsNotInAndAnApprovalToTakeUp(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		elsewhere, err := a.Elsewhere(t.Context())
		require.NoError(t, err)
		assert.False(t, elsewhere, "an account with no list")

		a.turnOn(t)
		elsewhere, err = a.Elsewhere(t.Context())
		require.NoError(t, err)
		assert.False(t, elsewhere, "the list this PC is in")

		b := newPC(t, g, "Laptop")
		defer b.close()
		elsewhere, err = b.Elsewhere(t.Context())
		require.NoError(t, err)
		assert.True(t, elsewhere)
		open, err := b.Approvable(t.Context())
		require.NoError(t, err)
		assert.False(t, open)

		_, err = a.Approve(t.Context(), format.KindPC, format.WayNumbers)
		require.NoError(t, err)
		open, err = b.Approvable(t.Context())
		require.NoError(t, err)
		assert.True(t, open)
		assert.Empty(t, b.person.asked, "nothing was asked of the new PC's person")
	})
}
