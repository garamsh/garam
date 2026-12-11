package app

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/garam-desktop/internal/organization"
)

func TestAccountOrganizations_WithNoClientIsNeverSignedIn(t *testing.T) {
	a := AccountOrganizations{}

	assert.False(t, a.SignedIn(t.Context()))
	_, err := a.Organizations(t.Context())
	assert.ErrorIs(t, err, organization.ErrSignedOut)
}

func TestAccountOrganizations_WithNoClientHasNoRole(t *testing.T) {
	_, err := AccountOrganizations{}.Role(t.Context(), "acme")

	assert.ErrorIs(t, err, organization.ErrSignedOut)
}
