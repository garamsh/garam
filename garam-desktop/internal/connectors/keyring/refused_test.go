package keyring

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/connectors"
)

// go-keyring answers a dismissed unlock prompt with no type of its
// own, and no test reaches a prompt, so this one reads its error.
func TestRefused_ADismissedUnlockPromptIsALockedKeyring(t *testing.T) {
	dismissed := errors.New("failed to unlock correct collection '/org/freedesktop/secrets/aliases/default'")

	require.ErrorIs(t, refused("keep the token of connector/github", dismissed), connectors.ErrKeyringLocked)

	other := refused("keep the token of connector/github", errors.New("no such object"))
	require.ErrorIs(t, other, connectors.ErrKeyring)
	assert.NotErrorIs(t, other, connectors.ErrKeyringLocked)
}
