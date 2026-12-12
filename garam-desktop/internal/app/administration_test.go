package app

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/garam-desktop/internal/administration"
)

func TestAccountAdministration_WithNoClientIsNeverSignedIn(t *testing.T) {
	a := AccountAdministration{}

	assert.False(t, a.SignedIn(t.Context()))
	_, err := a.Policies(t.Context(), "acme")
	assert.ErrorIs(t, err, administration.ErrSignedOut)
	_, err = a.Check(t.Context(), "acme", []administration.Check{{Action: "iam:org.read"}})
	assert.ErrorIs(t, err, administration.ErrSignedOut)
	_, err = a.Clusters(t.Context(), "acme")
	assert.ErrorIs(t, err, administration.ErrSignedOut)
	_, err = a.Bots(t.Context(), "acme")
	assert.ErrorIs(t, err, administration.ErrSignedOut)
}
