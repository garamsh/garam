//go:build !darwin && !windows

package secretservice

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// go-keyring answers a dismissed unlock prompt with no type of its
// own, and a test reaches it only by a race, so this one reads its
// error.
func TestTranslate_ADismissedUnlockPromptIsALockedKeyring(t *testing.T) {
	dismissed := errors.New("failed to unlock correct collection '/org/freedesktop/secrets/aliases/default'")

	require.ErrorIs(t, translate(dismissed, ""), ErrLocked)

	other := translate(errors.New("no such object pw"), "pw")
	assert.NotErrorIs(t, other, ErrLocked)
	assert.Equal(t, "no such object [secret]", other.Error())
}
