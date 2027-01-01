package tokenbroker

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The Bot whose run ended may be deleted, and then nothing waits for the word.
func TestDiscards_AWordNoGatewayAnswersIsForgottenOnceNothingIsHeld(t *testing.T) {
	at := time.Now()
	d := newDiscards(func() time.Time { return at })
	d.opened("gateway")
	d.asking("deleted", place{gateway: "gateway", workspace: "workspace"})(at.Add(time.Minute))
	d.discard("deleted")
	require.Len(t, d.left, 1)

	d.discard("another")
	assert.Len(t, d.left, 1, "the gateway may hold the token yet")
	at = at.Add(gatewayKeeps)
	d.discard("another")

	assert.Empty(t, d.left)
	assert.Empty(t, d.held)
}
