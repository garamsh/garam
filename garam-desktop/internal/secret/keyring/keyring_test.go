package keyring_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/secret"
	"github.com/garamsh/garam/garam-desktop/internal/secret/keyring"
	"github.com/garamsh/garam/garam-desktop/internal/secretservice/secretservicetest"
)

func TestDelete_ForgetsTheValueAndAnAbsentOneIsNoFailure(t *testing.T) {
	secretservicetest.Start(t)
	ring := keyring.Keyring{}
	ref := "registered-bot/r1"
	require.NoError(t, ring.Set(t.Context(), ref, "grn_rbt_token"))

	require.NoError(t, ring.Delete(t.Context(), ref))
	_, err := ring.Get(t.Context(), ref)
	assert.ErrorIs(t, err, secret.ErrValueGone, "the credential is gone from the keyring")

	assert.NoError(t, ring.Delete(t.Context(), ref), "a second delete, or one of a credential never issued, is no failure")
	assert.NoError(t, ring.Delete(t.Context(), "registered-bot/never-issued"))
}
